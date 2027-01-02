package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/afrizadwi21/relayforge-webhook-engine/internal/config"
	"github.com/afrizadwi21/relayforge-webhook-engine/internal/db"
	"github.com/afrizadwi21/relayforge-webhook-engine/internal/dispatcher"
	"github.com/afrizadwi21/relayforge-webhook-engine/internal/event"
	"github.com/afrizadwi21/relayforge-webhook-engine/internal/ratelimit"
)

type healthResponse struct {
	Status string `json:"status"`
}

func main() {
	cfg := config.Load()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("koneksi database gagal: %v", err)
	}
	defer pool.Close()
	log.Println("Berhasil terhubung ke PostgreSQL!")

	if err := db.Migrate(ctx, pool); err != nil {
		log.Fatalf("migrasi database gagal: %v", err)
	}
	log.Println("Migrasi database selesai!")

	redisClient, err := ratelimit.Connect(ctx, cfg.RedisAddr)
	if err != nil {
		log.Fatalf("koneksi redis gagal: %v", err)
	}
	defer func() {
		_ = redisClient.Close()
	}()
	log.Println("Berhasil terhubung ke Redis!")

	limiter := ratelimit.NewLimiter(redisClient, 100, 50)
	eventRepo := event.NewRepository(pool)
	eventHandler := event.NewHandler(eventRepo, limiter)

	cb := dispatcher.NewCircuitBreaker(5, 30*time.Second)
	sender := dispatcher.NewSender(5*time.Second, cfg.WebhookSecret)
	poller := dispatcher.NewPoller(eventRepo, sender, 500*time.Millisecond, 50, 10, cb)
	pollerDone := make(chan struct{})
	go func() {
		poller.Run(ctx)
		close(pollerDone)
	}()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(healthResponse{Status: "ok"})
	})
	mux.HandleFunc("POST /events", eventHandler.CreateEvent)
	mux.HandleFunc("GET /dlq", eventHandler.ListDLQ)
	mux.HandleFunc("POST /dlq/{id}/replay", eventHandler.ReplayDLQ)

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		log.Printf("Server berjalan di http://localhost%s", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server gagal berjalan: %v", err)
		}
	}()

	<-ctx.Done()
	log.Println("Menerima sinyal shutdown, menghentikan server dengan aman...")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("error saat shutdown HTTP server: %v", err)
	}

	<-pollerDone
	log.Println("Server berhenti dengan bersih.")
}
