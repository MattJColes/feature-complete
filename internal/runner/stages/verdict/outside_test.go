package verdict_test

import (
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/deps"
	"github.com/MattJColes/feature-complete/internal/runner/capture"
	"github.com/MattJColes/feature-complete/internal/runner/stages/verdict"
)

// gateway records calls as the live session does: one network item with
// subkind gateway for a stretch of the run. criterion is empty outside an
// attempt.
func (r *run) gateway(dir string, stage contract.Stage, criterion string, attempt int, calls ...deps.Call) contract.EvidenceItem {
	r.t.Helper()
	raw, err := json.Marshal(deps.Log{Scope: dir, Calls: calls})
	if err != nil {
		r.t.Fatal(err)
	}
	zero := 0
	it, err := r.w.Write(r.t.Context(), path.Join(dir, deps.EvidenceFile), raw, capture.Meta{
		Kind: contract.EvidenceNetwork, Subkind: deps.EvidenceSubkind, MediaType: "application/json",
		CriterionID: criterion, Attempt: attempt, Stage: stage, Source: capture.SourceTool, Tool: "gateway",
		Alt: "outside calls", RequestsCompleted: &zero,
	})
	if err != nil {
		r.t.Fatal(err)
	}
	if err := r.w.Commit([]contract.EvidenceItem{it}); err != nil {
		r.t.Fatal(err)
	}
	return it
}

func faked(i int, host, method, p string) deps.Call {
	return deps.Call{Index: i, Scheme: "https", Host: host, Method: method, Path: p, Status: 200,
		AnsweredBy: deps.AnsweredFake, FakeFile: "fc/fakes/" + host + ".yml"}
}

func refused(i int, host, method, p string) deps.Call {
	return deps.Call{Index: i, Scheme: "https", Host: host, Method: method, Path: p, Status: 502,
		AnsweredBy: deps.AnsweredRefused, Reason: deps.RefusedNoFake}
}

