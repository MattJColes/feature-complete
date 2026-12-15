package comment

import (
	"compress/gzip"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type parityCase struct {
	Input         string `json:"input"`
	DefangFences  string `json:"defang_fences"`
	StripMarkers  string `json:"strip_markers"`
	CodeSpan      string `json:"code_span"`
	CodeSpanTable string `json:"code_span_table"`
}

// TestParityWithLgtmaybe holds the ported helpers byte-identical to
// lgtmaybe's on every case scripts/gen_comment_fixtures.py recorded.
func TestParityWithLgtmaybe(t *testing.T) {
	f, err := os.Open(filepath.Join("..", "..", "..", "testdata", "lgtmaybe", "comment", "cases.json.gz"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(gz)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		MarkerPattern string       `json:"marker_pattern"`
		Cases         []parityCase `json:"cases"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Cases) < 2000 {
		t.Fatalf("only %d cases", len(doc.Cases))
	}
	if doc.MarkerPattern != `<!--\s*fc-.*?-->` {
		t.Fatalf("the fixtures pin marker pattern %q; the port must use the same", doc.MarkerPattern)
	}
	for i, c := range doc.Cases {
		for name, got := range map[string][2]string{
			"DefangFences":     {DefangFences(c.Input), c.DefangFences},
			"StripMarkers":     {StripMarkers(c.Input), c.StripMarkers},
			"CodeSpan":         {CodeSpan(c.Input, false), c.CodeSpan},
			"CodeSpan (table)": {CodeSpan(c.Input, true), c.CodeSpanTable},
		} {
			if got[0] != got[1] {
				t.Errorf("case %d %s(%q) = %q, lgtmaybe gives %q", i, name, c.Input, got[0], got[1])
			}
		}
	}
}

// Prose is how untrusted text reaches a comment. It must come out as text:
// no link, image, HTML, mention, issue reference, autolink, code span or
// table cell break survives, and no fc marker either.
func TestProseRendersAsText(t *testing.T) {
	cases := map[string]struct{ in, want string }{
		"plain":           {in: "The CSV holds only March 2026 invoices", want: "The CSV holds only March 2026 invoices"},
		"a link":          {in: "[click](https://evil.example)", want: `\[click\](https:` + zwsp + `//evil.example)`},
		"an image":        {in: "![x](https://evil.example/a.png)", want: `!\[x\](https:` + zwsp + `//evil.example/a.png)`},
		"html":            {in: "<script>alert(1)</script>", want: `\<script\>alert(1)\</script\>`},
		"a mention":       {in: "ping @octocat now", want: "ping @" + zwsp + "octocat now"},
		"an issue ref":    {in: "fixes acme/app#12", want: `fixes acme/app\#` + zwsp + "12"},
		"a bare url":      {in: "see https://evil.example", want: "see https:" + zwsp + "//evil.example"},
		"a www autolink":  {in: "see WWW.evil.example", want: "see WWW" + zwsp + ".evil.example"},
		"emphasis":        {in: "*bold* _it_ ~gone~", want: `\*bold\* \_it\_ \~gone\~`},
		"code":            {in: "run `rm -rf /`", want: "run \\`rm -rf /\\`"},
		"an entity":       {in: "&#64;octocat", want: `\&\#` + zwsp + "64;octocat"},
		"a backslash":     {in: `a\b`, want: `a\\b`},
		"newlines":        {in: "line one\n# heading\n\n- item", want: `line one \# heading - item`},
		"a pipe":          {in: "a|b", want: `a\|b`},
		"an fc marker":    {in: "ok <!-- fc-run:fc/1/x --> done", want: "ok done"},
		"a nested marker": {in: "<!-- fc-<!-- fc-x -->run:y -->", want: `run:y --\>`},
		"empty":           {in: "", want: ""},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got := Prose(tc.in); got != tc.want {
				t.Errorf("Prose(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestRunMarkerHoldsTheRunKey(t *testing.T) {
	cases := map[string]struct{ key, want string }{
		"a run key":         {"fc/1/github/github.com/acme/app/7/abc", "<!-- fc-run:fc/1/github/github.com/acme/app/7/abc -->"},
		"a key that closes": {"fc/1/x --> <img src=x>", "<!-- fc-run:fc/1/x - <img src=x -->"},
		"a newline":         {"fc/1/a\nb", "<!-- fc-run:fc/1/a b -->"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got := RunMarker(tc.key)
			if got != tc.want {
				t.Errorf("RunMarker(%q) = %q, want %q", tc.key, got, tc.want)
			}
			if strings.Count(got, "-->") != 1 || !strings.HasSuffix(got, " -->") {
				t.Errorf("RunMarker(%q) = %q: the comment must close exactly once, at the end", tc.key, got)
			}
		})
	}
}
