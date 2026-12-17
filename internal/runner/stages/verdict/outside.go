package verdict

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/deps"
	rules "github.com/MattJColes/feature-complete/internal/core/verdict"
)

// present reports a file the stage measured: one that is gone, or failed
// redaction, is not read.
func present(files map[string]rules.File, p string) bool {
	_, ok := files[p]
	return ok
}

// MaxOutsideCalls is how many outside calls the result lists. The rest are
// counted, and the evidence items still hold them. The schema's cap.
const MaxOutsideCalls = 200

// maxOutsideLog is the largest gateway log the stage reads. The evidence
// writer's caps keep the files under it.
const maxOutsideLog = 64 << 20

// The schema's limits on text the app chose.
const (
	maxHost   = 253
	maxMethod = 16
	maxPath   = 2048
	maxReason = 300
)

// outsideCalls reads the gateway's network items, in index order, into the
// result's list of outside calls, and names the hosts nothing answered.
// It returns nil when the app made no outside call.
func outsideCalls(root *os.Root, items []contract.EvidenceItem, files map[string]rules.File, change contract.Change, marks *synthesisMarks) (*contract.OutsideCalls, []string, error) {
	out := &contract.OutsideCalls{Calls: []contract.OutsideCall{}}
	var refusedHosts []string
	used := map[string]bool{}
	total := 0
	for _, it := range items {
		if it.Kind != contract.EvidenceNetwork || it.Subkind != deps.EvidenceSubkind || !present(files, it.Path) {
			continue
		}
		raw, err := readCapped(root, it.Path, maxOutsideLog)
		if err != nil {
			return nil, nil, err
		}
		var log deps.Log
		if err := json.Unmarshal(raw, &log); err != nil {
			return nil, nil, fmt.Errorf("evidence %s: %w", it.Path, err)
		}
		for _, c := range log.Calls {
			total++
			if c.AnsweredBy == deps.AnsweredSynthesised {
				marks.add(it.CriterionID, c.Host)
			} else if c.AnsweredBy != "provider" && c.AnsweredBy != deps.AnsweredFake && !slices.Contains(refusedHosts, c.Host) {
				refusedHosts = append(refusedHosts, c.Host)
			}
			fake := ""
			if c.AnsweredBy == deps.AnsweredFake && fakePath(c.FakeFile) {
				fake = c.FakeFile
				used[fake] = true
			}
			if len(out.Calls) == MaxOutsideCalls {
				continue
			}
			oc := contract.OutsideCall{
				Stage: it.Stage, Host: cut(c.Host, maxHost), Method: cut(c.Method, maxMethod),
				Path: cut(c.Path, maxPath), AnsweredBy: c.AnsweredBy, FakeFile: fake,
				Reason: cut(c.Reason, maxReason), EvidenceID: it.ID,
			}
			if it.CriterionID != "" {
				oc.CriterionID, oc.Attempt = it.CriterionID, it.Attempt
			}
			if c.Status >= 100 && c.Status <= 599 {
				oc.Status = c.Status
			}
			out.Calls = append(out.Calls, oc)
		}
	}
	if total == 0 {
		return nil, nil, nil
	}
	out.Omitted = total - len(out.Calls)
	for _, p := range slices.Sorted(func(yield func(string) bool) {
		for p := range used {
			if !yield(p) {
				return
			}
		}
	}) {
		out.FakeFiles = append(out.FakeFiles, contract.FakeFileUse{Path: p, Changed: changedBy(change, p)})
	}
	return out, refusedHosts, nil
}

// fakePath reports a path the gateway could have loaded a fake file from.
func fakePath(p string) bool {
	host, err := deps.HostOf(p)
	return err == nil && p == deps.FakesDir+"/"+host+".yml"
}

// changedBy reports whether the change adds or changes the file at p, so
// it wrote the answers it is judged with.
func changedBy(change contract.Change, p string) bool {
	for _, f := range change.Files {
		if f.Path == p && f.Status != "removed" {
			return true
		}
	}
	return false
}

// cut shortens s to at most n bytes, on a rune boundary.
func cut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	s = s[:n]
	for !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return s
}

// RefusedWarning names the hosts the gateway answered with nothing: it
// refused them, or the client gave up on TLS with it. A host that is not
// a DNS name or an address is counted, not named.
func RefusedWarning(hosts []string) (contract.Warning, bool) {
	var named []string
	odd := 0
	for _, h := range hosts {
		if deps.Nameable(h) {
			named = append(named, h)
		} else {
			odd++
		}
	}
	switch odd {
	case 0:
	case 1:
		named = append(named, "a host that is not a DNS name")
	default:
		named = append(named, fmt.Sprintf("%d hosts that are not DNS names", odd))
	}
	if len(named) == 0 {
		return contract.Warning{}, false
	}
	var files []string
	for _, h := range named {
		if p := deps.FakesDir + "/" + h + ".yml"; fakePath(p) {
			files = append(files, p)
		}
	}
	msg := "No fake file answered the app's calls to " + andList(named) +
		", so the gateway refused them and the app got a 502 or a failed TLS handshake."
	if len(files) > 0 {
		msg += " Add " + strings.Join(files, ", ") + " to answer them."
	}
	return contract.Warning{Code: "dependency_refused", Message: msg}, true
}

// Collect marks before the report's display cap, so omitted calls count too.
type synthesisMarks struct {
	hosts    []string
	criteria map[string]bool
}

func (m *synthesisMarks) add(id, host string) {
	if !slices.Contains(m.hosts, host) {
		m.hosts = append(m.hosts, host)
	}
	if m.criteria == nil {
		m.criteria = map[string]bool{}
	}
	m.criteria[id] = true
}
func (m *synthesisMarks) apply(criteria []contract.CriterionResult, warnings []contract.Warning) []contract.Warning {
	if len(m.hosts) == 0 {
		return warnings
	}
	for i := range criteria {
		criteria[i].Synthesised = m.criteria[criteria[i].Criterion.ID]
	}
	slices.Sort(m.hosts)
	return append(warnings, contract.Warning{Code: "dependency_synthesised", Message: "The model drafted answers for " + andList(m.hosts) + "."})
}
