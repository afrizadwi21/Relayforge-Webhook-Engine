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
