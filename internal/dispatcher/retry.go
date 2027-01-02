package dispatcher

import (
	"math/rand/v2"
	"time"
)

var retrySchedule = []time.Duration{
	5 * time.Second,
	30 * time.Second,
	2 * time.Minute,
	15 * time.Minute,
}

func NextRetryDelay(attempt int) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	idx := attempt - 1
	if idx >= len(retrySchedule) {
		idx = len(retrySchedule) - 1
	}
	base := retrySchedule[idx]
	jitterMax := base / 5
	if jitterMax <= 0 {
		return base
	}
	jitter := time.Duration(rand.Int64N(int64(jitterMax)))
	return base + jitter
}
