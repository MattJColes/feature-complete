package tests

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/deps"
)

const (
	paymentHost = "api.payments.test"
	paymentFile = "fc/fakes/" + paymentHost + ".yml"
	paymentFake = `- request:
    method: POST
    path: /v1/charges
    body: {amount: 500}
  response:
    status: 201
    body: {receipt: paid-500}
`
)

func TestNotesPaymentGateway(t *testing.T) {
	t.Run("committed fake", func(t *testing.T) {
		run := verifyPayment(t, map[string]string{paymentFile: paymentFake}, 0)
		result := run.result(t)
		call := paymentEvidence(t, run.dir, result)
		if call.AnsweredBy != deps.AnsweredFake || call.Status != 201 || call.FakeFile != paymentFile ||
			!strings.Contains(call.Response.Body, "paid-500") {
			t.Errorf("want a receipt from the fake, got %+v", call)
		}
		if !slices.Contains(result.OutsideCalls.FakeFiles, contract.FakeFileUse{Path: paymentFile, Changed: true}) {
			t.Errorf("the change added the fake, got %+v", result.OutsideCalls.FakeFiles)
		}
		for _, w := range result.Warnings {
			if w.Code == "dependency_refused" {
				t.Errorf("unexpected refusal: %s", w.Message)
			}
		}
	})
	t.Run("no fake", func(t *testing.T) {
		run := verifyPayment(t, nil, 1)
		result := run.result(t)
		call := paymentEvidence(t, run.dir, result)
		if call.AnsweredBy != deps.AnsweredRefused || call.Status != 502 || call.Reason != deps.RefusedNoFake {
			t.Errorf("want a missing fake refusal, got %+v", call)
		}
		if !slices.ContainsFunc(result.Warnings, func(w contract.Warning) bool {
			return w.Code == "dependency_refused" && strings.Contains(w.Message, paymentHost)
		}) {
			t.Errorf("no refusal warning naming %s: %+v", paymentHost, result.Warnings)
		}
	})
}

func verifyPayment(t *testing.T, extra map[string]string, exit int) *exportRun {
	t.Helper()
	options := exportOptions{extra: extra, disableSynthesis: exit == 1}
	return verifyFixture(t, options, fixtureChange{
		app: "notes", change: "payment", message: "Upgrades return a payment receipt", exit: exit,
		model: &exportModel{t: t, criteria: `{"criteria": [
			{"given": "a notes account", "when": "a client calls POST /api/upgrade",
			 "expected": {"kind":"exchange","method":"POST","path":"/api/upgrade","contains":"paid-500"},
			 "then": "the reply contains a payment receipt", "surface": "api", "risk": "medium",
			 "source": "stated", "quote": "Upgrades return a payment receipt", "route": "/api/upgrade"}]}`,
			turns: []loopTurn{
				{"http", `{"method":"POST","url":"/api/upgrade"}`},
				{"check", `{"evidence_id":"{{ev}}","status":200}`},
				{"check", `{"evidence_id":"{{ev}}","contains":"paid-500"}`},
				{"propose", `{"status":"verified","evidence_ids":{{all}},"reasoning":"Check the receipt."}`},
			}},
	})
}

func paymentEvidence(t *testing.T, dir string, result contract.Result) deps.Call {
	t.Helper()
	if result.OutsideCalls == nil {
		t.Fatalf("no outside calls: %+v", result)
	}
	var index contract.EvidenceIndex
	readJSON(t, filepath.Join(dir, "evidence", "evidence.json"), &index)
	for _, c := range result.OutsideCalls.Calls {
		if c.CriterionID != "ac-1" || c.Host != paymentHost || c.Path != "/v1/charges" || c.Method != "POST" {
			continue
		}
		for _, item := range index.Items {
			if item.ID != c.EvidenceID || item.Kind != contract.EvidenceNetwork || item.Subkind != deps.EvidenceSubkind {
				continue
			}
			var log deps.Log
			readJSON(t, filepath.Join(dir, "evidence", item.Path), &log)
			for _, call := range log.Calls {
				if call.Scheme == "https" && call.Host == c.Host && call.Path == c.Path &&
					call.Status == c.Status && call.AnsweredBy == c.AnsweredBy {
					return call
				}
			}
		}
	}
	t.Fatalf("no payment call linked to gateway evidence: %+v", result.OutsideCalls)
	return deps.Call{}
}

func TestNotesDraftBecomesAPaymentFake(t *testing.T) {
	first := verifyPayment(t, nil, 0)
	result := first.result(t)
	if c := paymentEvidence(t, first.dir, result); c.AnsweredBy != deps.AnsweredSynthesised || !result.Criteria[0].Synthesised {
		t.Fatalf("want a synthesised payment: %+v", c)
	}
	draft, err := os.ReadFile(filepath.Join(first.dir, paymentFile))
	if err != nil {
		t.Fatal(err)
	}
	next := verifyPayment(t, map[string]string{paymentFile: string(draft)}, 0)
	replay := next.result(t)
	if c := paymentEvidence(t, next.dir, replay); c.AnsweredBy != deps.AnsweredFake || replay.Criteria[0].Synthesised {
		t.Fatalf("want a committed response: %+v", c)
	}
}