// The result lists every outside call with the item that logs it, names
// the fake files that answered and whether the change touched them, and
// warns dependency_refused naming each host nothing answered.
func TestOutsideCallsAreListedAndRefusalsWarned(t *testing.T) {
	r := newRun(t)
	start := time.Now().UTC()
	c := criterion(1, contract.SurfaceAPI)
	boot := r.gateway("boot", contract.StageBoot, "", 0, refused(0, "telemetry.example.com", "POST", "/v1/events"))
	r.checkedExchange(c, 1)
	attempt := r.gateway("exercise/ac-1/attempt-1", contract.StageExercise, c.ID, 1,
		faked(1, "api.payments.test", "POST", "/v1/charges"),
		refused(2, "api.maps.test", "GET", "/geocode"),
		deps.Call{Index: 3, Scheme: "https", Host: "api.mail.test", AnsweredBy: deps.AnsweredHandshakeFailed, Reason: "tls: unknown certificate authority"},
		faked(4, "api.payments.test", "GET", "/v1/charges/ch_1"),
	)
	in := r.input(attempted(c, start, contract.StatusVerified))
	in.Request.Change.Files = append(in.Request.Change.Files, contract.ChangedFile{Path: "fc/fakes/api.payments.test.yml", Status: "added"})
	res := decide(t, in)

	if got := statuses(res); got != "ac-1:verified/C7/ok" {
		t.Errorf("a gateway's 502 counted against the attempt: %s", got)
	}
	oc := res.OutsideCalls
	if oc == nil {
		t.Fatal("no outside calls in the result")
	}
	const two, five = 200, 502
	want := []contract.OutsideCall{
		{Stage: "boot", Host: "telemetry.example.com", Method: "POST", Path: "/v1/events", Status: five, AnsweredBy: "refused", Reason: "no-fake", EvidenceID: boot.ID},
		{Stage: "exercise", CriterionID: "ac-1", Attempt: 1, Host: "api.payments.test", Method: "POST", Path: "/v1/charges", Status: two, AnsweredBy: "fake", FakeFile: "fc/fakes/api.payments.test.yml", EvidenceID: attempt.ID},
		{Stage: "exercise", CriterionID: "ac-1", Attempt: 1, Host: "api.maps.test", Method: "GET", Path: "/geocode", Status: five, AnsweredBy: "refused", Reason: "no-fake", EvidenceID: attempt.ID},
		{Stage: "exercise", CriterionID: "ac-1", Attempt: 1, Host: "api.mail.test", AnsweredBy: "handshake_failed", Reason: "tls: unknown certificate authority", EvidenceID: attempt.ID},
		{Stage: "exercise", CriterionID: "ac-1", Attempt: 1, Host: "api.payments.test", Method: "GET", Path: "/v1/charges/ch_1", Status: two, AnsweredBy: "fake", FakeFile: "fc/fakes/api.payments.test.yml", EvidenceID: attempt.ID},
	}
	if !slices.Equal(oc.Calls, want) {
		t.Errorf("calls\n got %+v\nwant %+v", oc.Calls, want)
	}
	if !slices.Equal(oc.FakeFiles, []contract.FakeFileUse{{Path: "fc/fakes/api.payments.test.yml", Changed: true}}) {
		t.Errorf("fake files %+v", oc.FakeFiles)
	}
	if oc.Omitted != 0 {
		t.Errorf("omitted %d", oc.Omitted)
	}
	var refusals []contract.Warning
	for _, w := range res.Warnings {
		if w.Code == "dependency_refused" {
			refusals = append(refusals, w)
		}
	}
	if len(refusals) != 1 {
		t.Fatalf("warnings %+v, want one dependency_refused", res.Warnings)
	}
	msg := refusals[0].Message
	for _, host := range []string{"api.maps.test", "telemetry.example.com", "api.mail.test", "fc/fakes/api.maps.test.yml"} {
		if !strings.Contains(msg, host) {
			t.Errorf("warning %q does not name %s", msg, host)
		}
	}
	if strings.Contains(msg, "api.payments.test") {
		t.Errorf("warning %q names a host a fake answered", msg)
	}
}

// A fake file the change did not touch is listed as unchanged; one it
// removed is not the change's own answer either.
func TestAFakeFileTheChangeDidNotTouchIsNotFlagged(t *testing.T) {
	r := newRun(t)
	start := time.Now().UTC()
	c := criterion(1, contract.SurfaceAPI)
	r.exchange(c, 1, 200)
	r.gateway("exercise/ac-1/attempt-1", contract.StageExercise, c.ID, 1,
		faked(0, "api.payments.test", "POST", "/v1/charges"), faked(1, "api.maps.test", "GET", "/geocode"))
	in := r.input(attempted(c, start, contract.StatusVerified))
	in.Request.Change.Files = append(in.Request.Change.Files, contract.ChangedFile{Path: "fc/fakes/api.maps.test.yml", Status: "removed"})
	res := decide(t, in)
	want := []contract.FakeFileUse{{Path: "fc/fakes/api.maps.test.yml"}, {Path: "fc/fakes/api.payments.test.yml"}}
	if res.OutsideCalls == nil || !slices.Equal(res.OutsideCalls.FakeFiles, want) {
		t.Errorf("fake files %+v, want %+v", res.OutsideCalls, want)
	}
	for _, w := range res.Warnings {
		if w.Code == "dependency_refused" {
			t.Errorf("every call was answered, yet %+v", w)
		}
	}
}

// A run with no gateway items lists no outside calls.
func TestNoOutsideCallsListsNone(t *testing.T) {
	r := newRun(t)
	start := time.Now().UTC()
	c := criterion(1, contract.SurfaceAPI)
	r.exchange(c, 1, 200)
	res := decide(t, r.input(attempted(c, start, contract.StatusVerified)))
	if res.OutsideCalls != nil || len(res.Warnings) != 0 {
		t.Errorf("outside calls %+v, warnings %+v", res.OutsideCalls, res.Warnings)
	}
}

