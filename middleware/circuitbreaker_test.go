// Copyright 2025 coregx. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package middleware

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coregx/fursy"
)

// TestCircuitBreaker_DefaultConsecutiveFailures tests default consecutive failures threshold.
func TestCircuitBreaker_DefaultConsecutiveFailures(t *testing.T) {
	router := fursy.New()

	var failCount int32
	cb := CircuitBreakerWithConfig(CircuitBreakerConfig{
		ConsecutiveFailures: 3, // Trip after 3 consecutive failures
		Timeout:             1 * time.Second,
	})
	router.Use(cb)

	router.Handle("GET", "/test", func(c *fursy.Context) error {
		count := atomic.AddInt32(&failCount, 1)
		if count <= 3 {
			return errors.New("simulated failure")
		}
		return c.String(http.StatusOK, "OK")
	})

	// First 3 requests should fail (circuit still closed).
	for i := 0; i < 3; i++ {
		req := httptest.NewRequest(http.MethodGet, "/test", http.NoBody)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		// Handler errors, but circuit still allows requests
	}

	// 4th request should be blocked (circuit open).
	req4 := httptest.NewRequest(http.MethodGet, "/test", http.NoBody)
	rec4 := httptest.NewRecorder()
	router.ServeHTTP(rec4, req4)

	if rec4.Code != http.StatusServiceUnavailable {
		t.Errorf("Expected circuit open (503), got %d", rec4.Code)
	}

	if !contains(rec4.Body.String(), "circuit breaker open") {
		t.Errorf("Expected circuit breaker error message, got %s", rec4.Body.String())
	}
}

// TestCircuitBreaker_StateTransitions tests Closed → Open → Half-Open → Closed transitions.
func TestCircuitBreaker_StateTransitions(t *testing.T) {
	router := fursy.New()

	var failCount int32
	var states []State
	var mu sync.Mutex

	cb := CircuitBreakerWithConfig(CircuitBreakerConfig{
		ConsecutiveFailures: 2,
		Timeout:             100 * time.Millisecond,
		MaxRequests:         1,
		OnStateChange: func(_ /* from */, to State) {
			mu.Lock()
			states = append(states, to)
			mu.Unlock()
		},
	})
	router.Use(cb)

	router.Handle("GET", "/test", func(c *fursy.Context) error {
		count := atomic.LoadInt32(&failCount)
		if count < 2 {
			atomic.AddInt32(&failCount, 1)
			return errors.New("fail")
		}
		// Success after 2 failures
		return c.String(http.StatusOK, "OK")
	})

	// 1. Closed state: 2 failures → Open
	for i := 0; i < 2; i++ {
		req := httptest.NewRequest(http.MethodGet, "/test", http.NoBody)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
	}

	// Verify Open state
	req3 := httptest.NewRequest(http.MethodGet, "/test", http.NoBody)
	rec3 := httptest.NewRecorder()
	router.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusServiceUnavailable {
		t.Errorf("Expected circuit open, got %d", rec3.Code)
	}

	// 2. Wait for timeout → Half-Open
	time.Sleep(150 * time.Millisecond)

	// 3. Half-Open state: success → Closed
	req4 := httptest.NewRequest(http.MethodGet, "/test", http.NoBody)
	rec4 := httptest.NewRecorder()
	router.ServeHTTP(rec4, req4)

	if rec4.Code != http.StatusOK {
		t.Errorf("Expected success in half-open, got %d", rec4.Code)
	}

	// Verify state transitions
	time.Sleep(50 * time.Millisecond) // Wait for callbacks
	mu.Lock()
	defer mu.Unlock()

	if len(states) < 2 {
		t.Fatalf("Expected at least 2 state transitions, got %d: %v", len(states), states)
	}

	if states[0] != StateOpen {
		t.Errorf("First transition should be to Open, got %s", states[0])
	}

	// Note: Half-Open transition happens before request, Closed after success
	hasHalfOpen := false
	hasClosed := false
	for _, s := range states {
		if s == StateHalfOpen {
			hasHalfOpen = true
		}
		if s == StateClosed {
			hasClosed = true
		}
	}

	if !hasHalfOpen {
		t.Error("Expected Half-Open state transition")
	}
	if !hasClosed {
		t.Error("Expected Closed state transition")
	}
}

