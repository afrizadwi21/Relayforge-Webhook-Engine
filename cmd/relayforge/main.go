package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"time"

	"github.com/afrizadwi21/relayforge-webhook-engine/internal/config"
	"github.com/afrizadwi21/relayforge-webhook-engine/internal/db"
	"github.com/afrizadwi21/relayforge-webhook-engine/internal/dispatcher"
	"github.com/afrizadwi21/relayforge-webhook-engine/internal/event"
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

	if err := db.Migrate(context.Background(), pool); err != nil {
		log.Fatalf("migrasi database gagal: %v", err)
	}
	log.Println("Migrasi database selesai!")

	eventRepo := event.NewRepository(pool)
	eventHandler := event.NewHandler(eventRepo)

	sender := dispatcher.NewSender(5 * time.Second)
	poller := dispatcher.NewPoller(eventRepo, sender, 500*time.Millisecond, 50, 10)
	go poller.Run(context.Background())

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(healthResponse{Status: "ok"})
	})
	mux.HandleFunc("POST /events", eventHandler.CreateEvent)

	addr := ":" + cfg.Port
	log.Printf("Server berjalan di http://localhost%s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatalf("server gagal berjalan: %v", err)
	}
}