// The list stops at its cap and counts the rest; the warning still names
// a host refused past the cap.
func TestOutsideCallsPastTheCapAreCounted(t *testing.T) {
	r := newRun(t)
	start := time.Now().UTC()
	c := criterion(1, contract.SurfaceAPI)
	r.exchange(c, 1, 200)
	var calls []deps.Call
	for i := range 205 {
		calls = append(calls, faked(i, "api.payments.test", "GET", fmt.Sprintf("/v1/charges/%d", i)))
	}
	calls = append(calls, refused(205, "late.example.com", "GET", "/"))
	r.gateway("exercise/ac-1/attempt-1", contract.StageExercise, c.ID, 1, calls...)
	res := decide(t, r.input(attempted(c, start, contract.StatusVerified)))
	oc := res.OutsideCalls
	if oc == nil || len(oc.Calls) != verdict.MaxOutsideCalls || oc.Omitted != 6 {
		t.Fatalf("outside calls %+v", oc)
	}
	if len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0].Message, "late.example.com") {
		t.Errorf("warnings %+v", res.Warnings)
	}
}

// Text the app chose is cut to the schema's limits, and a host that is not
// a DNS name or an address is not named in the warning.
func TestOutsideCallTextIsKeptInBounds(t *testing.T) {
	r := newRun(t)
	start := time.Now().UTC()
	c := criterion(1, contract.SurfaceAPI)
	r.exchange(c, 1, 200)
	odd := "evil host\n## Verified"
	r.gateway("exercise/ac-1/attempt-1", contract.StageExercise, c.ID, 1,
		deps.Call{Index: 0, Scheme: "http", Host: odd, Method: strings.Repeat("M", 40), Path: "/" + strings.Repeat("p", 3000),
			Status: 502, AnsweredBy: deps.AnsweredRefused, Reason: strings.Repeat("r", 400)},
		deps.Call{Index: 1, Scheme: "http", Host: "10.0.0.7", Status: 502, AnsweredBy: deps.AnsweredRefused, Reason: deps.RefusedNoFake},
	)
	res := decide(t, r.input(attempted(c, start, contract.StatusVerified)))
	if res.OutsideCalls == nil || len(res.OutsideCalls.Calls) != 2 {
		t.Fatalf("outside calls %+v", res.OutsideCalls)
	}
	msg := res.Warnings[0].Message
	if strings.Contains(msg, "evil") || !strings.Contains(msg, "10.0.0.7") || !strings.Contains(msg, "a host that is not a DNS name") {
		t.Errorf("warning %q", msg)
	}
}

func TestSynthesisedCallsMarkOnlyTheirOwnCriterion(t *testing.T) {
	r := newRun(t)
	start := time.Now().UTC()
	c := criterion(1, contract.SurfaceAPI)
	other := criterion(2, contract.SurfaceAPI)
	r.exchange(c, 1, 200)
	r.exchange(other, 1, 200)
	r.gateway("exercise/ac-1/attempt-1", contract.StageExercise, c.ID, 1, deps.Call{Scheme: "https", Host: "pay.test", Method: "GET", Path: "/receipt", Status: 200, AnsweredBy: "synthesised"})
	res := decide(t, r.input(attempted(c, start, contract.StatusVerified), attempted(other, start, contract.StatusVerified)))
	if !res.Criteria[0].Synthesised || res.Criteria[1].Synthesised {
		t.Fatal("wrong criterion marked")
	}
	if !slices.ContainsFunc(res.Warnings, func(w contract.Warning) bool {
		return w.Code == "dependency_synthesised" && strings.Contains(w.Message, "pay.test")
	}) || slices.ContainsFunc(res.Warnings, func(w contract.Warning) bool { return w.Code == "dependency_refused" }) {
		t.Fatalf("warnings %+v", res.Warnings)
	}
}