// TestCircuitBreaker_WindowBasedRatio tests count-based window threshold.
func TestCircuitBreaker_WindowBasedRatio(t *testing.T) {
	router := fursy.New()

	var requestCount int32

	cb := CircuitBreakerWithConfig(CircuitBreakerConfig{
		FailureThreshold: 3, // 3 failures
		RequestWindow:    5, // out of 5 requests (60% failure rate)
		Timeout:          1 * time.Second,
	})
	router.Use(cb)

	router.Handle("GET", "/test", func(c *fursy.Context) error {
		count := atomic.AddInt32(&requestCount, 1)
		// Fail requests 1, 3, 5 (3 failures out of 5)
		if count == 1 || count == 3 || count == 5 {
			return errors.New("fail")
		}
		return c.String(http.StatusOK, "OK")
	})

	// Send 5 requests (3 failures, 2 successes)
	for i := 0; i < 5; i++ {
		req := httptest.NewRequest(http.MethodGet, "/test", http.NoBody)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
	}

	// 6th request should be blocked (circuit open after 5th request failed)
	req6 := httptest.NewRequest(http.MethodGet, "/test", http.NoBody)
	rec6 := httptest.NewRecorder()
	router.ServeHTTP(rec6, req6)

	if rec6.Code != http.StatusServiceUnavailable {
		t.Errorf("Expected circuit open (503) after ratio threshold, got %d", rec6.Code)
	}
}

// TestCircuitBreaker_TimeBasedWindow tests time-based window threshold.
func TestCircuitBreaker_TimeBasedWindow(t *testing.T) {
	router := fursy.New()

	cb := CircuitBreakerWithConfig(CircuitBreakerConfig{
		FailureThreshold: 3,
		TimeWindow:       500 * time.Millisecond,
		Timeout:          1 * time.Second,
	})
	router.Use(cb)

	router.Handle("GET", "/test", func(_ *fursy.Context) error {
		return errors.New("fail")
	})

	// Send 3 failures within 500ms
	for i := 0; i < 3; i++ {
		req := httptest.NewRequest(http.MethodGet, "/test", http.NoBody)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		time.Sleep(50 * time.Millisecond)
	}

	// Next request should be blocked (circuit open)
	req4 := httptest.NewRequest(http.MethodGet, "/test", http.NoBody)
	rec4 := httptest.NewRecorder()
	router.ServeHTTP(rec4, req4)

	if rec4.Code != http.StatusServiceUnavailable {
		t.Errorf("Expected circuit open after time window threshold, got %d", rec4.Code)
	}
}

// TestCircuitBreaker_HalfOpenMaxRequests tests MaxRequests limit in Half-Open state.
func TestCircuitBreaker_HalfOpenMaxRequests(t *testing.T) {
	router := fursy.New()

	var requestCount int32

	cb := CircuitBreakerWithConfig(CircuitBreakerConfig{
		ConsecutiveFailures: 2,
		Timeout:             100 * time.Millisecond,
		MaxRequests:         2, // Allow 2 requests in Half-Open
	})
	router.Use(cb)

	router.Handle("GET", "/test", func(c *fursy.Context) error {
		count := atomic.AddInt32(&requestCount, 1)
		if count <= 2 {
			return errors.New("fail")
		}
		return c.String(http.StatusOK, "OK")
	})

	// Trigger circuit open (2 failures)
	for i := 0; i < 2; i++ {
		req := httptest.NewRequest(http.MethodGet, "/test", http.NoBody)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
	}

	// Wait for timeout → Half-Open
	time.Sleep(150 * time.Millisecond)

	// Send MaxRequests (2) successful requests in Half-Open
	for i := 0; i < 2; i++ {
		req := httptest.NewRequest(http.MethodGet, "/test", http.NoBody)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Errorf("Request %d in half-open should succeed, got %d", i+1, rec.Code)
		}
	}

	// Circuit should now be Closed, next request should succeed
	req := httptest.NewRequest(http.MethodGet, "/test", http.NoBody)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("Expected success after half-open recovery, got %d", rec.Code)
	}
}

