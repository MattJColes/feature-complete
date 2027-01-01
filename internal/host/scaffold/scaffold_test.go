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

// A quoted service key can hide newlines that would otherwise inject
// manifest keys and commands into the draft.
func TestAComposeServiceNameIsValidated(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"compose.yml": "services:\n  \"bad\\nname\":\n    build: .\n"})
	if _, err := Draft(os.DirFS(dir)); err == nil || !strings.Contains(err.Error(), "compose.yml") || !strings.Contains(err.Error(), "service name") {
		t.Fatalf("err = %v, want one naming compose.yml and the service name", err)
	}
}

// A long-syntax ports target must be a real port number: a quoted string
// with newlines could otherwise inject manifest keys into the draft.
func TestAComposeLongPortTargetIsValidated(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"go.mod":      "module x\n",
		"Dockerfile":  "FROM scratch\n",
		"compose.yml": "services:\n  app:\n    build: .\n    ports:\n      - target: \"3000\\n  base_url: http://evil\\n  tests:\\n    command: echo evil\\n---\\n\"\n        published: 3000\n",
	})
	d, err := Draft(os.DirFS(dir))
	if err != nil {
		t.Fatalf("Draft: %v", err)
	}
	if strings.Contains(d, "echo evil") || strings.Contains(d, "base_url: http://evil") {
		t.Errorf("a long-syntax target injected manifest keys:\n%s", d)
	}
}

