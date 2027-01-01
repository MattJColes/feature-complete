package gateway

import (
	"net/http"
	"sync"
	"testing"
)

// TestControlClientIsBuiltOnce: serveMisses polls every two seconds, so the
// default client is built once and reused. Each call building its own
// transport would leak it and its connections.
func TestControlClientIsBuiltOnce(t *testing.T) {
	c := &Client{Base: "http://127.0.0.1:9", Token: testToken}
	const calls = 16
	got := make([]*http.Client, calls)
	var wg sync.WaitGroup
	for i := range got {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got[i] = c.http()
		}()
	}
	wg.Wait()
	for _, c2 := range got {
		if c2 != got[0] {
			t.Fatal("each call built a new client")
		}
	}
	if got[0].Timeout != clientTimeout {
		t.Errorf("timeout %v, want %v", got[0].Timeout, clientTimeout)
	}
	own := &http.Client{}
	if c2 := (&Client{HTTP: own}).http(); c2 != own {
		t.Error("the HTTP field was ignored")
	}
}
