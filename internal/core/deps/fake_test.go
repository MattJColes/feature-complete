package deps

import (
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
)

func validator(t *testing.T) *contract.Validator {
	t.Helper()
	v, err := contract.NewValidator()
	if err != nil {
		t.Fatal(err)
	}
	return v
}

const stripeFake = `# fc/fakes/api.stripe.com.yml
- request:
    method: POST
    path: /v1/charges
    body: {amount: 2000}
  response:
    status: 200
    headers: {Content-Type: application/json}
    body: {id: ch_1, status: succeeded}
- request:
    method: GET
    path: /v1/charges/ch_1
  response:
    status: 200
    body_text: ok
`

func TestParseFakeFile(t *testing.T) {
	f, err := ParseFakeFile("fc/fakes/api.stripe.com.yml", []byte(stripeFake), validator(t))
	if err != nil {
		t.Fatalf("ParseFakeFile: %v", err)
	}
	if f.Host != "api.stripe.com" || f.Path != "fc/fakes/api.stripe.com.yml" || len(f.Pairs) != 2 {
		t.Fatalf("got host %q path %q and %d pairs", f.Host, f.Path, len(f.Pairs))
	}
	if p := f.Pairs[0]; p.Request.Method != "POST" || p.Request.Path != "/v1/charges" || p.Response.Status != 200 ||
		string(p.Response.Body) != `{"id":"ch_1","status":"succeeded"}` {
		t.Errorf("first pair = %+v, body %s", p, p.Response.Body)
	}
	if p := f.Pairs[1]; p.Response.BodyText == nil || *p.Response.BodyText != "ok" {
		t.Errorf("second pair's body_text = %v", p.Response.BodyText)
	}
}

// TestParseFakeFileRefuses names every shape of fake file the gateway will
// not load, each with an error that says what is wrong.
func TestParseFakeFileRefuses(t *testing.T) {
	cases := []struct {
		name, path, body, want string
	}{
		{"not yaml", "fc/fakes/api.x.test.yml", "- request: [", "api.x.test.yml"},
		{"no pairs", "fc/fakes/api.x.test.yml", "[]", "schema"},
		{"no response", "fc/fakes/api.x.test.yml", "- request: {method: GET, path: /}", "schema"},
		{"bad method", "fc/fakes/api.x.test.yml", "- {request: {method: FETCH, path: /}, response: {status: 200}}", "schema"},
		{"relative path", "fc/fakes/api.x.test.yml", "- {request: {method: GET, path: v1}, response: {status: 200}}", "schema"},
		{"query in path", "fc/fakes/api.x.test.yml", "- {request: {method: GET, path: '/v1?a=1'}, response: {status: 200}}", "schema"},
		{"bad status", "fc/fakes/api.x.test.yml", "- {request: {method: GET, path: /}, response: {status: 99}}", "schema"},
		{"both bodies", "fc/fakes/api.x.test.yml", "- {request: {method: GET, path: /}, response: {status: 200, body: {}, body_text: x}}", "schema"},
		{"unknown key", "fc/fakes/api.x.test.yml", "- {request: {method: GET, path: /, host: y}, response: {status: 200}}", "schema"},
		{"yaml suffix", "fc/fakes/api.x.test.yaml", "- {request: {method: GET, path: /}, response: {status: 200}}", ".yml"},
		{"not a host name", "fc/fakes/API_X.yml", "- {request: {method: GET, path: /}, response: {status: 200}}", "host name"},
		{"upper case host", "fc/fakes/Api.X.test.yml", "- {request: {method: GET, path: /}, response: {status: 200}}", "host name"},
	}
	v := validator(t)
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := ParseFakeFile(c.path, []byte(c.body), v)
			if err == nil {
				t.Fatal("ParseFakeFile accepted it")
			}
			if !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), c.path) {
				t.Errorf("error %q does not name %q and the file", err, c.want)
			}
		})
	}
}
