package redact

import (
	"compress/gzip"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type fixtureFile struct {
	Source struct {
		Commit string `json:"commit"`
		SHA256 string `json:"sha256"`
	} `json:"source"`
	Cases []struct {
		Name     string `json:"name"`
		Input    string `json:"input"`
		Expected string `json:"expected"`
	} `json:"cases"`
}

// readFixtures reads the gzipped fixture file. It is gzipped because the cases
// include lgtmaybe's fake test tokens, which push protection blocks as plain
// text.
func readFixtures(t *testing.T, path string) []byte {
	t.Helper()
	file, err := os.Open(path)
	if err != nil {
		t.Fatalf("open fixtures: %v", err)
	}
	defer func() { _ = file.Close() }()
	gz, err := gzip.NewReader(file)
	if err != nil {
		t.Fatalf("decompress fixtures: %v", err)
	}
	raw, err := io.ReadAll(gz)
	if err != nil {
		t.Fatalf("read fixtures: %v", err)
	}
	return raw
}

// TestParityWithLgtmaybe runs every case generated from lgtmaybe's redact.py
// by scripts/gen_redact_fixtures.py and requires byte-identical output.
func TestParityWithLgtmaybe(t *testing.T) {
	raw := readFixtures(t, filepath.Join("..", "..", "..", "testdata", "lgtmaybe", "redact", "cases.json.gz"))
	var f fixtureFile
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatalf("parse fixtures: %v", err)
	}
	if len(f.Cases) < 1000 {
		t.Fatalf("only %d fixture cases; regenerate them", len(f.Cases))
	}
	failed := 0
	for _, c := range f.Cases {
		if got := Redact(c.Input, nil); got != c.Expected {
			failed++
			if failed <= 20 {
				t.Errorf("%s:\n input    %q\n got      %q\n expected %q", c.Name, c.Input, got, c.Expected)
			}
		}
	}
	if failed > 0 {
		t.Errorf("%d of %d cases differ from lgtmaybe %.7s", failed, len(f.Cases), f.Source.Commit)
	}
}

func TestExtraSecretsAreRedactedWhereverTheyAppear(t *testing.T) {
	cases := []struct {
		name   string
		text   string
		extra  []string
		expect string
	}{
		{
			"in prose, JSON and a URL",
			`login as alice with s3cret-pw; {"pw":"s3cret-pw"} /login?p=s3cret-pw`,
			[]string{"s3cret-pw"},
			`login as alice with [REDACTED]; {"pw":"[REDACTED]"} /login?p=[REDACTED]`,
		},
		{
			"inside a longer word",
			"xxs3cret-pwyy",
			[]string{"s3cret-pw"},
			"xx[REDACTED]yy",
		},
		{
			"the longer of two overlapping secrets wins",
			"pw is hunter2-admin",
			[]string{"hunter2", "hunter2-admin"},
			"pw is [REDACTED]",
		},
		{
			"empty secrets are ignored",
			"nothing to see",
			[]string{"", ""},
			"nothing to see",
		},
		{
			"a secret that is part of the placeholder does not mangle it",
			"token AKIAIOSFODNN7EXAMPLE and RED",
			[]string{"RED"},
			"token [REDACTED] and [REDACTED]",
		},
		{
			"a short secret is still redacted",
			"pin 1234 again 1234",
			[]string{"1234"},
			"pin [REDACTED] again [REDACTED]",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Redact(c.text, c.extra); got != c.expect {
				t.Errorf("Redact(%q, %q)\n got  %q\n want %q", c.text, c.extra, got, c.expect)
			}
		})
	}
}

// TestHostileInputStaysFast feeds the shapes that make backtracking regex
// engines slow. lgtmaybe uses atomic groups for this; the Go port must stay
// linear too.
func TestHostileInputStaysFast(t *testing.T) {
	// About 100 KB each: a linear pass takes well under a second, even under
	// the race detector, while a quadratic one takes minutes.
	inputs := map[string]string{
		"unterminated pem of signed lines": "-----BEGIN PRIVATE KEY-----\n" + strings.Repeat("+AAAA\n", 20_000),
		"unterminated pem of headers":      "-----BEGIN PRIVATE KEY-----\n" + strings.Repeat("Proc-Type: "+strings.Repeat("x", 40)+"\n", 2_000),
		"many begin markers":               strings.Repeat("-----BEGIN PRIVATE KEY----- AAAAAAAAAAAAAAAAAAAA", 2_000),
		"long base64 line":                 strings.Repeat("A", 100_000),
		"many password keys":               strings.Repeat("password=password=", 6_000),
		"long credential-free url line":    strings.Repeat("a", 100_000) + "://",
		"many jwt starts":                  strings.Repeat("eyJ", 35_000),
	}
	for name, in := range inputs {
		t.Run(name, func(t *testing.T) {
			start := time.Now()
			_ = Redact(in, nil)
			// A generous bound for a slow CI machine; a quadratic or
			// exponential path takes minutes on these inputs.
			if d := time.Since(start); d > 5*time.Second {
				t.Errorf("took %s", d)
			}
		})
	}
}
