// Copyright 2025 coregx. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package opentelemetry

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestResponseWriters_InformationalStatus verifies that 1xx informational
// responses other than 101 do not commit the Telemetry response writers, so
// a final status is still recorded and forwarded.
func TestResponseWriters_InformationalStatus(t *testing.T) {
	t.Run("trace responseWriter", func(t *testing.T) {
		rec := httptest.NewRecorder()
		rw := &responseWriter{ResponseWriter: rec}

		rw.WriteHeader(http.StatusEarlyHints)
		if rw.wroteHeader {
			t.Fatal("103 Early Hints must not mark the trace writer written")
		}

		rw.WriteHeader(http.StatusServiceUnavailable)
		if !rw.wroteHeader || rw.statusCode != http.StatusServiceUnavailable {
			t.Errorf("final state: wroteHeader=%v status=%d, want committed 503", rw.wroteHeader, rw.statusCode)
		}
	})

	t.Run("metrics responseWriter", func(t *testing.T) {
		rec := httptest.NewRecorder()
		rw := &metricsResponseWriter{ResponseWriter: rec}

		rw.WriteHeader(http.StatusEarlyHints)
		if rw.wroteHeader {
			t.Fatal("103 Early Hints must not mark the metrics writer written")
		}

		rw.WriteHeader(http.StatusServiceUnavailable)
		if !rw.wroteHeader || rw.statusCode != http.StatusServiceUnavailable {
			t.Errorf("final state: wroteHeader=%v status=%d, want committed 503", rw.wroteHeader, rw.statusCode)
		}
	})
}