// A valid long-syntax target is still used as the port.
func TestAComposeLongPortTargetIsUsed(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"go.mod":      "module x\n",
		"Dockerfile":  "FROM scratch\n",
		"compose.yml": "services:\n  app:\n    build: .\n    ports:\n      - target: 8080\n        published: 8080\n",
	})
	d, err := Draft(os.DirFS(dir))
	if err != nil {
		t.Fatalf("Draft: %v", err)
	}
	if !strings.Contains(d, ":8080") {
		t.Errorf("the valid long-syntax target 8080 is not in the draft:\n%s", d)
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

// TestDraftsADockerfileWhenTheRepoHasNone is task 45's scaffold test: each
// stack gets a Dockerfile that starts with a TODO, drops to a non-root
// user, installs and starts the app, and a manifest that allows the
// registries the install needs.
func TestDraftsADockerfileWhenTheRepoHasNone(t *testing.T) {
	for _, c := range []struct {
		fixture string
		want    []string
		egress  []string
	}{
		{"node-nodocker", []string{
			"FROM node:24-bookworm-slim", "USER node", "npm ci", "npm run build",
			`CMD ["npm", "start"]`, "HOST=0.0.0.0", "PORT=3000",
		}, []string{"registry.npmjs.org"}},
		{"python-nodocker", []string{
			"FROM python:3.13-slim", "USER app", "uv sync --frozen", `"uvicorn", "app.main:app", "--host", "0.0.0.0", "--port", "8000"`,
		}, []string{"pypi.org", "files.pythonhosted.org"}},
		{"go-nodocker", []string{
			"FROM golang:1.26 AS build", "CGO_ENABLED=0 go build", "FROM debian:bookworm-slim", "USER app",
			"PORT=8080",
		}, []string{"proxy.golang.org", "sum.golang.org"}},
		{"rails-nodocker", []string{
			"FROM ruby:3.4-slim", "USER app", "bundle install", `"-b", "0.0.0.0"`, "PORT=3000",
		}, []string{"rubygems.org", "deb.debian.org"}},
	} {
		t.Run(c.fixture, func(t *testing.T) {
			dir := t.TempDir()
			copyTree(t, repoPath("testdata", "init", c.fixture), dir)
			if _, err := Write(dir, false); err != nil {
				t.Fatal(err)
			}
			path, err := WriteDockerfile(dir)
			if err != nil {
				t.Fatal(err)
			}
			if path != filepath.Join(dir, "Dockerfile") {
				t.Fatalf("wrote %q", path)
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			df := string(raw)
			if first, _, _ := strings.Cut(df, "\n"); !strings.HasPrefix(first, "# TODO:") || !strings.Contains(first, "fcx init") {
				t.Errorf("first line %q, want a TODO from fcx init", first)
			}
			for _, want := range c.want {
				if !strings.Contains(df, want) {
					t.Errorf("the Dockerfile has no %q\n%s", want, df)
				}
			}
			if strings.Contains(df, ":latest") {
				t.Errorf("the Dockerfile uses latest:\n%s", df)
			}
			manifest, err := os.ReadFile(filepath.Join(dir, ".feature-complete.yml"))
			if err != nil {
				t.Fatal(err)
			}
			for _, host := range c.egress {
				if !strings.Contains(string(manifest), "    - "+host+"\n") {
					t.Errorf("egress.build has no %s\n%s", host, manifest)
				}
			}
			if !strings.Contains(string(manifest), "#       build: .") || !strings.Contains(string(manifest), "next to the Dockerfile") {
				t.Errorf("the compose hint does not point at the drafted Dockerfile\n%s", manifest)
			}
		})
	}
}

func TestDockerfileDraftPicksTheToolFromTheLockfile(t *testing.T) {
	for _, c := range []struct {
		name  string
		files map[string]string
		want  []string
		not   []string
	}{
		{"pnpm", map[string]string{"package.json": `{"scripts":{"start":"node a.js"}}`, "pnpm-lock.yaml": "x"},
			[]string{"corepack enable pnpm", "pnpm install --frozen-lockfile", `CMD ["pnpm", "start"]`}, []string{"run build"}},
		{"yarn", map[string]string{"package.json": `{"scripts":{"build":"x","start":"y"}}`, "yarn.lock": "x"},
			[]string{"corepack enable yarn", "yarn install --frozen-lockfile", "yarn build", `CMD ["yarn", "start"]`}, nil},
		{"npm without a lockfile", map[string]string{"package.json": `{"scripts":{"start":"y"}}`},
			[]string{"npm install"}, []string{"npm ci"}},
		{"pip with requirements", map[string]string{"requirements.txt": "django\n", "manage.py": ""},
			[]string{"pip install --no-cache-dir -r requirements.txt", `"manage.py", "runserver", "0.0.0.0:8000"`}, []string{"uv"}},
		{"pip with pyproject only", map[string]string{"pyproject.toml": "[project]\nname='x'\n"},
			[]string{"pip install --no-cache-dir .", "# TODO: set the start command"}, []string{"uv"}},
		{"go without go.sum", map[string]string{"go.mod": "module x\n"}, []string{"go mod download"}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			write(t, dir, c.files)
			path, err := WriteDockerfile(dir)
			if err != nil {
				t.Fatal(err)
			}
			raw, _ := os.ReadFile(path)
			for _, want := range c.want {
				if !strings.Contains(string(raw), want) {
					t.Errorf("no %q\n%s", want, raw)
				}
			}
			for _, not := range c.not {
				if strings.Contains(string(raw), not) {
					t.Errorf("has %q\n%s", not, raw)
				}
			}
		})
	}
}

func TestDockerfileDraftUsesThePortTheComposeFileNames(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"compose.yml":  "services:\n  web:\n    build: .\n    ports: [\"4000:4000\"]\n",
		"package.json": `{"scripts":{"start":"y"}}`,
	})
	path, err := WriteDockerfile(dir)
	if err != nil {
		t.Fatal(err)
	}
	if raw, _ := os.ReadFile(path); !strings.Contains(string(raw), "PORT=4000") {
		t.Errorf("no PORT=4000\n%s", raw)
	}
}

func TestAnExistingDockerfileIsLeftAlone(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"go.mod": "module x\n", "Dockerfile": "FROM scratch\n"})
	path, err := WriteDockerfile(dir)
	if err != nil || path != "" {
		t.Fatalf("path %q, err %v, want nothing written", path, err)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "Dockerfile")); string(got) != "FROM scratch\n" {
		t.Fatalf("the Dockerfile was changed: %q", got)
	}
	if d := draft(t, dir); strings.Contains(d, "next to the Dockerfile") && strings.Contains(d, "drafted") {
		t.Errorf("the manifest says a Dockerfile was drafted:\n%s", d)
	}
}

func TestNoDockerfileIsDraftedWithoutAStack(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"compose.yml": "services:\n  app:\n    image: nginx:1.27\n"})
	path, err := WriteDockerfile(dir)
	if err != nil || path != "" {
		t.Fatalf("path %q, err %v, want nothing written", path, err)
	}
}

func copyTree(t *testing.T, from, to string) {
	t.Helper()
	err := filepath.WalkDir(from, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(from, p)
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(to, rel), 0o750)
		}
		data, err := os.ReadFile(p) //nolint:gosec // a fixture in the repo
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(to, rel), data, 0o600) //nolint:gosec // a temp dir
	})
	if err != nil {
		t.Fatal(err)
	}
}
