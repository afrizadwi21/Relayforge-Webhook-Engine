package dispatcher

import (
	"sync"
	"time"
)

type CircuitState string

const (
	StateClosed   CircuitState = "closed"
	StateOpen     CircuitState = "open"
	StateHalfOpen CircuitState = "half_open"
)

type CircuitStatus struct {
	State    CircuitState `json:"state"`
	Failures int          `json:"failures"`
}

type hostCircuit struct {
	state         CircuitState
	failures      int
	openUntil     time.Time
	probeInFlight bool
}

type CircuitBreaker struct {
	mu        sync.Mutex
	threshold int
	cooldown  time.Duration
	nowFn     func() time.Time
	hosts     map[string]*hostCircuit
}

func NewCircuitBreaker(threshold int, cooldown time.Duration) *CircuitBreaker {
	if threshold < 1 {
		threshold = 5
	}
	if cooldown <= 0 {
		cooldown = 30 * time.Second
	}
	return &CircuitBreaker{
		threshold: threshold,
		cooldown:  cooldown,
		nowFn:     time.Now,
		hosts:     make(map[string]*hostCircuit),
	}
}

func (cb *CircuitBreaker) Allow(host string) bool {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	hc, ok := cb.hosts[host]
	if !ok {
		return true
	}

	now := cb.nowFn()
	switch hc.state {
	case StateClosed:
		return true
	case StateOpen:
		if !now.Before(hc.openUntil) {
			hc.state = StateHalfOpen
			hc.probeInFlight = true
			return true
		}
		return false
	case StateHalfOpen:
		if !hc.probeInFlight {
			hc.probeInFlight = true
			return true
		}
		return false
	default:
		return true
	}
}

func (cb *CircuitBreaker) RecordSuccess(host string) {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	hc, ok := cb.hosts[host]
	if !ok {
		return
	}
	hc.state = StateClosed
	hc.failures = 0
	hc.probeInFlight = false
}

func (cb *CircuitBreaker) RecordFailure(host string) {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	hc, ok := cb.hosts[host]
	if !ok {
		hc = &hostCircuit{state: StateClosed}
		cb.hosts[host] = hc
	}

	hc.failures++
	hc.probeInFlight = false

	if hc.state == StateHalfOpen || hc.failures >= cb.threshold {
		hc.state = StateOpen
		hc.openUntil = cb.nowFn().Add(cb.cooldown)
	}
}

func (cb *CircuitBreaker) Snapshot() map[string]CircuitStatus {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	out := make(map[string]CircuitStatus, len(cb.hosts))
	for host, hc := range cb.hosts {
		out[host] = CircuitStatus{
			State:    hc.state,
			Failures: hc.failures,
		}
	}
	return out
}