// TestCircuitBreaker_CustomReadyToTrip tests custom ReadyToTrip callback.
func TestCircuitBreaker_CustomReadyToTrip(t *testing.T) {
	router := fursy.New()

	var failCount int32

	cb := CircuitBreakerWithConfig(CircuitBreakerConfig{
		ReadyToTrip: func(counts Counts) bool {
			// Custom logic: trip if failure rate > 70%
			if counts.Requests < 10 {
				return false
			}
			failureRate := float64(counts.TotalFailures) / float64(counts.Requests)
			return failureRate > 0.7
		},
		Timeout: 1 * time.Second,
	})
	router.Use(cb)

	router.Handle("GET", "/test", func(c *fursy.Context) error {
		count := atomic.AddInt32(&failCount, 1)
		// 8 failures out of 10 requests (80% failure rate)
		if count <= 8 {
			return errors.New("fail")
		}
		return c.String(http.StatusOK, "OK")
	})

	// Send 10 requests (8 failures, 2 successes)
	for i := 0; i < 10; i++ {
		req := httptest.NewRequest(http.MethodGet, "/test", http.NoBody)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
	}

	// 11th request should be blocked (circuit open after 8th failure exceeded 70% threshold)
	req11 := httptest.NewRequest(http.MethodGet, "/test", http.NoBody)
	rec11 := httptest.NewRecorder()
	router.ServeHTTP(rec11, req11)

	if rec11.Code != http.StatusServiceUnavailable {
		t.Errorf("Expected circuit open with custom ReadyToTrip, got %d", rec11.Code)
	}
}

// TestCircuitBreaker_CustomIsSuccessful tests custom IsSuccessful callback.
func TestCircuitBreaker_CustomIsSuccessful(t *testing.T) {
	router := fursy.New()

	cb := CircuitBreakerWithConfig(CircuitBreakerConfig{
		ConsecutiveFailures: 2,
		IsSuccessful: func(c *fursy.Context) bool {
			// Custom logic: 4xx errors are also failures
			if rw, ok := c.Response.(interface{ Status() int }); ok {
				status := rw.Status()
				return status >= 200 && status < 400
			}
			return true
		},
		Timeout: 1 * time.Second,
	})
	router.Use(cb)

	router.Handle("GET", "/test", func(_ *fursy.Context) error {
		// Return 400 (will be considered failure with custom IsSuccessful)
		return errors.New("bad request")
	})

	// Send 2 requests with 400 status
	for i := 0; i < 2; i++ {
		req := httptest.NewRequest(http.MethodGet, "/test", http.NoBody)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
	}

	// 3rd request should be blocked (circuit open)
	req3 := httptest.NewRequest(http.MethodGet, "/test", http.NoBody)
	rec3 := httptest.NewRecorder()
	router.ServeHTTP(rec3, req3)

	if rec3.Code != http.StatusServiceUnavailable {
		t.Errorf("Expected circuit open with custom IsSuccessful, got %d", rec3.Code)
	}
}

