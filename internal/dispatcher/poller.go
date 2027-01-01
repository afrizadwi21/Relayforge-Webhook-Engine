package dispatcher

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/afrizadwi21/relayforge-webhook-engine/internal/event"
)

type OutboxStore interface {
	ClaimPending(ctx context.Context, limit int) ([]event.Event, error)
	MarkSent(ctx context.Context, id int64) error
	MarkFailed(ctx context.Context, id int64) error
}

type WebhookSender interface {
	Send(ctx context.Context, targetURL string, payload []byte) error
}

type Poller struct {
	store        OutboxStore
	sender       WebhookSender
	pollInterval time.Duration
	batchSize    int
	workerCount  int
}

func NewPoller(store OutboxStore, sender WebhookSender, pollInterval time.Duration, batchSize int, workerCount int) *Poller {
	if workerCount < 1 {
		workerCount = 1
	}
	if batchSize < 1 {
		batchSize = 10
	}
	return &Poller{
		store:        store,
		sender:       sender,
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
	if err := p.sender.Send(context.Background(), ev.TargetURL, ev.Payload); err != nil {
		log.Printf("gagal mengirim event %d ke %s: %v", ev.ID, ev.TargetURL, err)
		if markErr := p.store.MarkFailed(context.Background(), ev.ID); markErr != nil {
			log.Printf("gagal menandai failed event %d: %v", ev.ID, markErr)
		}
		return
	}

	if err := p.store.MarkSent(context.Background(), ev.ID); err != nil {
		log.Printf("gagal menandai sent event %d: %v", ev.ID, err)
	}
}
