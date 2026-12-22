package redact

import (
	"compress/gzip"
	"encoding/json"
	"fmt"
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

// hostile are the input shapes that make backtracking regex engines slow,
// each built at a size: the number of times its unit repeats. lgtmaybe uses
// atomic groups for these; the Go port must stay linear too.
func hostile() map[string]func(n int) string {
	return map[string]func(n int) string{
		"unterminated pem of signed lines": func(n int) string { return "-----BEGIN PRIVATE KEY-----\n" + strings.Repeat("+AAAA\n", n) },
		"unterminated pem of headers": func(n int) string {
			return "-----BEGIN PRIVATE KEY-----\n" + strings.Repeat("Proc-Type: "+strings.Repeat("x", 40)+"\n", n/10)
		},
		"many begin markers":            func(n int) string { return strings.Repeat("-----BEGIN PRIVATE KEY----- AAAAAAAAAAAAAAAAAAAA", n/10) },
		"long base64 line":              func(n int) string { return strings.Repeat("A", 5*n) },
		"many password keys":            func(n int) string { return strings.Repeat("password=password=", 3*n/10) },
		"rejected password run":         func(n int) string { return strings.Repeat("pwd=", n) + ")" },
		"long credential-free url line": func(n int) string { return strings.Repeat("a", 5*n) + "://" },
		"many jwt starts":               func(n int) string { return strings.Repeat("eyJ", 7*n/4) },
	}
}

// growth times work on an input of size n and of 4n, best of three each,
// and returns both times. Taking the best keeps out time lost to other test
// packages running on the same machine.
func growth(n int, work func(n int)) (small, large time.Duration) {
	best := func(n int) time.Duration {
		d := time.Duration(1<<63 - 1)
		for range 3 {
			start := time.Now()
			work(n)
			d = min(d, time.Since(start))
		}
		return d
	}
	return best(n), best(4 * n)
}

// linear reports why work that took small at n and large at 4n is not
// linear, or "" when it is. Linear work grows about 4 times and quadratic
// work 16 times, so the bound sits between them. A ratio says nothing about
// work too quick to time, and an absolute cap still catches a blow-up.
func linear(small, large time.Duration) string {
	switch {
	case large > time.Minute:
		return fmt.Sprintf("took %s", large)
	case large < 50*time.Millisecond:
		return ""
	case large > 10*small:
		return fmt.Sprintf("grew %.1f times for 4 times the input (%s to %s)", float64(large)/float64(small), small, large)
	}
	return ""
}

// TestHostileInputStaysLinear checks that redaction time grows in step
// with the input on each hostile shape. A fixed time limit failed on slow
// CI machines under the race detector while the work stayed linear.
func TestHostileInputStaysLinear(t *testing.T) {
	for name, shape := range hostile() {
		t.Run(name, func(t *testing.T) {
			// At 4n the inputs are about 100 KB.
			small, large := growth(5_000, func(n int) { _ = Redact(shape(n), nil) })
			if why := linear(small, large); why != "" {
				t.Error(why)
			}
		})
	}
}

// TestTheLinearCheckCatchesQuadraticWork checks the bound with fixed
// times. Timing a real quadratic loop here failed on a busy macOS runner:
// the small run lost time to other packages and the ratio came out 8.5.
func TestTheLinearCheckCatchesQuadraticWork(t *testing.T) {
	cases := []struct {
		small, large time.Duration
		fails        bool
	}{
		{100 * time.Millisecond, 1600 * time.Millisecond, true},  // quadratic: 16 times
		{200 * time.Millisecond, 2100 * time.Millisecond, true},  // just over the bound
		{100 * time.Millisecond, 450 * time.Millisecond, false},  // linear: about 4 times
		{200 * time.Millisecond, 1700 * time.Millisecond, false}, // 8.5 times: under the bound
		{time.Millisecond, 40 * time.Millisecond, false},         // too quick to time
		{0, 2 * time.Minute, true},                               // over a minute, however it grew
	}
	for _, tc := range cases {
		if got := linear(tc.small, tc.large) != ""; got != tc.fails {
			t.Errorf("linear(%s, %s) fails = %v, want %v", tc.small, tc.large, got, tc.fails)
		}
	}
}