// TestCircuitBreaker_CustomErrorHandler tests custom error handler.
func TestCircuitBreaker_CustomErrorHandler(t *testing.T) {
	router := fursy.New()

	cb := CircuitBreakerWithConfig(CircuitBreakerConfig{
		ConsecutiveFailures: 1,
		ErrorHandler: func(c *fursy.Context) error {
			return c.JSON(http.StatusTooManyRequests, map[string]string{
				"error":       "circuit_breaker_open",
				"retry_after": "60s",
			})
		},
		Timeout: 1 * time.Second,
	})
	router.Use(cb)

	router.Handle("GET", "/test", func(_ *fursy.Context) error {
		return errors.New("fail")
	})

	// Trigger circuit open
	req1 := httptest.NewRequest(http.MethodGet, "/test", http.NoBody)
	rec1 := httptest.NewRecorder()
	router.ServeHTTP(rec1, req1)

	// Next request should use custom error handler
	req2 := httptest.NewRequest(http.MethodGet, "/test", http.NoBody)
	rec2 := httptest.NewRecorder()
	router.ServeHTTP(rec2, req2)

	if rec2.Code != http.StatusTooManyRequests {
		t.Errorf("Expected custom error status 429, got %d", rec2.Code)
	}

	if !contains(rec2.Body.String(), "circuit_breaker_open") {
		t.Errorf("Expected custom error message, got %s", rec2.Body.String())
	}
}

// TestCircuitBreaker_Skipper tests the Skipper functionality.
func TestCircuitBreaker_Skipper(t *testing.T) {
	router := fursy.New()

	cb := CircuitBreakerWithConfig(CircuitBreakerConfig{
		ConsecutiveFailures: 1,
		Skipper: func(c *fursy.Context) bool {
			// Skip circuit breaker for /health endpoint
			return c.Request.URL.Path == "/health"
		},
		Timeout: 1 * time.Second,
	})
	router.Use(cb)

	router.Handle("GET", "/test", func(_ *fursy.Context) error {
		return errors.New("fail")
	})

	router.Handle("GET", "/health", func(c *fursy.Context) error {
		return c.String(http.StatusOK, "healthy")
	})

	// Trigger circuit open on /test
	req1 := httptest.NewRequest(http.MethodGet, "/test", http.NoBody)
	rec1 := httptest.NewRecorder()
	router.ServeHTTP(rec1, req1)

	// /test should be blocked
	req2 := httptest.NewRequest(http.MethodGet, "/test", http.NoBody)
	rec2 := httptest.NewRecorder()
	router.ServeHTTP(rec2, req2)

	if rec2.Code != http.StatusServiceUnavailable {
		t.Errorf("Expected circuit open on /test, got %d", rec2.Code)
	}

	// /health should still work (skipped)
	req3 := httptest.NewRequest(http.MethodGet, "/health", http.NoBody)
	rec3 := httptest.NewRecorder()
	router.ServeHTTP(rec3, req3)

	if rec3.Code != http.StatusOK {
		t.Errorf("Expected /health to work (skipped), got %d", rec3.Code)
	}
}

