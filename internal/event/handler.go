package event

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
)

type Creator interface {
	Create(ctx context.Context, targetURL string, payload json.RawMessage) (Event, error)
}

type Handler struct {
	repo Creator
}

func NewHandler(repo Creator) *Handler {
	return &Handler{repo: repo}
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
