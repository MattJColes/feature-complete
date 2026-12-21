package render

import (
	"cmp"
	"fmt"
	"strings"

	"github.com/MattJColes/feature-complete/internal/contract"
)

// forwardSentences says what the forward check found, a sentence each. name
// formats a test's name and reason the skipped reason, as each renderer
// escapes them. A result without a forward check says nothing.
func forwardSentences(fc *contract.ForwardCheck, name, reason func(string) string) []string {
	if fc == nil {
		return nil
	}
	if !fc.Ran {
		return []string{"The forward check did not run: " + reason(cmp.Or(fc.SkippedReason, "no reason given")) + "."}
	}
	var changed, deleted int
	if fc.ChangedTests != nil {
		changed = *fc.ChangedTests
	}
	if fc.DeletedTests != nil {
		deleted = *fc.DeletedTests
	}
	out := []string{fmt.Sprintf("Forward check: the base versions of %d edited %s and %d deleted %s ran on the change.",
		changed, plural(changed, "test", "tests"), deleted, plural(deleted, "test", "tests"))}
	list := func(ids []string) string {
		names := make([]string, len(ids))
		for i, id := range ids {
			names[i] = name(id)
		}
		return strings.Join(names, ", ")
	}
	if len(fc.EditedToPass) > 0 {
		out = append(out, "Edited to pass, with no criterion asking for the change: "+list(fc.EditedToPass)+".")
	}
	if len(fc.ChangedAsDescribed) > 0 {
		out = append(out, "Changed as the description asks: "+list(fc.ChangedAsDescribed)+".")
	}
	if len(fc.DeletedFailing) > 0 {
		out = append(out, "Deleted, and failing on the change: "+list(fc.DeletedFailing)+".")
	}
	return out
}
