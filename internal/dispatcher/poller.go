package dispatcher

import (
	"context"
	"log"
	"net/url"
	"sync"
	"time"

	"github.com/afrizadwi21/relayforge-webhook-engine/internal/event"
)

type OutboxStore interface {
	ClaimPending(ctx context.Context, limit int) ([]event.Event, error)
	MarkSent(ctx context.Context, id int64) error
	ScheduleRetry(ctx context.Context, id int64, attempts int, nextRetryAt time.Time, lastErr string) error
	MarkDead(ctx context.Context, id int64, attempts int, lastErr string) error
}

type WebhookSender interface {
	Send(ctx context.Context, targetURL string, payload []byte) error
}

type Poller struct {
	store        OutboxStore
	sender       WebhookSender
	cb           *CircuitBreaker
	pollInterval time.Duration
	batchSize    int
	workerCount  int
}

func NewPoller(store OutboxStore, sender WebhookSender, pollInterval time.Duration, batchSize int, workerCount int, cb *CircuitBreaker) *Poller {
	if workerCount < 1 {
		workerCount = 1
	}
	if batchSize < 1 {
		batchSize = 10
	}
	return &Poller{
		store:        store,
		sender:       sender,
		cb:           cb,
		pollInterval: pollInterval,
		batchSize:    batchSize,
		workerCount:  workerCount,
	}
}

func (p *Poller) Run(ctx context.Context) {
	jobs := make(chan event.Event, p.batchSize*2)
	var wg sync.WaitGroup

	for i := 0; i < p.workerCount; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ev := range jobs {
				p.deliver(ev)
			}
		}()
	}

	ticker := time.NewTicker(p.pollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			close(jobs)
			wg.Wait()
			return
		case <-ticker.C:
			p.pollOnce(ctx, jobs)
		}
	}
}

func (p *Poller) pollOnce(ctx context.Context, jobs chan<- event.Event) {
	events, err := p.store.ClaimPending(ctx, p.batchSize)
	if err != nil {
		if ctx.Err() == nil {
			log.Printf("gagal mengambil event outbox: %v", err)
		}
		return
	}

	for _, ev := range events {
		select {
		case jobs <- ev:
		case <-ctx.Done():
			return
		}
	}
}

func (p *Poller) deliver(ev event.Event) {
	host := extractHost(ev.TargetURL)
	if p.cb != nil && !p.cb.Allow(host) {
		delay := NextRetryDelay(ev.Attempts + 1)
		log.Printf("circuit breaker open untuk %s, menunda event %d selama %v", host, ev.ID, delay)
		if retryErr := p.store.ScheduleRetry(context.Background(), ev.ID, ev.Attempts, time.Now().Add(delay), "circuit breaker open"); retryErr != nil {
			log.Printf("gagal menunda event %d: %v", ev.ID, retryErr)
		}
		return
	}

	if err := p.sender.Send(context.Background(), ev.TargetURL, ev.Payload); err != nil {
		if p.cb != nil {
			p.cb.RecordFailure(host)
		}
		attempts := ev.Attempts + 1
		if ev.MaxAttempts > 0 && attempts >= ev.MaxAttempts {
			log.Printf("event %d mencapai batas percobaan (%d), dipindahkan ke DLQ: %v", ev.ID, attempts, err)
			if deadErr := p.store.MarkDead(context.Background(), ev.ID, attempts, err.Error()); deadErr != nil {
				log.Printf("gagal memindahkan event %d ke DLQ: %v", ev.ID, deadErr)
			}
			return
		}

		delay := NextRetryDelay(attempts)
		log.Printf("gagal mengirim event %d (percobaan %d), retry dalam %v: %v", ev.ID, attempts, delay, err)
		if retryErr := p.store.ScheduleRetry(context.Background(), ev.ID, attempts, time.Now().Add(delay), err.Error()); retryErr != nil {
			log.Printf("gagal menjadwalkan retry event %d: %v", ev.ID, retryErr)
		}
		return
	}

	if p.cb != nil {
		p.cb.RecordSuccess(host)
	}
	if err := p.store.MarkSent(context.Background(), ev.ID); err != nil {
		log.Printf("gagal menandai sent event %d: %v", ev.ID, err)
	}
}

func extractHost(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" {
		return rawURL
	}
	return u.Host
}