// TestCircuitBreaker_HelperFunctions tests helper constructors.
func TestCircuitBreaker_HelperFunctions(t *testing.T) {
	t.Run("CircuitBreakerConsecutive", func(t *testing.T) {
		router := fursy.New()
		router.Use(CircuitBreakerConsecutive(2, 1*time.Second))

		router.Handle("GET", "/test", func(_ *fursy.Context) error {
			return errors.New("fail")
		})

		// 2 failures → circuit open
		for i := 0; i < 2; i++ {
			req := httptest.NewRequest(http.MethodGet, "/test", http.NoBody)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
		}

		req3 := httptest.NewRequest(http.MethodGet, "/test", http.NoBody)
		rec3 := httptest.NewRecorder()
		router.ServeHTTP(rec3, req3)

		if rec3.Code != http.StatusServiceUnavailable {
			t.Errorf("Expected circuit open, got %d", rec3.Code)
		}
	})

	t.Run("CircuitBreakerRatio", func(t *testing.T) {
		router := fursy.New()
		router.Use(CircuitBreakerRatio(2, 3, 1*time.Second)) // 2 failures out of 3 requests

		var count int32
		router.Handle("GET", "/test", func(c *fursy.Context) error {
			n := atomic.AddInt32(&count, 1)
			if n <= 2 {
				return errors.New("fail")
			}
			return c.String(http.StatusOK, "OK")
		})

		// 3 requests (2 failures, 1 success) → circuit open
		for i := 0; i < 3; i++ {
			req := httptest.NewRequest(http.MethodGet, "/test", http.NoBody)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
		}

		req4 := httptest.NewRequest(http.MethodGet, "/test", http.NoBody)
		rec4 := httptest.NewRecorder()
		router.ServeHTTP(rec4, req4)

		if rec4.Code != http.StatusServiceUnavailable {
			t.Errorf("Expected circuit open with ratio, got %d", rec4.Code)
		}
	})

	t.Run("CircuitBreakerTimeWindow", func(t *testing.T) {
		router := fursy.New()
		router.Use(CircuitBreakerTimeWindow(2, 500*time.Millisecond, 1*time.Second))

		router.Handle("GET", "/test", func(_ *fursy.Context) error {
			return errors.New("fail")
		})

		// 2 failures within 500ms → circuit open
		for i := 0; i < 2; i++ {
			req := httptest.NewRequest(http.MethodGet, "/test", http.NoBody)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			time.Sleep(50 * time.Millisecond)
		}

		req3 := httptest.NewRequest(http.MethodGet, "/test", http.NoBody)
		rec3 := httptest.NewRecorder()
		router.ServeHTTP(rec3, req3)

		if rec3.Code != http.StatusServiceUnavailable {
			t.Errorf("Expected circuit open with time window, got %d", rec3.Code)
		}
	})
}

// TestCircuitBreaker_ConcurrentRequests tests thread-safety.
func TestCircuitBreaker_ConcurrentRequests(t *testing.T) {
	router := fursy.New()

	router.Use(CircuitBreakerWithConfig(CircuitBreakerConfig{
		ConsecutiveFailures: 10,
		Timeout:             1 * time.Second,
	}))

	router.Handle("GET", "/test", func(c *fursy.Context) error {
		return c.String(http.StatusOK, "OK")
	})

	// Send 100 concurrent requests
	var wg sync.WaitGroup
	successCount := atomic.Int32{}

	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()

			req := httptest.NewRequest(http.MethodGet, "/test", http.NoBody)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if rec.Code == http.StatusOK {
				successCount.Add(1)
			}
		}()
	}

	wg.Wait()

	if successCount.Load() != 100 {
		t.Errorf("Expected 100 successful requests, got %d", successCount.Load())
	}
}

// TestCircuitBreaker_StateString tests State.String() method.
func TestCircuitBreaker_StateString(t *testing.T) {
	tests := []struct {
		state    State
		expected string
	}{
		{StateClosed, "closed"},
		{StateOpen, "open"},
		{StateHalfOpen, "half-open"},
		{State(999), "unknown"},
	}

	for _, tt := range tests {
		t.Run(tt.expected, func(t *testing.T) {
			if got := tt.state.String(); got != tt.expected {
				t.Errorf("State.String() = %s, want %s", got, tt.expected)
			}
		})
	}
}

// TestCircuitBreaker_DefaultConstructor tests that CircuitBreaker() uses sensible defaults.
func TestCircuitBreaker_DefaultConstructor(t *testing.T) {
	router := fursy.New()
	router.Use(CircuitBreaker())

	var failCount int32

	router.Handle("GET", "/test", func(c *fursy.Context) error {
		count := atomic.AddInt32(&failCount, 1)
		if count <= 5 {
			return errors.New("simulated failure")
		}
		return c.String(http.StatusOK, "OK")
	})

	// Default threshold is 5 consecutive failures.
	for i := 0; i < 5; i++ {
		req := httptest.NewRequest(http.MethodGet, "/test", http.NoBody)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
	}

	// 6th request should be blocked (circuit open after 5 consecutive failures).
	req := httptest.NewRequest(http.MethodGet, "/test", http.NoBody)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("expected circuit open (503) with default constructor, got %d", rec.Code)
	}
}

