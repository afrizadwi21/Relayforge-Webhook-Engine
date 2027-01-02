package event

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrNotFound = errors.New("event tidak ditemukan")

type Event struct {
	ID          int64           `json:"id"`
	TargetURL   string          `json:"target_url"`
	Payload     json.RawMessage `json:"payload"`
	Status      string          `json:"status"`
	Attempts    int             `json:"attempts"`
	MaxAttempts int             `json:"max_attempts"`
	NextRetryAt time.Time       `json:"next_retry_at"`
	LastError   string          `json:"last_error,omitempty"`
	CreatedAt   time.Time       `json:"created_at"`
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
		RETURNING id, target_url, payload, status, attempts, max_attempts, next_retry_at, last_error, created_at
	`

	var ev Event
	err := r.pool.QueryRow(ctx, query, targetURL, payload).Scan(
		&ev.ID,
		&ev.TargetURL,
		&ev.Payload,
		&ev.Status,
		&ev.Attempts,
		&ev.MaxAttempts,
		&ev.NextRetryAt,
		&ev.LastError,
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
		SELECT id, target_url, payload, status, attempts, max_attempts, next_retry_at, last_error, created_at
		FROM events
		WHERE status = 'pending' AND next_retry_at <= NOW()
		ORDER BY next_retry_at ASC, created_at ASC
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
		if err := rows.Scan(
			&ev.ID,
			&ev.TargetURL,
			&ev.Payload,
			&ev.Status,
			&ev.Attempts,
			&ev.MaxAttempts,
			&ev.NextRetryAt,
			&ev.LastError,
			&ev.CreatedAt,
		); err != nil {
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
	if _, err := r.pool.Exec(ctx, `UPDATE events SET status = 'sent', last_error = '' WHERE id = $1`, id); err != nil {
		return fmt.Errorf("gagal memperbarui status event %d ke sent: %w", id, err)
	}
	return nil
}

func (r *Repository) MarkFailed(ctx context.Context, id int64) error {
	if _, err := r.pool.Exec(ctx, `UPDATE events SET status = 'failed' WHERE id = $1`, id); err != nil {
		return fmt.Errorf("gagal memperbarui status event %d ke failed: %w", id, err)
	}
	return nil
}

func (r *Repository) ScheduleRetry(ctx context.Context, id int64, attempts int, nextRetryAt time.Time, lastErr string) error {
	query := `
		UPDATE events
		SET status = 'pending', attempts = $2, next_retry_at = $3, last_error = $4
		WHERE id = $1
	`
	if _, err := r.pool.Exec(ctx, query, id, attempts, nextRetryAt, lastErr); err != nil {
		return fmt.Errorf("gagal menjadwalkan retry event %d: %w", id, err)
	}
	return nil
}

func (r *Repository) MarkDead(ctx context.Context, id int64, attempts int, lastErr string) error {
	query := `
		UPDATE events
		SET status = 'dead', attempts = $2, last_error = $3
		WHERE id = $1
	`
	if _, err := r.pool.Exec(ctx, query, id, attempts, lastErr); err != nil {
		return fmt.Errorf("gagal memindahkan event %d ke DLQ: %w", id, err)
	}
	return nil
}

func (r *Repository) ListDead(ctx context.Context, limit int) ([]Event, error) {
	if limit <= 0 {
		limit = 50
	}

	query := `
		SELECT id, target_url, payload, status, attempts, max_attempts, next_retry_at, last_error, created_at
		FROM events
		WHERE status = 'dead'
		ORDER BY created_at DESC
		LIMIT $1
	`

	rows, err := r.pool.Query(ctx, query, limit)
	if err != nil {
		return nil, fmt.Errorf("gagal mengambil daftar DLQ: %w", err)
	}
	defer rows.Close()

	events := make([]Event, 0)
	for rows.Next() {
		var ev Event
		if err := rows.Scan(
			&ev.ID,
			&ev.TargetURL,
			&ev.Payload,
			&ev.Status,
			&ev.Attempts,
			&ev.MaxAttempts,
			&ev.NextRetryAt,
			&ev.LastError,
			&ev.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("gagal membaca baris DLQ: %w", err)
		}
		events = append(events, ev)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterasi daftar DLQ: %w", err)
	}

	return events, nil
}

func (r *Repository) ReplayDead(ctx context.Context, id int64) (Event, error) {
	query := `
		UPDATE events
		SET status = 'pending', attempts = 0, next_retry_at = NOW(), last_error = ''
		WHERE id = $1 AND status = 'dead'
		RETURNING id, target_url, payload, status, attempts, max_attempts, next_retry_at, last_error, created_at
	`

	var ev Event
	err := r.pool.QueryRow(ctx, query, id).Scan(
		&ev.ID,
		&ev.TargetURL,
		&ev.Payload,
		&ev.Status,
		&ev.Attempts,
		&ev.MaxAttempts,
		&ev.NextRetryAt,
		&ev.LastError,
		&ev.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Event{}, ErrNotFound
		}
		return Event{}, fmt.Errorf("gagal me-replay event %d: %w", id, err)
	}

	return ev, nil
}
