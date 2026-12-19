package artifact

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/comment"
	"github.com/MattJColes/feature-complete/internal/core/unified"
)

// Snapshot the checked documents so later changes to the caller's slices
// cannot change the published report. Clean values before the Markdown
// renderer applies Prose or CodeSpan and the HTML template escapes them.
func trustedCopy(r contract.Result, idx contract.EvidenceIndex) (*Trusted, error) {
	type documents struct {
		Result contract.Result
		Index  contract.EvidenceIndex
	}
	raw, err := json.Marshal(documents{r, idx})
	if err != nil {
		return nil, fmt.Errorf("copy report: %w", err)
	}
	var tree any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&tree); err != nil {
		return nil, fmt.Errorf("read report fields: %w", err)
	}
	clean(tree)
	raw, err = json.Marshal(tree)
	if err != nil {
		return nil, fmt.Errorf("copy cleaned report: %w", err)
	}
	var checked documents
	if err := json.Unmarshal(raw, &checked); err != nil {
		return nil, fmt.Errorf("read cleaned report: %w", err)
	}
	return &Trusted{result: checked.Result, index: checked.Index}, nil
}

func clean(value any) any {
	switch v := value.(type) {
	case string:
		return comment.DefangFences(comment.StripMarkers(v))
	case []any:
		for i, x := range v {
			v[i] = clean(x)
		}
	case map[string]any:
		for k, x := range v {
			v[k] = clean(x)
		}
	}
	return value
}

// Inline keeps findings outside the pull request diff in the report only.
// GitHub rejects line comments there, even on a valid line of a changed file.
func (t *Trusted) Inline(diff string) []contract.Finding {
	type location struct {
		path string
		line int
		left bool
	}
	targets := map[location]bool{}
	for _, f := range t.result.Findings {
		if f.Path != "" && f.Line > 0 && (f.Anchored == nil || *f.Anchored) {
			targets[location{f.Path, f.Line, strings.EqualFold(f.Side, "LEFT")}] = false
		}
	}
	if len(targets) == 0 {
		return nil
	}
	for line := range unified.Lines(diff) {
		key := location{line.Path, line.Number, line.Deleted}
		if _, wanted := targets[key]; wanted {
			targets[key] = true
		}
	}
	var lines []contract.Finding
	for _, f := range t.result.Findings {
		if (f.Anchored != nil && !*f.Anchored) || !targets[location{f.Path, f.Line, strings.EqualFold(f.Side, "LEFT")}] {
			continue
		}
		lines = append(lines, contract.Finding{Rule: f.Rule, Path: f.Path, Line: f.Line, Side: f.Side, Category: f.Category, Title: f.Title, Body: f.Body, Anchor: f.Anchor})
	}
	return lines
}
