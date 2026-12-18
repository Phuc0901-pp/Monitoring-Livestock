package ratelimit

import (
	"errors"
	"sync"
	"time"
)

// CircuitState represents the finite-state-machine state of a CircuitBreaker.
type CircuitState string

const (
	StateClosed   CircuitState = "CLOSED"
	StateOpen     CircuitState = "OPEN"
	StateHalfOpen CircuitState = "HALF_OPEN"
)

// ErrCircuitOpen is returned when CircuitBreaker.Execute is called while OPEN.
var ErrCircuitOpen = errors.New("circuit breaker is open")

// CircuitBreaker protects downstream calls using a thread-safe
// CLOSED -> OPEN -> HALF_OPEN -> CLOSED state machine.
type CircuitBreaker struct {
	mu                  sync.Mutex
	state               CircuitState
	failureThreshold    int
	openTimeout         time.Duration
	consecutiveFailures int
	openedAt            time.Time
	halfOpenInFlight    bool
}

// NewCircuitBreaker creates a CircuitBreaker with the given failure threshold and open timeout.
func NewCircuitBreaker(failureThreshold int, openTimeout time.Duration) *CircuitBreaker {
	if failureThreshold <= 0 {
		failureThreshold = 1
	}
	if openTimeout <= 0 {
		openTimeout = 5 * time.Second
	}
	return &CircuitBreaker{
		state:            StateClosed,
		failureThreshold: failureThreshold,
		openTimeout:      openTimeout,
	}
}

// StateAt returns the effective state at time now (promoting OPEN to HALF_OPEN if elapsed).
func (cb *CircuitBreaker) StateAt(now time.Time) CircuitState {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	if cb.state == StateOpen && now.Sub(cb.openedAt) >= cb.openTimeout {
		return StateHalfOpen
	}
	return cb.state
}

// State returns the current effective state at time.Now().UTC().
func (cb *CircuitBreaker) State() CircuitState {
	return cb.StateAt(time.Now().UTC())
}

// AllowAt checks if a request is permitted at time now.
func (cb *CircuitBreaker) AllowAt(now time.Time) bool {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	switch cb.state {
	case StateClosed:
		return true
	case StateOpen:
		if now.Sub(cb.openedAt) >= cb.openTimeout {
			cb.state = StateHalfOpen
			cb.halfOpenInFlight = true
			return true
		}
		return false
	case StateHalfOpen:
		if cb.halfOpenInFlight {
			return false
		}
		cb.halfOpenInFlight = true
		return true
	default:
		return false
	}
}

// Allow checks if a request is permitted at time.Now().UTC().
func (cb *CircuitBreaker) Allow() bool {
	return cb.AllowAt(time.Now().UTC())
}

// RecordSuccess records a successful execution, closing a HALF_OPEN breaker or
// resetting consecutive failures in CLOSED state.
func (cb *CircuitBreaker) RecordSuccess() {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	cb.consecutiveFailures = 0
	cb.halfOpenInFlight = false
	cb.state = StateClosed
}

// RecordFailureAt records a failed execution at time now.
func (cb *CircuitBreaker) RecordFailureAt(now time.Time) {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	cb.halfOpenInFlight = false
	if cb.state == StateHalfOpen {
		cb.state = StateOpen
		cb.openedAt = now
		cb.consecutiveFailures = cb.failureThreshold
		return
	}

	cb.consecutiveFailures++
	if cb.consecutiveFailures >= cb.failureThreshold {
		cb.state = StateOpen
		cb.openedAt = now
	}
}

// RecordFailure records a failed execution at time.Now().UTC().
func (cb *CircuitBreaker) RecordFailure() {
	cb.RecordFailureAt(time.Now().UTC())
}

// Execute runs fn if the circuit permits it and updates circuit state from fn's error.
func (cb *CircuitBreaker) Execute(fn func() error) error {
	now := time.Now().UTC()
	if !cb.AllowAt(now) {
		return ErrCircuitOpen
	}
	err := fn()
	if err != nil {
		cb.RecordFailureAt(time.Now().UTC())
		return err
	}
	cb.RecordSuccess()
	return nil
}
