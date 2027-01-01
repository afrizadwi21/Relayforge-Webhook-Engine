package dispatcher

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestSenderSend(t *testing.T) {
	t.Run("sukses jika server tujuan membalas 200 OK dan membawa signature valid", func(t *testing.T) {
		secret := "test_secret"
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost {
				t.Fatalf("method = %s, ingin POST", r.Method)
			}
			if r.Header.Get("Content-Type") != "application/json" {
				t.Fatalf("content-type = %s, ingin application/json", r.Header.Get("Content-Type"))
			}
			body, err := io.ReadAll(r.Body)
			if err != nil {
				t.Fatalf("gagal membaca body: %v", err)
			}
			sig := r.Header.Get("X-Relay-Signature")
			if !VerifySignature(secret, sig, body, time.Now(), 1*time.Minute) {
				t.Fatalf("X-Relay-Signature tidak valid: %s", sig)
			}
			w.WriteHeader(http.StatusOK)
		}))
		defer srv.Close()

		sender := NewSender(2*time.Second, secret)
		if err := sender.Send(context.Background(), srv.URL, []byte(`{"ok":true}`)); err != nil {
			t.Fatalf("tidak mengharapkan error, dapat: %v", err)
		}
	})

	t.Run("gagal jika server tujuan membalas 500", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		}))
		defer srv.Close()

		sender := NewSender(2*time.Second, "")
		if err := sender.Send(context.Background(), srv.URL, []byte(`{"ok":true}`)); err == nil {
			t.Fatal("mengharapkan error untuk status 500, tapi nil")
		}
	})

	t.Run("gagal jika server tujuan melewati batas timeout", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(200 * time.Millisecond)
			w.WriteHeader(http.StatusOK)
		}))
		defer srv.Close()

		sender := NewSender(50*time.Millisecond, "")
		if err := sender.Send(context.Background(), srv.URL, []byte(`{"ok":true}`)); err == nil {
			t.Fatal("mengharapkan timeout error, tapi nil")
		}
	})
}
