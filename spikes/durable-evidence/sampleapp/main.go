// Command sampleapp is the tiny app under test for the spike. It serves one
// HTML form that POSTs JSON to /api/submit, and counts the submissions it
// receives. GET /api/count returns that count, so the harness can prove a
// form was submitted exactly once.
package main

import (
	"encoding/json"
	"log"
	"net/http"
	"sync"
)

const page = `<!doctype html>
<html lang="en">
<head><meta charset="utf-8"><title>Spike sample app</title>
<style>body{font-family:sans-serif;margin:2rem}#result{margin-top:1rem;font-weight:bold}</style>
</head>
<body>
<h1>Feedback</h1>
<form id="f">
  <label>Name <input id="name" name="name" required></label>
  <button id="submit" type="submit">Send</button>
</form>
<p id="result">Submissions so far: <span id="count">?</span></p>
<script>
async function refresh() {
  const r = await fetch('/api/count');
  document.getElementById('count').textContent = (await r.json()).count;
}
document.getElementById('f').addEventListener('submit', async (e) => {
  e.preventDefault();
  const r = await fetch('/api/submit', {method: 'POST',
    headers: {'Content-Type': 'application/json'},
    body: JSON.stringify({name: document.getElementById('name').value})});
  const body = await r.json();
  document.getElementById('count').textContent = body.count;
  document.getElementById('result').dataset.done = 'yes';
});
refresh();
</script>
</body>
</html>`

func main() {
	var mu sync.Mutex
	count := 0
	names := []string{}

	writeJSON := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(page))
	})
	mux.HandleFunc("POST /api/submit", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Name string `json:"name"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		mu.Lock()
		count++
		names = append(names, in.Name)
		c := count
		mu.Unlock()
		log.Printf("submit name=%q count=%d", in.Name, c)
		writeJSON(w, map[string]any{"count": c})
	})
	mux.HandleFunc("GET /api/count", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		writeJSON(w, map[string]any{"count": count, "names": names})
	})
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	})
	log.Println("listening on :8080")
	log.Fatal(http.ListenAndServe(":8080", mux))
}
