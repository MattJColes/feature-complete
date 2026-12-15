package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/runner/live"
)

func runDoctor(t *testing.T, deps doctorDeps, args ...string) (int, string) {
	t.Helper()
	var out, errb bytes.Buffer
	root := newRoot(&out, &errb)
	for _, c := range root.Commands() {
		if c.Name() == "doctor" {
			root.RemoveCommand(c)
		}
	}
	root.AddCommand(doctorCommand(&errb, deps))
	root.SetArgs(args)
	if err := root.ExecuteContext(t.Context()); err != nil {
		return exitToolFailure, errb.String() + err.Error()
	}
	return 0, errb.String()
}

func TestDoctorWritesTheReport(t *testing.T) {
	path, dir := request(t, nil)
	out := filepath.Join(dir, "doctor")
	var got live.Options
	var gotOut string
	deps := doctorDeps{
		getenv: func(k string) string { return map[string]string{envRegistryMirrors: "mirror.example"}[k] },
		doctor: func(_ context.Context, o live.Options, out string) (contract.DoctorReport, error) {
			got, gotOut = o, out
			return contract.DoctorReport{SchemaVersion: contract.DoctorSchemaVersion, Checks: []contract.DoctorCheck{
				{Name: "health", Status: contract.DoctorFail, Detail: "exit code 7", Fix: "check app.health"},
			}, Photos: []string{}}, nil
		},
	}
	if code, stderr := runDoctor(t, deps, "doctor", "--request", path, "--output", out); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	raw, err := os.ReadFile(filepath.Join(out, contract.DoctorFile))
	if err != nil {
		t.Fatal(err)
	}
	var rep contract.DoctorReport
	if err := json.Unmarshal(raw, &rep); err != nil {
		t.Fatal(err)
	}
	if len(rep.Checks) != 1 || rep.Checks[0].Name != "health" || rep.Checks[0].Status != contract.DoctorFail {
		t.Errorf("report %+v", rep)
	}
	if gotOut != out || got.Request.RunKey == "" || len(got.RegistryMirrors) != 1 || got.Model != nil {
		t.Errorf("doctor ran with out %q and options %+v", gotOut, got)
	}
}

func TestDoctorRefusesAnInvalidReport(t *testing.T) {
	path, dir := request(t, nil)
	out := filepath.Join(dir, "doctor")
	deps := doctorDeps{doctor: func(context.Context, live.Options, string) (contract.DoctorReport, error) {
		return contract.DoctorReport{SchemaVersion: contract.DoctorSchemaVersion, Photos: []string{"../escape.png"}}, nil
	}}
	code, stderr := runDoctor(t, deps, "doctor", "--request", path, "--output", out)
	if code == 0 || !strings.Contains(stderr, "invalid report") {
		t.Errorf("exit %d: %s", code, stderr)
	}
	if _, err := os.Stat(filepath.Join(out, contract.DoctorFile)); !os.IsNotExist(err) {
		t.Errorf("an invalid report was written: %v", err)
	}
}

func TestDoctorFailsWhenItCannotRun(t *testing.T) {
	path, dir := request(t, nil)
	deps := doctorDeps{doctor: func(context.Context, live.Options, string) (contract.DoctorReport, error) {
		return contract.DoctorReport{}, errors.New("disk full")
	}}
	if code, stderr := runDoctor(t, deps, "doctor", "--request", path, "--output", filepath.Join(dir, "d")); code == 0 || !strings.Contains(stderr, "disk full") {
		t.Errorf("exit %d: %s", code, stderr)
	}
	if code, stderr := runDoctor(t, deps, "doctor", "--output", filepath.Join(dir, "d")); code == 0 || !strings.Contains(stderr, "request") {
		t.Errorf("no --request: exit %d: %s", code, stderr)
	}
}