// TestCircuitBreakerWithName_SetsName tests CircuitBreakerWithName sets the name correctly.
func TestCircuitBreakerWithName_SetsName(t *testing.T) {
	router := fursy.New()

	// CircuitBreakerWithName must produce working middleware (named "payments").
	router.Use(CircuitBreakerWithName("payments", CircuitBreakerConfig{
		ConsecutiveFailures: 2,
		Timeout:             1 * time.Second,
	}))

	router.Handle("GET", "/pay", func(_ *fursy.Context) error {
		return errors.New("payment gateway down")
	})

	// 2 failures → open.
	for i := 0; i < 2; i++ {
		req := httptest.NewRequest(http.MethodGet, "/pay", http.NoBody)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
	}

	// 3rd request should be blocked.
	req := httptest.NewRequest(http.MethodGet, "/pay", http.NoBody)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("CircuitBreakerWithName: expected 503, got %d", rec.Code)
	}
}

// TestCircuitBreaker_GetState tests GetState returns the current state.
func TestCircuitBreaker_GetState(t *testing.T) {
	cb := &circuitBreaker{
		state:  StateClosed,
		counts: Counts{},
	}

	t.Run("initial state is closed", func(t *testing.T) {
		if got := cb.GetState(); got != StateClosed {
			t.Errorf("expected StateClosed, got %s", got)
		}
	})

	t.Run("open state", func(t *testing.T) {
		cb.mu.Lock()
		cb.state = StateOpen
		cb.mu.Unlock()

		if got := cb.GetState(); got != StateOpen {
			t.Errorf("expected StateOpen, got %s", got)
		}
	})

	t.Run("half-open state", func(t *testing.T) {
		cb.mu.Lock()
		cb.state = StateHalfOpen
		cb.mu.Unlock()

		if got := cb.GetState(); got != StateHalfOpen {
			t.Errorf("expected StateHalfOpen, got %s", got)
		}
	})
}

// TestCircuitBreaker_GetCounts tests GetCounts returns a copy of current counts.
func TestCircuitBreaker_GetCounts(t *testing.T) {
	cb := &circuitBreaker{
		state: StateClosed,
		counts: Counts{
			Requests:             10,
			TotalSuccesses:       7,
			TotalFailures:        3,
			ConsecutiveSuccesses: 2,
			ConsecutiveFailures:  1,
		},
	}

	counts := cb.GetCounts()

	if counts.Requests != 10 {
		t.Errorf("expected Requests 10, got %d", counts.Requests)
	}

	if counts.TotalSuccesses != 7 {
		t.Errorf("expected TotalSuccesses 7, got %d", counts.TotalSuccesses)
	}

	if counts.TotalFailures != 3 {
		t.Errorf("expected TotalFailures 3, got %d", counts.TotalFailures)
	}

	if counts.ConsecutiveSuccesses != 2 {
		t.Errorf("expected ConsecutiveSuccesses 2, got %d", counts.ConsecutiveSuccesses)
	}

	if counts.ConsecutiveFailures != 1 {
		t.Errorf("expected ConsecutiveFailures 1, got %d", counts.ConsecutiveFailures)
	}

	// GetCounts must return a copy — modifying it must not affect the internal state.
	counts.Requests = 999
	if cb.GetCounts().Requests == 999 {
		t.Error("GetCounts should return a copy, not a reference")
	}
}

