package event

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
)

type EventStore interface {
	Create(ctx context.Context, targetURL string, payload json.RawMessage) (Event, error)
	ListDead(ctx context.Context, limit int) ([]Event, error)
	ReplayDead(ctx context.Context, id int64) (Event, error)
}

type RateLimiter interface {
	Allow(ctx context.Context, key string) (bool, error)
}

type Handler struct {
	repo    EventStore
	limiter RateLimiter
}

func NewHandler(repo EventStore, limiter ...RateLimiter) *Handler {
	var rl RateLimiter
	if len(limiter) > 0 {
		rl = limiter[0]
	}
	return &Handler{repo: repo, limiter: rl}
}

type createEventRequest struct {
	TargetURL string          `json:"target_url"`
	Payload   json.RawMessage `json:"payload"`
}

type errorResponse struct {
	Error string `json:"error"`
}

func (h *Handler) CreateEvent(w http.ResponseWriter, r *http.Request) {
	var req createEventRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "format JSON tidak valid"})
		return
	}

	if !isValidHTTPURL(req.TargetURL) {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "target_url harus berupa URL http/https yang valid"})
		return
	}

	if h.limiter != nil {
		u, _ := url.ParseRequestURI(req.TargetURL)
		allowed, err := h.limiter.Allow(r.Context(), u.Host)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "gagal memeriksa rate limit"})
			return
		}
		if !allowed {
			writeJSON(w, http.StatusTooManyRequests, errorResponse{Error: "rate limit terlampaui, coba lagi sebentar"})
			return
		}
	}

	trimmedPayload := bytes.TrimSpace(req.Payload)
	if len(trimmedPayload) == 0 || bytes.Equal(trimmedPayload, []byte("null")) || !json.Valid(trimmedPayload) {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "payload harus berupa JSON yang valid dan tidak boleh kosong"})
		return
	}

	ev, err := h.repo.Create(r.Context(), req.TargetURL, trimmedPayload)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "gagal menyimpan event"})
		return
	}

	writeJSON(w, http.StatusAccepted, ev)
}

func (h *Handler) ListDLQ(w http.ResponseWriter, r *http.Request) {
	events, err := h.repo.ListDead(r.Context(), 50)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "gagal mengambil daftar DLQ"})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"events": events})
}

func (h *Handler) ReplayDLQ(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "id event tidak valid"})
		return
	}

	ev, err := h.repo.ReplayDead(r.Context(), id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			writeJSON(w, http.StatusNotFound, errorResponse{Error: "event DLQ tidak ditemukan"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "gagal me-replay event"})
		return
	}

	writeJSON(w, http.StatusOK, ev)
}

func isValidHTTPURL(raw string) bool {
	u, err := url.ParseRequestURI(raw)
	if err != nil {
		return false
	}
	return (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}
