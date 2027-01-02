package dispatcher

import (
	"testing"
	"time"
)

func TestNextRetryDelay(t *testing.T) {
	cases := []struct {
		attempt int
		min     time.Duration
		max     time.Duration
	}{
		{attempt: 1, min: 5 * time.Second, max: 6 * time.Second},
		{attempt: 2, min: 30 * time.Second, max: 36 * time.Second},
		{attempt: 3, min: 2 * time.Minute, max: 144 * time.Second},
		{attempt: 4, min: 15 * time.Minute, max: 18 * time.Minute},
		{attempt: 9, min: 15 * time.Minute, max: 18 * time.Minute},
	}

	for _, tc := range cases {
		delay := NextRetryDelay(tc.attempt)
		if delay < tc.min || delay > tc.max {
			t.Fatalf("attempt %d: delay = %v, harus di antara %v dan %v", tc.attempt, delay, tc.min, tc.max)
		}
	}
}
