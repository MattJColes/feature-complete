package artifact

import (
	"bytes"
	"encoding/json"
	"fmt"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/comment"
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

// Inline returns only the cleaned fields needed to post line comments.
func (t *Trusted) Inline() []contract.Finding {
	var lines []contract.Finding
	for _, f := range t.result.Findings {
		if f.Path == "" || f.Line < 1 || (f.Anchored != nil && !*f.Anchored) {
			continue
		}
		lines = append(lines, contract.Finding{Rule: f.Rule, Path: f.Path, Line: f.Line, Side: f.Side, Category: f.Category, Title: f.Title, Body: f.Body, Anchor: f.Anchor})
	}
	return lines
}
