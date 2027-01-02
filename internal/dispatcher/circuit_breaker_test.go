package dispatcher

import (
	"testing"
	"time"
)

func TestCircuitBreakerTransitions(t *testing.T) {
	now := time.Unix(1700000000, 0)
	cb := NewCircuitBreaker(3, 30*time.Second)
	cb.nowFn = func() time.Time { return now }

	host := "payments.example.com"

	if !cb.Allow(host) {
		t.Fatal("keadaan awal harus closed dan mengizinkan request")
	}

	cb.RecordFailure(host)
	cb.RecordFailure(host)
	if !cb.Allow(host) {
		t.Fatal("sebelum threshold 3, circuit masih harus closed")
	}

	cb.RecordFailure(host)
	if cb.Allow(host) {
		t.Fatal("setelah 3 kegagalan, circuit harus open dan menolak request")
	}

	now = now.Add(31 * time.Second)
	if !cb.Allow(host) {
		t.Fatal("setelah cooldown, circuit harus masuk half_open dan mengizinkan 1 probe")
	}
	if cb.Allow(host) {
		t.Fatal("saat probe half_open sedang berjalan, request kedua harus ditolak")
	}

	cb.RecordFailure(host)
	if cb.Allow(host) {
		t.Fatal("jika probe gagal, circuit harus kembali open")
	}

	now = now.Add(31 * time.Second)
	if !cb.Allow(host) {
		t.Fatal("setelah cooldown kedua, harus mengizinkan probe lagi")
	}
	cb.RecordSuccess(host)
	if !cb.Allow(host) {
		t.Fatal("jika probe sukses, circuit harus kembali closed")
	}

	snap := cb.Snapshot()
	if snap[host].State != StateClosed || snap[host].Failures != 0 {
		t.Fatalf("status akhir = %+v, ingin closed dengan 0 failure", snap[host])
	}
}
