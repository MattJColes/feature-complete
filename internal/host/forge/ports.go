package forge

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/MattJColes/feature-complete/internal/contract"
)

// PRContext is a pull request as the forge reports it, or a local change as
// git reports it. Every text field is untrusted.
type PRContext struct {
	BaseTip string // Original base branch tip, distinct from the merge base.
	// Forge locates the pull request. It is nil for a local change.
	Forge *contract.ForgeRef
	// Base is the commit the change is measured from: the merge base with
	// the base branch, named by the branch it was resolved from.
	Base contract.Revision
	// Head is the newest commit of the change and the branch it is on.
	Head  contract.Revision
	Title string
	Body  string
	// Commits are the change's commits, oldest first.
	Commits []contract.Commit
	// Files are the files the change touches, sorted by path.
	Files []contract.ChangedFile
	// Diff is the unified diff of the whole change.
	Diff string
}

// Summary is the run's summary for one head commit.
type Summary struct {
	HeadSHA string
	Body    string
}

// Gateway is the port every forge adapter implements, ported from lgtmaybe's
// ReviewGateway. It is deliberately small: reading the change, posting the
// summary and posting a plain comment make a working adapter. Anything richer
// is one of the Supports* interfaces, which the host probes for and skips
// when absent.
type Gateway interface {
	// PRContext reads the change through the forge's API, never a checkout.
	PRContext(ctx context.Context) (*PRContext, error)
	// PostSummary posts the run's summary for its head commit, idempotently.
	PostSummary(ctx context.Context, s Summary) error
	// PostIssueComment posts a standalone comment on the pull request.
	PostIssueComment(ctx context.Context, body string) error
}

// SupportsStickyComment edits one comment per marker in place instead of
// adding a new one each run.
type SupportsStickyComment interface {
	// UpsertStickyComment creates the comment carrying marker, or edits it.
	UpsertStickyComment(ctx context.Context, marker, body string) error
}

// SupportsEvidenceUpload stores an evidence file on the forge itself, such as
// GitLab's project uploads.
type SupportsEvidenceUpload interface {
	// UploadEvidence stores data under name and returns the URL that serves it.
	UploadEvidence(ctx context.Context, name, contentType string, data []byte) (string, error)
}

// SupportsInlineFindings comments on the lines a finding is tied to.
type SupportsInlineFindings interface {
	// PostInlineFindings posts findings against headSHA, skipping any already
	// posted, keyed by their hidden IDs.
	PostInlineFindings(ctx context.Context, headSHA string, findings []contract.Finding) error
}

// CheckRun is the run's result as a check run or commit status.
type CheckRun struct {
	DetailsURL string
	HeadSHA    string
	// Conclusion is the gate's check_conclusion: success, failure, action_required or neutral.
	Conclusion string
	Title      string
	Summary    string
}

// SupportsCheckRun reports the result against the head commit, as a check
// run on GitHub and a commit status elsewhere.
type SupportsCheckRun interface {
	// SetCheckRun creates or updates the check for c.HeadSHA.
	SetCheckRun(ctx context.Context, c CheckRun) error
}

// runKeyVersion is the run key's own version, the "1" in fc/1/.
const runKeyVersion = "fc/1"

// Forge kinds a pull request run key may name, as the run request schema
// lists them.
var (
	forgeKinds = regexp.MustCompile(`^(github|gitlab|gitea|azure-devops)$`)
	hostPart   = regexp.MustCompile(`^[a-z0-9.:-]+$`)
	shaPart    = regexp.MustCompile(`^[0-9a-f]{40,64}$`)
)

// PRRunKey is the run key for a pull request:
// fc/1/<forge>/<host>/<repo>/<number>/<head sha>.
func PRRunKey(ref contract.ForgeRef, headSHA string) (string, error) {
	switch {
	case !forgeKinds.MatchString(ref.Kind):
		return "", fmt.Errorf("run key: unknown forge %q", ref.Kind)
	case !hostPart.MatchString(ref.Host):
		return "", fmt.Errorf("run key: host %q is not a lower-case host name", ref.Host)
	case ref.Repo == "" || strings.ContainsAny(ref.Repo, " \t\r\n"):
		return "", fmt.Errorf("run key: repo %q is empty or has white space", ref.Repo)
	case ref.Number < 1:
		return "", fmt.Errorf("run key: pull request number %d is not positive", ref.Number)
	case !shaPart.MatchString(headSHA):
		return "", fmt.Errorf("run key: head %q is not a full commit SHA", headSHA)
	}
	return strings.Join([]string{runKeyVersion, ref.Kind, ref.Host, ref.Repo,
		strconv.Itoa(ref.Number), headSHA}, "/"), nil
}
