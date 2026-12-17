package scaffold

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/host/config"
)

func repoPath(parts ...string) string {
	return filepath.Join(append([]string{"..", "..", ".."}, parts...)...)
}

func parse(t *testing.T, name string, data []byte) *contract.Manifest {
	t.Helper()
	m, err := config.ParseManifest(data)
	if err != nil {
		t.Fatalf("%s does not validate: %v\n%s", name, err, data)
	}
	return m
}

func draft(t *testing.T, dir string) string {
	t.Helper()
	d, err := Draft(os.DirFS(dir))
	if err != nil {
		t.Fatalf("Draft(%s): %v", dir, err)
	}
	return d
}

func draftTests(m *contract.Manifest) string {
	if m.Tests == nil {
		return ""
	}
	return m.Tests.Command
}

// TestDraftsMatchTheExamples is task 21's acceptance test: each fixture
// drafts a manifest that validates and matches its example on build, start
// and tests.
func TestDraftsMatchTheExamples(t *testing.T) {
	for _, c := range []struct{ fixture, example string }{
		{repoPath("testdata", "init", "nextjs"), repoPath("examples", "manifests", "nextjs-postgres.feature-complete.yml")},
		{repoPath("testdata", "init", "fastapi"), repoPath("examples", "manifests", "fastapi-postgres-redis.feature-complete.yml")},
		{repoPath("testdata", "init", "rails"), repoPath("examples", "manifests", "rails.feature-complete.yml")},
		{repoPath("testdata", "apps", "invoices"), repoPath("testdata", "apps", "invoices", ".feature-complete.yml")},
	} {
		t.Run(filepath.Base(c.fixture), func(t *testing.T) {
			got := parse(t, "the draft", []byte(draft(t, c.fixture)))
			raw, err := os.ReadFile(c.example)
			if err != nil {
				t.Fatal(err)
			}
			want := parse(t, c.example, raw)
			for _, f := range []struct{ name, got, want string }{
				{"app.build", got.App.Build, want.App.Build},
				{"app.start", got.App.Start, want.App.Start},
				{"tests.command", draftTests(got), draftTests(want)},
			} {
				if f.got != f.want {
					t.Errorf("%s = %q, want %q", f.name, f.got, f.want)
				}
			}
		})
	}
}

func TestDraftMarksEveryGuessWithTODO(t *testing.T) {
	d := draft(t, repoPath("testdata", "init", "fastapi"))
	for _, want := range []string{
		"health: http://api:8000/health # TODO",
		"base_url: http://api:8000 # TODO",
		"# TODO: add the test users",
		"docker compose -f compose.fc.yml exec -T api alembic upgrade head # TODO",
		"pypi.org",
	} {
		if !strings.Contains(d, want) {
			t.Errorf("the draft has no %q\n%s", want, d)
		}
	}
	if !strings.HasPrefix(d, "# Drafted by fcx init.") {
		t.Errorf("the draft does not say it is a draft:\n%s", d)
	}
}

func TestDraftGuessesHealthPerFramework(t *testing.T) {
	for fixture, want := range map[string]string{
		"nextjs":  "http://app:3000/api/health",
		"rails":   "http://web:3000/up",
		"fastapi": "http://api:8000/health",
	} {
		m := parse(t, fixture, []byte(draft(t, repoPath("testdata", "init", fixture))))
		if m.App.Health != want {
			t.Errorf("%s: health %q, want %q", fixture, m.App.Health, want)
		}
	}
}

