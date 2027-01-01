package dispatcher

import (
	"context"
	"log"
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
}

func NewPoller(store OutboxStore, sender WebhookSender, pollInterval time.Duration, batchSize int) *Poller {
	return &Poller{
		store:        store,
		sender:       sender,
		pollInterval: pollInterval,
		batchSize:    batchSize,
	}
}

func (p *Poller) Run(ctx context.Context) {
	ticker := time.NewTicker(p.pollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			p.pollOnce(ctx)
		}
	}
}

func (p *Poller) pollOnce(ctx context.Context) {
	events, err := p.store.ClaimPending(ctx, p.batchSize)
	if err != nil {
		if ctx.Err() == nil {
			log.Printf("gagal mengambil event outbox: %v", err)
		}
		return
	}

	for _, ev := range events {
		p.deliver(ctx, ev)
	}
}

func (p *Poller) deliver(ctx context.Context, ev event.Event) {
	if err := p.sender.Send(ctx, ev.TargetURL, ev.Payload); err != nil {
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
