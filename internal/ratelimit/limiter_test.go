package ratelimit

import (
	"context"
	"errors"
	"testing"

	"github.com/redis/go-redis/v9"
)

type mockRunner struct {
	result int64
	err    error
	keys   []string
}

func (m *mockRunner) EvalShaOrScript(ctx context.Context, script *redis.Script, keys []string, args ...any) (int64, error) {
	m.keys = keys
	return m.result, m.err
}

func TestLimiterAllow(t *testing.T) {
	t.Run("mengizinkan jika token tersedia", func(t *testing.T) {
		runner := &mockRunner{result: 1}
		limiter := NewLimiterWithRunner(runner, 10, 5)

		allowed, err := limiter.Allow(context.Background(), "example.com")
		if err != nil {
			t.Fatalf("tidak mengharapkan error, dapat: %v", err)
		}
		if !allowed {
			t.Fatal("seharusnya diizinkan")
		}
		if len(runner.keys) != 1 || runner.keys[0] != "ratelimit:example.com" {
			t.Fatalf("key = %v, ingin [ratelimit:example.com]", runner.keys)
		}
	})

	t.Run("menolak jika token habis", func(t *testing.T) {
		runner := &mockRunner{result: 0}
		limiter := NewLimiterWithRunner(runner, 10, 5)

		allowed, err := limiter.Allow(context.Background(), "example.com")
		if err != nil {
			t.Fatalf("tidak mengharapkan error, dapat: %v", err)
		}
		if allowed {
			t.Fatal("seharusnya ditolak")
		}
	})

	t.Run("mengembalikan error jika redis gagal", func(t *testing.T) {
		runner := &mockRunner{err: errors.New("redis down")}
		limiter := NewLimiterWithRunner(runner, 10, 5)

		if _, err := limiter.Allow(context.Background(), "example.com"); err == nil {
			t.Fatal("mengharapkan error, tapi nil")
		}
	})
}
