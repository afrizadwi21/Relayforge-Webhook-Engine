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

type mockCreator struct {
	createFn func(ctx context.Context, targetURL string, payload json.RawMessage) (Event, error)
}

func (m *mockCreator) Create(ctx context.Context, targetURL string, payload json.RawMessage) (Event, error) {
	return m.createFn(ctx, targetURL, payload)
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
			handler := NewHandler(&mockCreator{createFn: tc.mockFn})
			req := httptest.NewRequest(http.MethodPost, "/events", bytes.NewBufferString(tc.body))
			rec := httptest.NewRecorder()

			handler.CreateEvent(rec, req)

			if rec.Code != tc.expectedStatus {
				t.Fatalf("status = %d, ingin %d (body: %s)", rec.Code, tc.expectedStatus, rec.Body.String())
			}
		})
	}
}
