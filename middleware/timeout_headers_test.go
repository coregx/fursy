// Copyright 2025 coregx. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/coregx/fursy"
)

// TestTimeout_RestoresHeadersAfterInPlaceMutation verifies that the header
// snapshot copies value slices: an in-place mutation of a value by the handler
// chain must not survive into the timeout response.
func TestTimeout_RestoresHeadersAfterInPlaceMutation(t *testing.T) {
	r := fursy.New()
	r.Use(func(c *fursy.Context) error {
		c.SetHeader("X-Outer", "original")
		return c.Next()
	})
	r.Use(Timeout(testTimeout))
	r.Handle("GET", "/", func(c *fursy.Context) error {
		c.Response.Header()["X-Outer"][0] = "changed"
		return waitForDeadline(c)
	})

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/", http.NoBody))

	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected status 503, got %d", w.Code)
	}
	if got := w.Header().Get("X-Outer"); got != "original" {
		t.Errorf("X-Outer = %q, want original (snapshot was mutated in place)", got)
	}
}
