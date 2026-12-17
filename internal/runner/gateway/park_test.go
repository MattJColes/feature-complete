package gateway

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/core/deps"
)

func TestParkAnUnmatchedCallForTheRunner(t *testing.T) {
	g := start(t)
	if err := g.control.EnableSynthesis(t.Context()); err != nil {
		t.Fatal(err)
	}
	done := make(chan int, 1)
	go func() {
		req, err := http.NewRequestWithContext(t.Context(), "POST", "https://pay.test/pay", strings.NewReader(`{"password":"secret-test-value"}`))
		if err != nil {
			done <- 0
			return
		}
		resp, err := g.app.Do(req)
		if err != nil {
			done <- 0
			return
		}
		defer func() { _ = resp.Body.Close() }()
		body, _ := io.ReadAll(resp.Body)
		if string(body) != "paid" {
			done <- 0
			return
		}
		done <- resp.StatusCode
	}()
	p, err := g.control.Next(t.Context())
	if err != nil || p.ID == 0 || p.Call.Host != "pay.test" || strings.Contains(p.Call.Request.Body, "secret-test-value") {
		t.Fatalf("got %+v, %v", p, err)
	}
	if err := g.control.Resolve(t.Context(), p.ID, deps.Answer{Status: 201, Body: []byte("paid")}); err != nil {
		t.Fatal(err)
	}
	if got := <-done; got != 201 {
		t.Errorf("reply %d", got)
	}
	if calls := g.calls(t); len(calls) != 1 || calls[0].AnsweredBy != "synthesised" {
		t.Errorf("calls %+v", calls)
	}
}