func write(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// TestNextJSWithComposeYml is the spec scenario: compose.yml and
// package.json give docker compose build and start, and npm test -- run in
// the main service.
func TestNextJSWithComposeYml(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"compose.yml":  "services:\n  web:\n    build: .\n    ports:\n      - target: 4000\n        published: 4000\n",
		"package.json": `{"scripts": {"test": "jest"}, "dependencies": {"next": "15"}}`,
	})
	m := parse(t, "the draft", []byte(draft(t, dir)))
	if m.App.Build != "docker compose -f compose.yml build" || m.App.Start != "docker compose -f compose.yml up -d" {
		t.Errorf("build %q, start %q", m.App.Build, m.App.Start)
	}
	// fc-runner runs only docker compose commands, so npm test runs in the
	// main service.
	if draftTests(m) != "docker compose -f compose.yml exec -T web npm test --" {
		t.Errorf("tests %q", draftTests(m))
	}
	if d := draft(t, dir); strings.Contains(d, "needs to become") {
		t.Errorf("the draft still asks to wrap the test command:\n%s", d)
	}
	if m.App.BaseURL != "http://web:4000" {
		t.Errorf("base_url %q, want the long-syntax target port", m.App.BaseURL)
	}
}

func TestComposeFilePreference(t *testing.T) {
	dir := t.TempDir()
	svc := "services:\n  app:\n    build: .\n    expose: [\"9000\"]\n"
	write(t, dir, map[string]string{"docker-compose.yml": svc, "compose.fc.yaml": svc, "go.mod": "module x\n"})
	m := parse(t, "the draft", []byte(draft(t, dir)))
	if m.App.Build != "docker compose -f compose.fc.yaml build" {
		t.Errorf("build %q, want the fcx compose file first", m.App.Build)
	}
	if m.App.BaseURL != "http://app:9000" {
		t.Errorf("base_url %q, want the exposed port", m.App.BaseURL)
	}
	if draftTests(m) != "docker compose -f compose.fc.yaml exec -T app go test -json ./..." {
		t.Errorf("tests %q", draftTests(m))
	}
}

func TestMainServiceIsTheFirstBuiltServiceWithAPort(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"compose.yml": "services:\n  cache:\n    image: valkey/valkey:8\n    ports: [\"6379:6379\"]\n" +
			"  worker:\n    build: .\n  site:\n    build: .\n    ports: [\"127.0.0.1:8081:80/tcp\"]\n",
	})
	m := parse(t, "the draft", []byte(draft(t, dir)))
	if m.App.BaseURL != "http://site:80" {
		t.Errorf("base_url %q, want the built service with a port", m.App.BaseURL)
	}
}

func TestDockerfileOnlyDraftsAComposeFileToAdd(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"Dockerfile": "FROM scratch\nEXPOSE 9090\n", "go.mod": "module x\n"})
	d := draft(t, dir)
	m := parse(t, "the draft", []byte(d))
	if m.App.Build != "docker compose -f compose.fc.yml build" || m.App.Start != "docker compose -f compose.fc.yml up -d app" {
		t.Errorf("build %q, start %q", m.App.Build, m.App.Start)
	}
	if m.App.BaseURL != "http://app:9090" {
		t.Errorf("base_url %q, want the Dockerfile's EXPOSE", m.App.BaseURL)
	}
	for _, want := range []string{"# TODO: there is no compose file.", "#   services:", "#     app:", "#       build: ."} {
		if !strings.Contains(d, want) {
			t.Errorf("the draft has no %q\n%s", want, d)
		}
	}
}

func TestPackageScriptsOnly(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"Gemfile": "gem 'rails'\n"})
	m := parse(t, "the draft", []byte(draft(t, dir)))
	if draftTests(m) != "docker compose -f compose.fc.yml exec -T app bin/rails test" {
		t.Errorf("tests %q", draftTests(m))
	}
	if m.App.Health != "http://app:3000/up" {
		t.Errorf("health %q", m.App.Health)
	}
}

func TestNothingToDetect(t *testing.T) {
	_, err := Draft(os.DirFS(t.TempDir()))
	if !errors.Is(err, ErrNothingDetected) {
		t.Fatalf("err = %v, want ErrNothingDetected", err)
	}
}

func TestAComposeFileThatDoesNotParseIsAnError(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"compose.yml": "services: [\n"})
	if _, err := Draft(os.DirFS(dir)); err == nil || !strings.Contains(err.Error(), "compose.yml") {
		t.Fatalf("err = %v, want one naming compose.yml", err)
	}
}