// TestCircuitBreaker_Reset tests Reset returns the circuit breaker to closed state.
func TestCircuitBreaker_Reset(t *testing.T) {
	cb := &circuitBreaker{
		state: StateOpen,
		counts: Counts{
			Requests:            5,
			TotalFailures:       5,
			ConsecutiveFailures: 5,
		},
		expiry:   time.Now().Add(10 * time.Minute),
		requests: []requestRecord{{timestamp: time.Now(), success: false}},
	}

	cb.Reset()

	if cb.GetState() != StateClosed {
		t.Errorf("after Reset, expected StateClosed, got %s", cb.GetState())
	}

	counts := cb.GetCounts()

	if counts.Requests != 0 {
		t.Errorf("after Reset, expected Requests 0, got %d", counts.Requests)
	}

	if counts.TotalFailures != 0 {
		t.Errorf("after Reset, expected TotalFailures 0, got %d", counts.TotalFailures)
	}

	if counts.ConsecutiveFailures != 0 {
		t.Errorf("after Reset, expected ConsecutiveFailures 0, got %d", counts.ConsecutiveFailures)
	}

	cb.mu.RLock()
	isZeroExpiry := cb.expiry.IsZero()
	isNilRequests := cb.requests == nil
	cb.mu.RUnlock()

	if !isZeroExpiry {
		t.Error("after Reset, expiry should be zero time")
	}

	if !isNilRequests {
		t.Error("after Reset, requests slice should be nil")
	}
}

// TestCircuitBreaker_FormatState tests FormatState formats the state correctly.
func TestCircuitBreaker_FormatState(t *testing.T) {
	cb := &circuitBreaker{
		state: StateClosed,
		counts: Counts{
			Requests:            10,
			TotalSuccesses:      8,
			TotalFailures:       2,
			ConsecutiveFailures: 0,
		},
	}

	result := FormatState(cb)

	expected := "State: closed, Requests: 10, Successes: 8, Failures: 2, Consecutive Failures: 0"
	if result != expected {
		t.Errorf("FormatState = %q, want %q", result, expected)
	}

	// Verify it reflects state changes.
	cb.mu.Lock()
	cb.state = StateOpen
	cb.counts.ConsecutiveFailures = 5
	cb.mu.Unlock()

	result = FormatState(cb)

	if result[:12] != "State: open," {
		t.Errorf("FormatState after state change should start with 'State: open,', got %q", result)
	}
}

// contains checks if a string contains a substring.
func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > len(substr) && containsSubstring(s, substr))
}

func containsSubstring(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

// TestCircuitBreaker_4xxProblemNotCountedAsFailure tests that returning a 4xx Problem
// from a handler does not trip the circuit breaker (Bug #16).
// A 404 "user not found" is a client error, not a backend failure.
func TestCircuitBreaker_4xxProblemNotCountedAsFailure(t *testing.T) {
	router := fursy.New()

	cb := CircuitBreakerWithConfig(CircuitBreakerConfig{
		ConsecutiveFailures: 3,
		Timeout:             1 * time.Second,
	})
	router.Use(cb)

	router.Handle("GET", "/users/:id", func(_ *fursy.Context) error {
		// Idiomatic fursy pattern: return Problem as error for 4xx.
		return fursy.NewProblem(http.StatusNotFound, "Not Found", "user not found")
	})

	// Send ConsecutiveFailures+1 requests, all returning 404 Problem.
	for i := 0; i < 4; i++ {
		req := httptest.NewRequest(http.MethodGet, "/users/999", http.NoBody)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		// The 4th request must NOT be 503 (circuit must stay CLOSED).
		if rec.Code == http.StatusServiceUnavailable {
			t.Fatalf("Request %d: circuit opened after 4xx Problem responses — "+
				"client errors should not trip the circuit breaker", i+1)
		}
	}
}

// TestCircuitBreaker_5xxProblemCountedAsFailure verifies that 5xx Problems still trip the breaker.
func TestCircuitBreaker_5xxProblemCountedAsFailure(t *testing.T) {
	router := fursy.New()

	cb := CircuitBreakerWithConfig(CircuitBreakerConfig{
		ConsecutiveFailures: 3,
		Timeout:             1 * time.Second,
	})
	router.Use(cb)

	router.Handle("GET", "/test", func(_ *fursy.Context) error {
		return fursy.NewProblem(http.StatusInternalServerError, "Internal Server Error", "db connection failed")
	})

	// 3 failures with 500 Problem → circuit open.
	for i := 0; i < 3; i++ {
		req := httptest.NewRequest(http.MethodGet, "/test", http.NoBody)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
	}

	// 4th request should be blocked.
	req := httptest.NewRequest(http.MethodGet, "/test", http.NoBody)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("Expected circuit open (503) after 5xx Problem errors, got %d", rec.Code)
	}
}

