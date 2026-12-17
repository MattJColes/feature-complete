package deps

import (
	"encoding/json"
	"testing"
)

func book(t *testing.T, files ...string) *Book {
	t.Helper()
	v := validator(t)
	var parsed []FakeFile
	for i := 0; i+1 < len(files); i += 2 {
		f, err := ParseFakeFile(files[i], []byte(files[i+1]), v)
		if err != nil {
			t.Fatal(err)
		}
		parsed = append(parsed, f)
	}
	b, err := NewBook(parsed)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

const ordered = `
- request: {method: POST, path: /v1/charges, body: {amount: 2000, card: {brand: visa}}}
  response: {status: 200, body: {id: ch_1}}
- request: {method: POST, path: /v1/charges, body: {amount: 2000}}
  response: {status: 402, body: {error: declined}}
- request: {method: POST, path: /v1/charges, body: {amount: 3000}}
  response: {status: 200, body: {id: ch_3}}
- request: {method: GET, path: /v1/charges, query: {limit: 2}}
  response: {status: 200, body_text: two}
- request: {method: GET, path: /v1/charges}
  response: {status: 200, headers: {Content-Type: text/csv}, body_text: "id\nch_1\n"}
`

// TestBookAnswers is the matching table: method and path exact, the query
// ignored unless the pair names one, named body fields matched as a subset
// in a JSON or form body, and matching pairs answering in order with the
// last one repeating.
func TestBookAnswers(t *testing.T) {
	type call struct {
		method, path, query, ctype, body string
		status                           int
		reason                           string
		body2                            string
	}
	cases := []struct {
		name  string
		calls []call
	}{
		{"json subset, in order, last repeats", []call{
			{method: "POST", path: "/v1/charges", ctype: "application/json", body: `{"amount": 2000, "currency": "aud", "card": {"brand": "visa", "last4": "4242"}}`, status: 200, body2: `{"id":"ch_1"}`},
			{method: "POST", path: "/v1/charges", ctype: "application/json", body: `{"amount": 2000, "card": {"brand": "visa"}}`, status: 402},
			{method: "POST", path: "/v1/charges", ctype: "application/json", body: `{"amount": 2000, "card": {"brand": "visa"}}`, status: 402},
		}},
		{"a field that differs matches fewer pairs", []call{
			{method: "POST", path: "/v1/charges", ctype: "application/json; charset=utf-8", body: `{"amount": 2000}`, status: 402},
			{method: "POST", path: "/v1/charges", ctype: "application/json", body: `{"amount": 3000}`, status: 200, body2: `{"id":"ch_3"}`},
		}},
		{"form body", []call{
			{method: "POST", path: "/v1/charges", ctype: "application/x-www-form-urlencoded", body: "amount=3000&currency=aud", status: 200},
		}},
		{"query named by a pair", []call{
			{method: "GET", path: "/v1/charges", query: "limit=2&starting_after=ch_0", status: 200, body2: "two"},
			{method: "GET", path: "/v1/charges", query: "limit=3", status: 200, body2: "id\nch_1\n"},
		}},
		{"query ignored when no pair names one", []call{
			{method: "GET", path: "/v1/charges", query: "expand=x", status: 200, body2: "id\nch_1\n"},
		}},
		{"no matching pair", []call{
			{method: "DELETE", path: "/v1/charges", reason: RefusedNoMatch},
			{method: "POST", path: "/v1/charges", ctype: "application/json", body: `{"amount": 1}`, reason: RefusedNoMatch},
			{method: "POST", path: "/v1/charges", ctype: "application/json", body: `not json`, reason: RefusedNoMatch},
			{method: "POST", path: "/v1/charges/", ctype: "application/json", body: `{"amount": 3000}`, reason: RefusedNoMatch},
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			b := book(t, "fc/fakes/api.stripe.com.yml", ordered)
			for i, cl := range c.calls {
				ans, reason := b.Answer(Incoming{Host: "api.stripe.com", Method: cl.method, Path: cl.path, Query: cl.query,
					ContentType: cl.ctype, Body: []byte(cl.body)})
				if reason != cl.reason {
					t.Fatalf("call %d: refused %q, want %q", i, reason, cl.reason)
				}
				if reason != "" {
					continue
				}
				if ans.Status != cl.status || ans.File != "fc/fakes/api.stripe.com.yml" {
					t.Errorf("call %d: status %d from %q, want %d", i, ans.Status, ans.File, cl.status)
				}
				if cl.body2 != "" && string(ans.Body) != cl.body2 {
					t.Errorf("call %d: body %q, want %q", i, ans.Body, cl.body2)
				}
			}
		})
	}
}

func TestBookRefusesAHostWithNoFile(t *testing.T) {
	b := book(t, "fc/fakes/api.stripe.com.yml", ordered)
	if _, reason := b.Answer(Incoming{Host: "api.other.test", Method: "GET", Path: "/"}); reason != RefusedNoFake {
		t.Errorf("refused %q, want %q", reason, RefusedNoFake)
	}
	if !b.Has("api.stripe.com") || b.Has("api.other.test") {
		t.Error("Has is wrong")
	}
}

// TestBookResetStartsTheOrderAgain is a new criterion attempt: the order
// state starts over, as a clean page does.
func TestBookResetStartsTheOrderAgain(t *testing.T) {
	b := book(t, "fc/fakes/api.stripe.com.yml", ordered)
	in := Incoming{Host: "api.stripe.com", Method: "POST", Path: "/v1/charges", ContentType: "application/json",
		Body: []byte(`{"amount": 2000, "card": {"brand": "visa"}}`)}
	first, _ := b.Answer(in)
	second, _ := b.Answer(in)
	b.Reset()
	again, _ := b.Answer(in)
	if first.Status != 200 || second.Status != 402 || again.Status != 200 {
		t.Errorf("statuses %d, %d, after reset %d; want 200, 402, 200", first.Status, second.Status, again.Status)
	}
}

func TestBookDefaultsTheContentType(t *testing.T) {
	b := book(t, "fc/fakes/api.stripe.com.yml", ordered)
	ans, _ := b.Answer(Incoming{Host: "api.stripe.com", Method: "POST", Path: "/v1/charges", ContentType: "application/json", Body: []byte(`{"amount":3000}`)})
	if got := ans.Headers["Content-Type"]; got != "application/json" {
		t.Errorf("JSON body Content-Type = %q", got)
	}
	ans, _ = b.Answer(Incoming{Host: "api.stripe.com", Method: "GET", Path: "/v1/charges", Query: "limit=2"})
	if got := ans.Headers["Content-Type"]; got != "text/plain; charset=utf-8" {
		t.Errorf("text body Content-Type = %q", got)
	}
	ans, _ = b.Answer(Incoming{Host: "api.stripe.com", Method: "GET", Path: "/v1/charges"})
	if got := ans.Headers["Content-Type"]; got != "text/csv" {
		t.Errorf("the pair's own Content-Type = %q", got)
	}
}

func TestNewBookRefusesTwoFilesForOneHost(t *testing.T) {
	f := FakeFile{Host: "api.x.test", Path: "fc/fakes/api.x.test.yml", Pairs: []Pair{{Request: Request{Method: "GET", Path: "/"}, Response: Response{Status: 200}}}}
	if _, err := NewBook([]FakeFile{f, f}); err == nil {
		t.Error("NewBook accepted two files for one host")
	}
	raw, _ := json.Marshal(f)
	if len(raw) == 0 {
		t.Fatal("a fake file does not encode")
	}
}