func TestWriteRefusesToOverwriteWithoutForce(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"go.mod": "module x\n", "Dockerfile": "FROM scratch\n"})
	path, err := Write(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	if path != filepath.Join(dir, ".feature-complete.yml") {
		t.Errorf("wrote %s", path)
	}
	if err := os.WriteFile(path, []byte("mine\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Write(dir, false); !errors.Is(err, ErrManifestExists) {
		t.Fatalf("err = %v, want ErrManifestExists", err)
	}
	if got, _ := os.ReadFile(path); string(got) != "mine\n" {
		t.Fatalf("the manifest was overwritten: %q", got)
	}
	if _, err := Write(dir, true); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); !strings.HasPrefix(string(got), "# Drafted by fcx init.") {
		t.Fatalf("--force did not overwrite: %q", got)
	}
}

func TestADataStoreIsNeverTheMainService(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"compose.yml": "services:\n  db:\n    image: docker.io/library/postgres:16@sha256:abc\n    ports: [\"5432:5432\"]\n" +
			"  web:\n    image: nginx:1.27\n    ports: [\"8080:80\"]\n",
	})
	m := parse(t, "the draft", []byte(draft(t, dir)))
	if m.App.BaseURL != "http://web:80" {
		t.Errorf("base_url %q, want the web server, not the database", m.App.BaseURL)
	}
}

func TestNpmsPlaceholderTestScriptIsNotATestCommand(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"compose.yml":  "services:\n  app:\n    build: .\n",
		"package.json": `{"scripts": {"test": "echo \"Error: no test specified\" && exit 1"}}`,
	})
	d := draft(t, dir)
	if m := parse(t, "the draft", []byte(d)); m.Tests != nil {
		t.Errorf("tests %q from npm's placeholder", m.Tests.Command)
	}
	if !strings.Contains(d, "# TODO: no test command found.") {
		t.Errorf("the draft does not say it found no tests:\n%s", d)
	}
}

// A compose file for local development often runs only the data stores,
// with the app on the host. icarus-ai's runs pgvector and an S3 stand-in.
func TestAComposeFileWithOnlyDataStoresDraftsAnAppServiceToAdd(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"compose.yaml": "services:\n  postgres:\n    image: pgvector/pgvector:pg17\n    ports: [\"127.0.0.1:5433:5432\"]\n" +
			"  files:\n    image: adobe/s3mock:5.2.0\n    ports: [\"127.0.0.1:9090:9090\"]\n",
	})
	d := draft(t, dir)
	m := parse(t, "the draft", []byte(d))
	if m.App.BaseURL != "http://app:8080" {
		t.Errorf("base_url %q, want the app service the draft asks for, not a data store", m.App.BaseURL)
	}
	dc := "docker compose -f compose.yaml -f compose.fc.yml"
	if m.App.Build != dc+" build" || m.App.Start != dc+" up -d" {
		t.Errorf("build %q, start %q, want both files", m.App.Build, m.App.Start)
	}
	for _, want := range []string{
		"# TODO: compose.yaml has no service for the app, only data stores (postgres, files).",
		"# so add compose.fc.yml next to it, for example:",
		"#     app:",
		"#       build: .",
	} {
		if !strings.Contains(d, want) {
			t.Errorf("the draft has no %q\n%s", want, d)
		}
	}
}

func TestAServiceNamedForADataStoreIsNeverTheMainService(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"compose.yml": "services:\n  postgres:\n    image: ghcr.io/acme/pg-custom:17\n    ports: [\"5432:5432\"]\n" +
			"  web:\n    image: nginx:1.27\n    ports: [\"8080:80\"]\n",
	})
	m := parse(t, "the draft", []byte(draft(t, dir)))
	if m.App.BaseURL != "http://web:80" {
		t.Errorf("base_url %q, want the web server, not the database", m.App.BaseURL)
	}
}
