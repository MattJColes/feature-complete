package sandbox

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestWaitHealthyWaitsThroughUnavailable(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) <= 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	if err := WaitHealthy(t.Context(), srv.URL, 5*time.Second, 10*time.Millisecond); err != nil {
		t.Fatalf("WaitHealthy: %v", err)
	}
	if calls.Load() != 4 {
		t.Errorf("polled %d times, want 4", calls.Load())
	}
}

func TestWaitHealthyTimesOutWithTheLastAnswer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	err := WaitHealthy(t.Context(), srv.URL, 100*time.Millisecond, 10*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "503") {
		t.Fatalf("WaitHealthy error %v, want a timeout naming 503", err)
	}
}

func TestWaitHealthyDoesNotCountARedirect(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/login", http.StatusFound)
	}))
	defer srv.Close()
	err := WaitHealthy(t.Context(), srv.URL, 100*time.Millisecond, 10*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "302") {
		t.Fatalf("WaitHealthy error %v, want a timeout naming 302", err)
	}
}

func TestWaitHealthyReportsARefusedConnection(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close()
	err := WaitHealthy(t.Context(), url, 100*time.Millisecond, 10*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "refused") {
		t.Fatalf("WaitHealthy error %v, want the connection error", err)
	}
}

func TestWaitHealthyStopsWithItsContext(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := WaitHealthy(ctx, srv.URL, time.Minute, 10*time.Millisecond); err == nil {
		t.Fatal("WaitHealthy ignored a cancelled context")
	}
}

func TestWaitHealthyIgnoresTheProxyEnvironment(t *testing.T) {
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:1")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	if err := WaitHealthy(t.Context(), srv.URL, time.Second, 10*time.Millisecond); err != nil {
		t.Fatalf("WaitHealthy went through the proxy: %v", err)
	}
}
