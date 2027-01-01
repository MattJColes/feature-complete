package cli

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/host/forge"
)

// fakePoster records comment bodies and refuses what GitHub would: a
// comment over 65,536 bytes fails to post.
type fakePoster struct {
	bodies []string
}

func (f *fakePoster) PRContext(context.Context) (*forge.PRContext, error) { return nil, nil }

func (f *fakePoster) PostSummary(context.Context, forge.Summary) error { return nil }

func (f *fakePoster) PostIssueComment(context.Context, string) error { return nil }

func (f *fakePoster) SetCheckRun(context.Context, forge.CheckRun) error { return nil }

func (f *fakePoster) UpsertStickyComment(_ context.Context, _, body string) error {
	if len(body) > 65536 {
		return fmt.Errorf("comment too long: %d bytes", len(body))
	}
	f.bodies = append(f.bodies, body)
	return nil
}

// A criteria table longer than the comment limit must still post, cut with a
// note pointing at the report, so the verdict summary and check follow.
func TestALongCriteriaTableIsCappedSoThePostHappens(t *testing.T) {
	cell := strings.Repeat("invoice ", 60)
	var criteria []contract.Criterion
	for i := range 300 {
		criteria = append(criteria, contract.Criterion{
			ID: fmt.Sprintf("ac-%d", i+1), Number: i + 1,
			Given: cell, When: cell, Then: cell,
			Surface: "ui", Risk: "low", Source: "stated",
		})
	}
	f := &fakePoster{}
	r := &run{poster: f}
	if err := r.postCriteria(t.Context(), criteria); err != nil {
		t.Fatalf("postCriteria: %v", err)
	}
	if len(f.bodies) != 1 {
		t.Fatalf("posted %d comments, want 1", len(f.bodies))
	}
	body := f.bodies[0]
	if len(body) > 65536 {
		t.Errorf("posted body is %d bytes, over GitHub's limit", len(body))
	}
	if !strings.Contains(body, "the run report holds them all") {
		t.Error("the capped body does not point at the report")
	}
	if !strings.HasPrefix(body, "| # | Given |") {
		t.Error("the capped body lost the criteria table")
	}
}

func TestCutForComment(t *testing.T) {
	cases := []struct {
		name, in string
		n        int
		want     string
	}{
		{"under the limit", "short\n", 20, "short\n"},
		{"at a line break", "one\ntwo\nthree\n", 9, "one\ntwo\n"},
		{"no break splits a rune", "ééé", 3, "é"},
		{"no break keeps bytes", "abcdef", 4, "abcd"},
	}
	for _, tc := range cases {
		if got := cutForComment(tc.in, tc.n); got != tc.want {
			t.Errorf("%s: cutForComment(%q, %d) = %q, want %q", tc.name, tc.in, tc.n, got, tc.want)
		}
	}
}

// A criteria table under the limit is posted whole, without the cut note.
func TestAShortCriteriaTableHasNoNote(t *testing.T) {
	f := &fakePoster{}
	r := &run{poster: f}
	c := contract.Criterion{ID: "ac-1", Number: 1, Given: "a member", When: "they open Invoices", Then: "the list shows", Surface: "ui", Risk: "low", Source: "stated"}
	if err := r.postCriteria(t.Context(), []contract.Criterion{c}); err != nil {
		t.Fatal(err)
	}
	if len(f.bodies) != 1 || strings.Contains(f.bodies[0], "cut to fit") {
		t.Errorf("a short table was cut or noted: %q", f.bodies)
	}
}

// Redaction happens before the cap: a table that only grows past the limit
// when secrets are redacted is still cut, and the posted body fits.
func TestCriteriaAreRedactedBeforeTheCap(t *testing.T) {
	cell := strings.Repeat("password: abcd ", 27)
	raw := "| # | Given | When | Then | Surface | Risk | Source | Expected check |\n|---|---|---|---|---|---|---|---|\n| 1 | " + cell + " | " + cell + " | " + cell + " | ui | low | stated | |\n"
	if strings.Contains(raw, "[REDACTED]") || !strings.Contains(raw, "password: abcd") {
		t.Fatal("the fixture must hold secrets that only redaction turns into [REDACTED]")
	}
	var criteria []contract.Criterion
	for i := range 50 {
		criteria = append(criteria, contract.Criterion{
			ID: fmt.Sprintf("ac-%d", i+1), Number: i + 1,
			Given: cell, When: cell, Then: cell,
			Surface: "ui", Risk: "low", Source: "stated",
		})
	}
	f := &fakePoster{}
	r := &run{poster: f}
	if err := r.postCriteria(t.Context(), criteria); err != nil {
		t.Fatalf("postCriteria: %v", err)
	}
	if len(f.bodies) != 1 || len(f.bodies[0]) > maxCommentBytes {
		t.Fatalf("posted %d bodies, sizes %v; want one within %d bytes", len(f.bodies), sizes(f.bodies), maxCommentBytes)
	}
	if !strings.Contains(f.bodies[0], "[REDACTED]") {
		t.Error("the redacted secrets are missing from the posted body")
	}
	if !strings.Contains(f.bodies[0], "the run report holds them all") {
		t.Error("the redacted-over-limit table was not cut with the note")
	}
}

func sizes(b []string) []int {
	out := make([]int, len(b))
	for i, s := range b {
		out[i] = len(s)
	}
	return out
}
