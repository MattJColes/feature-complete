package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/core/render"
)

// sampleNotice is the banner the sample report's golden carries.
const sampleNotice = "Sample report. The data and evidence are fake, recorded from a stand-in app to show the report format."

// examples is the repo's examples folder, found before any Chdir.
func examples(t *testing.T) string {
	t.Helper()
	dir, err := filepath.Abs(filepath.Join("..", "..", "..", "examples"))
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// copyTreeTo copies the files under from into to.
func copyTreeTo(t *testing.T, from, to string) {
	t.Helper()
	err := filepath.WalkDir(from, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(from, p)
		if err != nil {
			return err
		}
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(to, rel), 0o750)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(to, rel), b, 0o600)
	})
	if err != nil {
		t.Fatal(err)
	}
}

// sampleRun lays the sample report out as fc verify leaves a run folder:
// .fc/runs/sample holds the request, the result and the evidence. It
// changes to the folder above .fc and returns the run folder.
func sampleRun(t *testing.T) string {
	t.Helper()
	ex := examples(t)
	root := t.TempDir()
	dir := filepath.Join(root, ".fc", "runs", "sample")
	copyTreeTo(t, filepath.Join(ex, "report", "evidence"), filepath.Join(dir, "evidence"))
	for from, to := range map[string]string{
		filepath.Join(ex, "report", "report.json"):        "run-result.json",
		filepath.Join(ex, "contract", "run-request.json"): "run-request.json",
	} {
		b, err := os.ReadFile(from)
		if err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(dir, to), string(b))
	}
	t.Chdir(root)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	return dir
}


// TestReportReproducesTheSampleGoldens is task 23's acceptance test for fc
// report: re-rendering the sample run gives every golden file byte for byte.
func TestReportReproducesTheSampleGoldens(t *testing.T) {
	ex := examples(t)
	golden := func(name string) string {
		b, err := os.ReadFile(filepath.Join(ex, "report", name))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	dir := sampleRun(t)
	sarif := filepath.Join(t.TempDir(), "out.sarif")
	human := fc(t, "report", filepath.Join(".fc", "runs", "sample"), "--notice", sampleNotice, "--sarif", sarif)
	// The sample's verdict is failed, so fc report ends with the gate's 1.
	if human.code != 1 {
		t.Fatalf("exit %d, want 1\nstdout:\n%s\nstderr:\n%s", human.code, human.stdout, human.stderr)
	}
	if want := golden("report.human.txt"); human.stdout != want {
		t.Errorf("human output differs from report.human.txt:\n%s\nwant:\n%s", human.stdout, want)
	}
	for name, path := range map[string]string{
		"report.md":    filepath.Join(dir, "report.md"),
		"report.html":  filepath.Join(dir, "report.html"),
		"report.sarif": sarif,
	} {
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if want := golden(name); string(got) != want {
			t.Errorf("%s differs from the golden", name)
		}
	}
	agent := fc(t, "report", dir, "--notice", sampleNotice, "--format", "agent")
	if want := golden("report.agent.txt"); agent.code != 1 || agent.stdout != want {
		t.Errorf("--format agent: exit %d, stdout differs from report.agent.txt:\n%s", agent.code, agent.stdout)
	}
	md := fc(t, "report", dir, "--format", "markdown")
	if want := golden("report.md"); md.stdout != want {
		t.Errorf("--format markdown is not report.md:\n%s", md.stdout)
	}
	js := fc(t, "report", dir, "--format", "json")
	want, err := render.JSON(readResult(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	if js.stdout != string(want) {
		t.Errorf("--format json is not the result:\n%s", js.stdout)
	}
}

func TestReportWithoutTheRequestRendersALocalReport(t *testing.T) {
	dir := sampleRun(t)
	if err := os.Remove(filepath.Join(dir, "run-request.json")); err != nil {
		t.Fatal(err)
	}
	out := fc(t, "report", dir)
	if out.code != 1 {
		t.Fatalf("exit %d\nstderr:\n%s", out.code, out.stderr)
	}
	html, err := os.ReadFile(filepath.Join(dir, "report.html"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(html), "acme/ledgerly #482") || strings.Contains(string(html), sampleNotice) {
		t.Error("report.html names a pull request or a notice it was not given")
	}
}

func TestReportRefusesWhatItCannotTrust(t *testing.T) {
	for name, c := range map[string]struct {
		edit func(t *testing.T, dir string)
		args []string
		want string
	}{
		"no folder": {
			args: []string{"report", "nowhere"}, want: "run-result.json",
		},
		"an invalid result": {
			edit: func(t *testing.T, dir string) {
				writeFile(t, filepath.Join(dir, "run-result.json"), `{"verdict": "great"}`)
			},
			want: "run-result.json is invalid",
		},
		"an index from another run": {
			edit: func(t *testing.T, dir string) {
				replaceIn(t, filepath.Join(dir, "evidence", "evidence.json"), "/482/", "/483/")
			},
			want: "evidence/evidence.json is for run key",
		},
		"a request from another run": {
			edit: func(t *testing.T, dir string) {
				replaceIn(t, filepath.Join(dir, "run-request.json"), "/482/", "/483/")
			},
			want: "run-request.json is for run key",
		},
		"an invalid request": {
			edit: func(t *testing.T, dir string) {
				writeFile(t, filepath.Join(dir, "run-request.json"), `{"run_key": 1}`)
			},
			want: "run-request.json is invalid",
		},
		"an unknown format": {
			args: []string{"report", filepath.Join(".fc", "runs", "sample"), "--format", "yaml"},
			want: "human, json, markdown, agent",
		},
		"no folder named": {
			args: []string{"report"}, want: "accepts 1 arg",
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir := sampleRun(t)
			if c.edit != nil {
				c.edit(t, dir)
			}
			args := c.args
			if args == nil {
				args = []string{"report", dir}
			}
			out := fc(t, args...)
			if out.code != exitToolFailure || !strings.Contains(out.stderr, c.want) {
				t.Errorf("exit %d, stderr %q, want 3 naming %q", out.code, out.stderr, c.want)
			}
			if _, err := os.Stat(filepath.Join(dir, "report.html")); err == nil {
				t.Error("report.html was written from input fc refused")
			}
		})
	}
}

func replaceIn(t *testing.T, path, old, repl string) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), old) {
		t.Fatalf("%s has no %q", path, old)
	}
	writeFile(t, path, strings.ReplaceAll(string(b), old, repl))
}
