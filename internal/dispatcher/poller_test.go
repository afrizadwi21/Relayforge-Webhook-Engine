package dispatcher

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/afrizadwi21/relayforge-webhook-engine/internal/event"
)

type mockOutboxStore struct {
	mu      sync.Mutex
	pending []event.Event
	sent    []int64
	retried []int64
	dead    []int64
}

func (m *mockOutboxStore) ClaimPending(ctx context.Context, limit int) ([]event.Event, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if len(m.pending) == 0 {
		return nil, nil
	}

	n := limit
	if n > len(m.pending) {
		n = len(m.pending)
	}

	claimed := make([]event.Event, n)
	copy(claimed, m.pending[:n])
	m.pending = m.pending[n:]
	return claimed, nil
}

func (m *mockOutboxStore) MarkSent(ctx context.Context, id int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sent = append(m.sent, id)
	return nil
}

func (m *mockOutboxStore) ScheduleRetry(ctx context.Context, id int64, attempts int, nextRetryAt time.Time, lastErr string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.retried = append(m.retried, id)
	return nil
}

func (m *mockOutboxStore) MarkDead(ctx context.Context, id int64, attempts int, lastErr string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.dead = append(m.dead, id)
	return nil
}

type mockWebhookSender struct {
	failIDs map[int64]bool
	count   atomic.Int64
}

func (m *mockWebhookSender) Send(ctx context.Context, targetURL string, payload []byte) error {
	idx := m.count.Add(1)
	if m.failIDs[idx] {
		return errors.New("target error")
	}
	return nil
}

func TestPollerWorkerPool(t *testing.T) {
	store := &mockOutboxStore{
		pending: []event.Event{
			{ID: 1, TargetURL: "https://example.com/1", Payload: json.RawMessage(`{"n":1}`)},
			{ID: 2, TargetURL: "https://example.com/2", Payload: json.RawMessage(`{"n":2}`)},
			{ID: 3, TargetURL: "https://example.com/3", Payload: json.RawMessage(`{"n":3}`)},
			{ID: 4, TargetURL: "https://example.com/4", Payload: json.RawMessage(`{"n":4}`)},
		},
	}
	sender := &mockWebhookSender{failIDs: map[int64]bool{}}

	poller := NewPoller(store, sender, 10*time.Millisecond, 2, 3, NewCircuitBreaker(5, 30*time.Second))

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		poller.Run(ctx)
		close(done)
	}()

	deadline := time.After(2 * time.Second)
	for {
		store.mu.Lock()
		sentCount := len(store.sent)
		store.mu.Unlock()
		if sentCount == 4 {
			break
		}
		select {
		case <-deadline:
			cancel()
			<-done
			t.Fatalf("timeout menunggu 4 event terkirim, baru terkirim %d", sentCount)
		case <-time.After(10 * time.Millisecond):
		}
	}

	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("poller tidak berhenti setelah context dibatalkan")
	}
}