// TestCircuitBreaker_RequestWindowIsSlidingNotCumulative tests that counts in a
// count-based RequestWindow are sliding, not cumulative (Bug #18).
// With FailureThreshold=5 and RequestWindow=10, the breaker should check the
// LAST 10 requests, not ALL requests ever. At 5% actual failure rate the circuit
// must stay closed because any window of 10 requests has at most 1 failure.
func TestCircuitBreaker_RequestWindowIsSlidingNotCumulative(t *testing.T) {
	router := fursy.New()

	var requestCount int32

	cb := CircuitBreakerWithConfig(CircuitBreakerConfig{
		FailureThreshold: 5,
		RequestWindow:    10,
		Timeout:          1 * time.Second,
	})
	router.Use(cb)

	router.Handle("GET", "/test", func(c *fursy.Context) error {
		n := atomic.AddInt32(&requestCount, 1)
		// Fail every 20th request = 5% failure rate.
		if n%20 == 0 {
			return errors.New("occasional failure")
		}
		return c.String(http.StatusOK, "OK")
	})

	// Send 120 requests with 5% failure rate (6 failures total, but never
	// more than 1 failure in any window of 10 consecutive requests).
	// With cumulative counting, the breaker wrongly trips at request ~101
	// (5 cumulative failures, Requests >= 10).
	for i := 0; i < 120; i++ {
		req := httptest.NewRequest(http.MethodGet, "/test", http.NoBody)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code == http.StatusServiceUnavailable {
			t.Fatalf("Request %d: circuit opened at 5%% failure rate — "+
				"RequestWindow counts are cumulative instead of sliding", i+1)
		}
	}
}

// TestCbResponseWriter_Flush tests that the circuit breaker wrapper implements http.Flusher.
func TestCbResponseWriter_Flush(t *testing.T) {
	w := httptest.NewRecorder()
	cbrw := &cbResponseWriter{
		ResponseWriter: w,
	}

	flusher, ok := interface{}(cbrw).(http.Flusher)
	if !ok {
		t.Fatal("cbResponseWriter should implement http.Flusher")
	}

	flusher.Flush()

	if !w.Flushed {
		t.Error("Flush should delegate to underlying ResponseWriter")
	}
}

// TestCbResponseWriter_Unwrap tests the Unwrap method.
func TestCbResponseWriter_Unwrap(t *testing.T) {
	w := httptest.NewRecorder()
	cbrw := &cbResponseWriter{
		ResponseWriter: w,
	}

	unwrapped := cbrw.Unwrap()
	if unwrapped != w {
		t.Error("Unwrap should return the original ResponseWriter")
	}
}

// TestCbResponseWriter_EarlyHintsNotCommitted verifies that informational 1xx
// responses do not commit the wrapper or become the recorded status.
func TestCbResponseWriter_EarlyHintsNotCommitted(t *testing.T) {
	w := httptest.NewRecorder()
	cbrw := &cbResponseWriter{ResponseWriter: w}

	cbrw.WriteHeader(http.StatusEarlyHints)
	if cbrw.written || cbrw.Status() != 0 {
		t.Fatalf("103 must not commit: written=%v status=%d", cbrw.written, cbrw.Status())
	}

	cbrw.WriteHeader(http.StatusServiceUnavailable)
	if !cbrw.written || cbrw.Status() != http.StatusServiceUnavailable {
		t.Errorf("final state: written=%v status=%d, want committed 503", cbrw.written, cbrw.Status())
	}
}
