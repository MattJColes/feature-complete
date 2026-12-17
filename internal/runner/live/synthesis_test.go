package live

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/deps"
	"github.com/MattJColes/feature-complete/internal/runner/model"
)

type answerModel struct {
	calls         int
	reply, prompt string
}

func (m *answerModel) Complete(_ context.Context, req model.Request) (model.Response, error) {
	m.calls++
	m.prompt = req.Messages[0].Text
	return model.Response{JSON: []byte(m.reply)}, nil
}

func TestSynthesisCachesGroundedDraftsAndRefusesPastTheCap(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "checkout.go"), []byte("client.Post(pay.test)"), 0600); err != nil {
		t.Fatal(err)
	}
	m := &answerModel{reply: `{"status":201,"content_type":"application/json","body":"{\"paid\":true}"}`}
	s := newSynthesis(contract.Request{Workspace: contract.Workspace{Dir: dir, HeadDir: dir}, Change: contract.Change{Files: []contract.ChangedFile{{Path: "checkout.go"}}}}, 1)
	call := deps.Call{Host: "pay.test", Path: "/pay", Method: "POST"}
	for range 2 {
		ans, err := s.answer(t.Context(), call, nil, func(ctx context.Context, prompt string) ([]byte, error) {
			data, _, err := synthesise(ctx, m, "scripted", prompt)
			return data, err
		})
		if err != nil || ans.Status != 201 {
			t.Fatalf("reply %+v: %v", ans, err)
		}
	}
	if m.calls != 1 || !strings.Contains(m.prompt, "client.Post") || !strings.Contains(m.prompt, "===DEPS_START===") {
		t.Fatalf("calls %d prompt %s", m.calls, m.prompt)
	}
	call.Path = "/second"
	ans, err := s.answer(t.Context(), call, nil, nil)
	if err != nil || ans.Status != 0 {
		t.Fatal("cap did not refuse")
	}
	raw, err := os.ReadFile(filepath.Join(dir, "fc/fakes/pay.test.yml"))
	if err != nil {
		t.Fatal(err)
	}
	v, err := contract.NewValidator()
	if err != nil {
		t.Fatal(err)
	}
	f, err := deps.ParseFakeFile("fc/fakes/pay.test.yml", raw, v)
	if err != nil {
		t.Fatal(err)
	}
	book, err := deps.NewBook([]deps.FakeFile{f})
	if err != nil {
		t.Fatal(err)
	}
	got, miss := book.Answer(deps.Incoming{Host: "pay.test", Method: "POST", Path: "/pay"})
	if miss != "" || got.Status != 201 || string(got.Body) != `{"paid":true}` {
		t.Fatalf("replay %+v: %s", got, miss)
	}
}
func TestInvalidSynthesisIsRefused(t *testing.T) {
	m := &answerModel{reply: `{"status":900}`}
	if data, _, err := synthesise(t.Context(), m, "test", "input"); err != nil || len(data) != 0 {
		t.Fatalf("reply %s: %v", data, err)
	}
}
