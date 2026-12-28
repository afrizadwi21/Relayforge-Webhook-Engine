package main

import (
	"encoding/json"
	"log"
	"net/http"

	"github.com/afrizadwi21/relayforge-webhook-engine/internal/config"
)

type healthResponse struct {
	Status string `json:"status"`
}

func main() {
	cfg := config.Load()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(healthResponse{Status: "ok"})
	})

	addr := ":" + cfg.Port
	log.Printf("Server berjalan di http://localhost%s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatalf("server gagal berjalan: %v", err)
	}
}
