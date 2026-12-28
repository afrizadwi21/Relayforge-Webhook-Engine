package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"

	"github.com/afrizadwi21/relayforge-webhook-engine/internal/config"
	"github.com/afrizadwi21/relayforge-webhook-engine/internal/db"
)

type healthResponse struct {
	Status string `json:"status"`
}

func main() {
	cfg := config.Load()

	pool, err := db.Connect(context.Background(), cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("koneksi database gagal: %v", err)
	}
	defer pool.Close()
	log.Println("Berhasil terhubung ke PostgreSQL!")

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
