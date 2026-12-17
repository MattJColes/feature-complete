package deps

import (
	"encoding/json"
	"fmt"
	"mime"
	"net/url"
	"reflect"
	"strconv"
	"strings"
)

// The reasons a call is refused, as the gateway's X-FC-Refused header
// gives them.
const (
	// RefusedNoFake: there is no fake file for the host.
	RefusedNoFake = "no-fake"
	// RefusedNoMatch: the host's fake file has no pair for the call.
	RefusedNoMatch = "no-match"
)

// Incoming is one call as the matcher reads it.
type Incoming struct {
	Host, Method, Path string
	// Query is the raw query string, without the question mark.
	Query       string
	ContentType string
	Body        []byte
}

// Answer is the response a fake file gives one call.
type Answer struct {
	Status  int
	Headers map[string]string
	Body    []byte
	// File is the fake file's path, such as fc/fakes/api.stripe.com.yml.
	File string
}

// Book answers calls from fake files. Pairs that match the same call
// answer in order, and the last repeats; Reset starts the order again. A
// Book is not safe for concurrent use: the gateway holds a lock around it.
type Book struct {
	files map[string]FakeFile
	// served counts the answers given to each set of matching pairs.
	served map[string]int
}

// NewBook holds files, one per host.
func NewBook(files []FakeFile) (*Book, error) {
	b := &Book{files: map[string]FakeFile{}, served: map[string]int{}}
	for _, f := range files {
		if other, ok := b.files[f.Host]; ok {
			return nil, fmt.Errorf("%s and %s are both fake files for %s", other.Path, f.Path, f.Host)
		}
		b.files[f.Host] = f
	}
	return b, nil
}

// Has reports whether a fake file answers for host.
func (b *Book) Has(host string) bool {
	_, ok := b.files[host]
	return ok
}

// Reset starts the order of every set of pairs again, for a new criterion
// attempt.
func (b *Book) Reset() { b.served = map[string]int{} }

// Answer finds the response for a call, or says why it is refused.
func (b *Book) Answer(in Incoming) (Answer, string) {
	f, ok := b.files[in.Host]
	if !ok {
		return Answer{}, RefusedNoFake
	}
	body, bodyOK := parseBody(in.ContentType, in.Body)
	query, _ := url.ParseQuery(in.Query)
	var matched []int
	for i, p := range f.Pairs {
		if p.Request.Method != in.Method || p.Request.Path != in.Path {
			continue
		}
		if !queryMatches(p.Request.Query, query) {
			continue
		}
		if len(p.Request.Body) > 0 && (!bodyOK || !subset(p.Request.Body, body)) {
			continue
		}
		matched = append(matched, i)
	}
	if len(matched) == 0 {
		return Answer{}, RefusedNoMatch
	}
	key := in.Host + fmt.Sprint(matched)
	n := b.served[key]
	b.served[key] = n + 1
	p := f.Pairs[matched[min(n, len(matched)-1)]]
	return answerOf(f.Path, p.Response), ""
}

func answerOf(file string, r Response) Answer {
	a := Answer{Status: r.Status, Headers: map[string]string{}, File: file}
	for k, v := range r.Headers {
		a.Headers[k] = v
	}
	ctype := ""
	switch {
	case r.BodyBase64 != nil:
		a.Body, ctype = r.BodyBase64, "application/octet-stream"
	case r.BodyText != nil:
		a.Body, ctype = []byte(*r.BodyText), "text/plain; charset=utf-8"
	case len(r.Body) > 0:
		a.Body, ctype = r.Body, "application/json"
	}
	if ctype != "" && !hasHeader(a.Headers, "Content-Type") {
		a.Headers["Content-Type"] = ctype
	}
	return a
}

func hasHeader(h map[string]string, name string) bool {
	for k := range h {
		if strings.EqualFold(k, name) {
			return true
		}
	}
	return false
}

// parseBody reads a JSON object or a form body as fields. ok is false for
// any other body.
func parseBody(contentType string, body []byte) (map[string]any, bool) {
	mt, _, _ := mime.ParseMediaType(contentType)
	if mt == "application/x-www-form-urlencoded" {
		form, err := url.ParseQuery(string(body))
		if err != nil {
			return nil, false
		}
		out := map[string]any{}
		for k, v := range form {
			out[k] = v[0]
		}
		return out, true
	}
	var out map[string]any
	if err := json.Unmarshal(body, &out); err != nil || out == nil {
		return nil, false
	}
	return out, true
}

func queryMatches(want map[string]any, got url.Values) bool {
	for k, v := range want {
		if !got.Has(k) || got.Get(k) != scalarText(v) {
			return false
		}
	}
	return true
}

// subset reports whether every field in want is in got with a value that
// matches: objects as subsets again, anything else equal. A form body's
// fields are text, so a number or boolean matches its text.
func subset(want, got map[string]any) bool {
	for k, w := range want {
		g, ok := got[k]
		if !ok || !matches(w, g) {
			return false
		}
	}
	return true
}

func matches(want, got any) bool {
	if w, ok := want.(map[string]any); ok {
		g, ok := got.(map[string]any)
		return ok && subset(w, g)
	}
	if g, ok := got.(string); ok {
		if _, isText := want.(string); !isText {
			return scalarText(want) == g
		}
	}
	return reflect.DeepEqual(want, got)
}

// scalarText is a JSON scalar as text: 2000 for the number 2000.
func scalarText(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(x)
	default:
		return fmt.Sprint(x)
	}
}
