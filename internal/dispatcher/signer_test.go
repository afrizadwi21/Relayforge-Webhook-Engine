package dispatcher

import (
	"testing"
	"time"
)

func TestSignAndVerify(t *testing.T) {
	secret := "super_secret_key"
	payload := []byte(`{"event":"payment.succeeded","amount":100000}`)
	now := time.Unix(1700000000, 0)

	sig := SignPayload(secret, now.Unix(), payload)

	if !VerifySignature(secret, sig, payload, now, 5*time.Minute) {
		t.Fatal("signature valid seharusnya lolos verifikasi")
	}

	if VerifySignature(secret, sig, []byte(`{"event":"payment.succeeded","amount":999999}`), now, 5*time.Minute) {
		t.Fatal("payload yang diubah harus gagal verifikasi")
	}

	if VerifySignature("wrong_secret", sig, payload, now, 5*time.Minute) {
		t.Fatal("secret yang salah harus gagal verifikasi")
	}

	if VerifySignature(secret, sig, payload, now.Add(10*time.Minute), 5*time.Minute) {
		t.Fatal("signature kedaluwarsa harus ditolak (anti-replay)")
	}
}
