package event

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type mockEventStore struct {
	createFn     func(ctx context.Context, targetURL string, payload json.RawMessage) (Event, error)
	listDeadFn   func(ctx context.Context, limit int) ([]Event, error)
	replayDeadFn func(ctx context.Context, id int64) (Event, error)
}

func (m *mockEventStore) Create(ctx context.Context, targetURL string, payload json.RawMessage) (Event, error) {
	return m.createFn(ctx, targetURL, payload)
}

func (m *mockEventStore) ListDead(ctx context.Context, limit int) ([]Event, error) {
	if m.listDeadFn != nil {
		return m.listDeadFn(ctx, limit)
	}
	return nil, nil
}

func (m *mockEventStore) ReplayDead(ctx context.Context, id int64) (Event, error) {
	if m.replayDeadFn != nil {
		return m.replayDeadFn(ctx, id)
	}
	return Event{}, nil
}

func TestCreateEvent(t *testing.T) {
	tests := []struct {
		name           string
		body           string
		mockFn         func(ctx context.Context, targetURL string, payload json.RawMessage) (Event, error)
		expectedStatus int
	}{
		{
			name: "sukses menyimpan event valid",
			body: `{"target_url":"https://example.com/hook","payload":{"order_id":42}}`,
			mockFn: func(ctx context.Context, targetURL string, payload json.RawMessage) (Event, error) {
				return Event{
					ID:        1,
					TargetURL: targetURL,
					Payload:   payload,
					Status:    "pending",
					CreatedAt: time.Now(),
				}, nil
			},
			expectedStatus: http.StatusAccepted,
		},
		{
			name:           "gagal jika format JSON rusak",
			body:           `{"target_url":`,
			expectedStatus: http.StatusBadRequest,
		},
		{
			name:           "gagal jika target_url tidak valid",
			body:           `{"target_url":"bukan-url","payload":{"a":1}}`,
			expectedStatus: http.StatusBadRequest,
		},
		{
			name:           "gagal jika payload null atau kosong",
			body:           `{"target_url":"https://example.com/hook","payload":null}`,
			expectedStatus: http.StatusBadRequest,
		},
		{
			name: "gagal 500 jika repository error",
			body: `{"target_url":"https://example.com/hook","payload":{"a":1}}`,
			mockFn: func(ctx context.Context, targetURL string, payload json.RawMessage) (Event, error) {
				return Event{}, errors.New("db down")
			},
			expectedStatus: http.StatusInternalServerError,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			handler := NewHandler(&mockEventStore{createFn: tc.mockFn})
			req := httptest.NewRequest(http.MethodPost, "/events", bytes.NewBufferString(tc.body))
			rec := httptest.NewRecorder()

			handler.CreateEvent(rec, req)

			if rec.Code != tc.expectedStatus {
				t.Fatalf("status = %d, ingin %d (body: %s)", rec.Code, tc.expectedStatus, rec.Body.String())
			}
		})
	}
}

func TestReplayDLQ(t *testing.T) {
	mux := http.NewServeMux()
	handler := NewHandler(&mockEventStore{
		replayDeadFn: func(ctx context.Context, id int64) (Event, error) {
			if id == 99 {
				return Event{}, ErrNotFound
			}
			return Event{ID: id, Status: "pending"}, nil
		},
	})
	mux.HandleFunc("POST /dlq/{id}/replay", handler.ReplayDLQ)

	t.Run("sukses replay event DLQ", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/dlq/7/replay", nil)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, ingin 200", rec.Code)
		}
	})

	t.Run("gagal 404 jika event tidak ditemukan", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/dlq/99/replay", nil)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, ingin 404", rec.Code)
		}
	})

	t.Run("gagal 400 jika id bukan angka", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/dlq/abc/replay", nil)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, ingin 400", rec.Code)
		}
	})
}
