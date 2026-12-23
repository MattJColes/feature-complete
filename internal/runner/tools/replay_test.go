package tools_test

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/runner/capture"
	"github.com/MattJColes/feature-complete/internal/runner/tools"
)

func TestReplayKeepsBothOutcomes(t *testing.T) {
	dir := t.TempDir()
	env := newEnvIn(t, "http://app:3000", dir)
	env.Criterion.Surface = contract.SurfaceUI
	env.Page = &fakePage{url: "http://app:3000/one"}
	snap := call(t, tools.Browser{}, env, "t01-c1", `{"action":"snapshot"}`)
	for i, path := range []string{"/one", "/two"} {
		call(t, tools.Check{}, env, fmt.Sprintf("t02-c%d", i+1), fmt.Sprintf(`{"evidence_id":%q,"page_url":%q}`, snap.Items[0].ID, path))
	}
	if err := env.Evidence.WriteIndex(); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	got := replayChecks(t, root)
	if strings.Join(got, "\n") != "ev-0002\tpass\tpass\nev-0003\tfail\tfail" {
		t.Fatalf("replay = %v", got)
	}
}

// FC_SAVED_UI points at a local collection of <case>/evidence directories
// from the UI pilot at http://app:3000. Only recorded checks run. Keep
// expected.tsv alongside the case directories (no header, sorted by case
// name then in evidence index order): case, check ID, original and expected
// outcomes separated by tabs. Run with -count=1 after changing fixtures.
func TestSavedUIChecks(t *testing.T) {
	dir := os.Getenv("FC_SAVED_UI")
	if dir == "" {
		t.Skip("set FC_SAVED_UI to replay saved UI checks")
	}
	collection, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer collection.Close()
	cases, err := fs.ReadDir(collection.FS(), ".")
	if err != nil {
		t.Fatal(err)
	}
	var rows []string
	for _, entry := range cases {
		if !entry.IsDir() {
			continue
		}
		t.Run(entry.Name(), func(t *testing.T) {
			root, err := collection.OpenRoot(filepath.Join(entry.Name(), "evidence"))
			if err != nil {
				t.Fatal(err)
			}
			defer root.Close()
			for _, row := range replayChecks(t, root) {
				rows = append(rows, entry.Name()+"\t"+row)
			}
		})
	}
	if len(rows) == 0 {
		t.Fatal("no checks replayed")
	}
	// Freeze expectations independently of the version under test.
	want, err := collection.ReadFile("expected.tsv")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(string(want), "\n"), "\n")
	if len(lines) != len(rows) {
		t.Fatalf("replayed %d checks, want %d", len(rows), len(lines))
	}
	for i, row := range rows {
		if row != lines[i] {
			t.Errorf("row %d: got %q, want %q", i+1, row, lines[i])
		}
	}
	t.Logf("replayed %d checks", len(rows))
}

func replayChecks(t *testing.T, root *os.Root) []string {
	t.Helper()
	raw, err := root.ReadFile(capture.IndexFile)
	if err != nil {
		t.Fatal(err)
	}
	var idx contract.EvidenceIndex
	if err := json.Unmarshal(raw, &idx); err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	dest, err := os.OpenRoot(tmp)
	if err != nil {
		t.Fatal(err)
	}
	defer dest.Close()
	env := newEnvIn(t, "http://app:3000", tmp)
	env.Criterion.Surface = contract.SurfaceUI
	// Adopt copies so the writer checks hashes and sizes, preserves IDs and
	// writes new results outside the original evidence directory.
	var items []contract.EvidenceItem
	for i, item := range idx.Items {
		exchange := item.Kind == contract.EvidenceNetwork && item.Subkind == "exchange"
		if item.Kind != contract.EvidenceCheck && item.Kind != contract.EvidenceLog && !exchange {
			continue
		}
		if item.Redaction == contract.RedactionFailed {
			continue
		}
		b, err := root.ReadFile(item.Path)
		if err != nil {
			t.Fatal(err)
		}
		item.Path = fmt.Sprintf("saved-%d", i)
		if err := dest.WriteFile(item.Path, b, 0600); err != nil {
			t.Fatal(err)
		}
		items = append(items, item)
	}
	if err := env.Evidence.Commit(items); err != nil {
		t.Fatal(err)
	}
	var rows []string
	for i, item := range items {
		if item.Kind != contract.EvidenceCheck {
			continue
		}
		_, b, err := env.Evidence.Read(item.ID)
		if err != nil {
			t.Fatal(err)
		}
		var rec struct {
			Asserted json.RawMessage
			Outcome  string
		}
		if err := json.Unmarshal(b, &rec); err != nil {
			t.Fatal(err)
		}
		if rec.Outcome != item.Outcome || (item.Outcome != "pass" && item.Outcome != "fail") {
			t.Fatalf("%s %s: invalid recorded outcome", root.Name(), item.ID)
		}
		env.Criterion.ID, env.Attempt = item.CriterionID, item.Attempt
		got := call(t, tools.Check{}, env, fmt.Sprintf("replay-%d", i), string(rec.Asserted))
		if got.IsError || len(got.Items) != 1 {
			t.Fatalf("%s %s: check could not be replayed", root.Name(), item.ID)
		}
		rows = append(rows, item.ID+"\t"+item.Outcome+"\t"+got.Items[0].Outcome)
	}
	return rows
}
