package intent

import (
	"strings"
	"testing"
)

func TestTruncateCutsAtALineEndAndSaysHowMuch(t *testing.T) {
	text := "one\ntwo\nthree\n"
	if got := truncate(text, len(text)); got != text {
		t.Errorf("text within the cap changed: %q", got)
	}
	if got, want := truncate(text, 9), "one\ntwo\n[6 bytes left out]\n"; got != want {
		t.Errorf("truncate = %q, want %q", got, want)
	}
	if got, want := truncate("abcdef", 3), "[6 bytes left out]\n"; got != want {
		t.Errorf("a cap inside the first line = %q, want %q", got, want)
	}
}

func TestWithoutFilesDropsWholeSections(t *testing.T) {
	diff := "diff --git a/src/a.ts b/src/a.ts\n+keep a\n" +
		"diff --git a/infra/s.ts b/infra/s.ts\n+drop s\n" +
		"diff --git a/infra/old.ts b/src/moved.ts\n+drop moved\n" +
		"diff --git a/src/b.ts b/src/b.ts\n+keep b\n"
	got := withoutFiles(diff, []string{"infra/s.ts", "infra/old.ts"})
	want := "diff --git a/src/a.ts b/src/a.ts\n+keep a\n" +
		"diff --git a/src/b.ts b/src/b.ts\n+keep b\n"
	if got != want {
		t.Errorf("withoutFiles =\n%s\nwant\n%s", got, want)
	}
	if got := withoutFiles(diff, []string{"src/moved.ts"}); strings.Contains(got, "drop moved") {
		t.Error("a section is dropped by its new path too")
	}
	if got := withoutFiles(diff, nil); got != diff {
		t.Error("no paths, no change")
	}
	if got := withoutFiles(diff, []string{"src/a"}); !strings.Contains(got, "keep a") {
		t.Error("a path prefix is not the same file")
	}
}

func TestQuotedIgnoresCaseAndSpacing(t *testing.T) {
	text := "Title: Add export\n\nDescription:\nMembers can now\n  click Export CSV."
	for quote, want := range map[string]bool{
		"members can now click export csv": true,
		"Members can now click":            true,
		"":                                 false,
		"   ":                              false,
		"Admins can now":                   false,
	} {
		if got := quoted(text, quote); got != want {
			t.Errorf("quoted(%q) = %v, want %v", quote, got, want)
		}
	}
}
