package dispatcher

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"time"
)

type Sender struct {
	client  *http.Client
	timeout time.Duration
	secret  string
}

func NewSender(timeout time.Duration, secret string) *Sender {
	transport := &http.Transport{
		DialContext: (&net.Dialer{
			Timeout:   5 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		MaxIdleConns:        200,
		MaxIdleConnsPerHost: 20,
		IdleConnTimeout:     90 * time.Second,
		TLSHandshakeTimeout: 5 * time.Second,
	}

	return &Sender{
		client: &http.Client{
			Transport: transport,
		},
		timeout: timeout,
		secret:  secret,
	}
}

func (s *Sender) Send(ctx context.Context, targetURL string, payload []byte) error {
	reqCtx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, targetURL, bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("gagal membuat HTTP request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Relayforge-Webhook-Engine/1.0")
	if s.secret != "" {
		ts := time.Now().Unix()
		req.Header.Set("X-Relay-Timestamp", strconv.FormatInt(ts, 10))
		req.Header.Set("X-Relay-Signature", SignPayload(s.secret, ts, payload))
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("gagal mengirim webhook: %w", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("server tujuan mengembalikan status %d", resp.StatusCode)
	}

	return nil
}
