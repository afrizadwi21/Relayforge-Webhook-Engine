package event

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Event struct {
	ID        int64           `json:"id"`
	TargetURL string          `json:"target_url"`
	Payload   json.RawMessage `json:"payload"`
	Status    string          `json:"status"`
	CreatedAt time.Time       `json:"created_at"`
}

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) Create(ctx context.Context, targetURL string, payload json.RawMessage) (Event, error) {
	query := `
		INSERT INTO events (target_url, payload)
		VALUES ($1, $2)
		RETURNING id, target_url, payload, status, created_at
	`

	var ev Event
	err := r.pool.QueryRow(ctx, query, targetURL, payload).Scan(
		&ev.ID,
		&ev.TargetURL,
		&ev.Payload,
		&ev.Status,
		&ev.CreatedAt,
	)
	if err != nil {
		return Event{}, fmt.Errorf("gagal menyimpan event: %w", err)
	}

	return ev, nil
}

func (r *Repository) ClaimPending(ctx context.Context, limit int) ([]Event, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("gagal memulai transaksi claim: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	selectQuery := `
		SELECT id, target_url, payload, status, created_at
		FROM events
		WHERE status = 'pending'
		ORDER BY created_at ASC
		LIMIT $1
		FOR UPDATE SKIP LOCKED
	`

	rows, err := tx.Query(ctx, selectQuery, limit)
	if err != nil {
		return nil, fmt.Errorf("gagal mengambil event pending: %w", err)
	}

	var events []Event
	var ids []int64
	for rows.Next() {
		var ev Event
		if err := rows.Scan(&ev.ID, &ev.TargetURL, &ev.Payload, &ev.Status, &ev.CreatedAt); err != nil {
			rows.Close()
			return nil, fmt.Errorf("gagal membaca baris event: %w", err)
		}
		ev.Status = "processing"
		events = append(events, ev)
		ids = append(ids, ev.ID)
	}
	rows.Close()

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterasi event pending: %w", err)
	}

	if len(ids) == 0 {
		return nil, nil
	}

	if _, err := tx.Exec(ctx, `UPDATE events SET status = 'processing' WHERE id = ANY($1)`, ids); err != nil {
		return nil, fmt.Errorf("gagal menandai event processing: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("gagal commit transaksi claim: %w", err)
	}

	return events, nil
}

func (r *Repository) MarkSent(ctx context.Context, id int64) error {
	return r.updateStatus(ctx, id, "sent")
}

func (r *Repository) MarkFailed(ctx context.Context, id int64) error {
	return r.updateStatus(ctx, id, "failed")
}

func (r *Repository) updateStatus(ctx context.Context, id int64, status string) error {
	if _, err := r.pool.Exec(ctx, `UPDATE events SET status = $1 WHERE id = $2`, status, id); err != nil {
		return fmt.Errorf("gagal memperbarui status event %d ke %s: %w", id, status, err)
	}
	return nil
}
