package scaffold

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/MattJColes/feature-complete/internal/host/config"
)

// ErrNothingDetected means the repo has no compose file, Dockerfile or
// package manifest to draft from.
var ErrNothingDetected = errors.New("found no compose file, Dockerfile or package manifest")

// ErrManifestExists means a manifest is already there and --force was not
// given.
var ErrManifestExists = errors.New("a manifest already exists; pass --force to replace it")

// composeFiles are the compose file names looked for, in order. A file made
// for feature-complete wins over the repo's everyday one.
func composeFiles() []string {
	return []string{
		"compose.fc.yml", "compose.fc.yaml",
		"compose.yml", "compose.yaml", "docker-compose.yml", "docker-compose.yaml",
	}
}

// oneOffNames are services that run a task and exit rather than serve.
func oneOffNames() []string {
	return []string{"tests", "test", "migrate", "migration", "migrations", "seed", "setup"}
}

// dataStores are images, and service names, that hold data or stand in for
// a cloud service rather than serve the app.
func dataStores() []string {
	return []string{
		"postgres", "pgvector", "postgis", "timescaledb", "mysql", "mariadb", "redis", "valkey",
		"mongo", "memcached", "rabbitmq", "kafka", "nats", "elasticsearch", "opensearch",
		"minio", "s3mock", "localstack", "azurite", "dynamodb-local", "mailpit", "mailhog",
	}
}

// service is one compose service, as much of it as the draft needs.
type service struct {
	name    string
	build   bool
	image   string
	port    string
	profile bool
}

func (s service) oneOff() bool { return s.profile || slices.Contains(oneOffNames(), s.name) }

func (s service) dataStore() bool {
	if slices.Contains(dataStores(), s.name) {
		return true
	}
	if s.image == "" {
		return false
	}
	name := s.image
	if i := strings.LastIndex(name, "/"); i >= 0 {
		name = name[i+1:]
	}
	name, _, _ = strings.Cut(name, ":")
	name, _, _ = strings.Cut(name, "@")
	return slices.Contains(dataStores(), name)
}

// project is what detection found in the repo.
type project struct {
	compose    string
	services   []service
	dockerfile bool
	exposed    string

	node, nodeTest, next, prisma bool
	python, fastapi, django      bool
	alembic, manage              bool
	rails, goMod                 bool

	// What the Dockerfile draft needs. See dockerfile.go.
	nodeLock             string
	nodeBuild, nodeStart bool
	uvLock, requirements bool
	goSum                bool
	fastapiModule        string
	draftDockerfile      bool
}

func (p project) detected() bool {
	return p.compose != "" || p.dockerfile || p.node || p.python || p.rails || p.goMod
}

// Draft returns a draft manifest for the repo in fsys. Lines it guessed end
// with a TODO comment. It reads files only.
func Draft(fsys fs.FS) (string, error) {
	p, err := detect(fsys)
	if err != nil {
		return "", err
	}
	if !p.detected() {
		return "", ErrNothingDetected
	}
	return render(p), nil
}

// Write drafts the manifest for the repo at dir and writes it to
// dir/.feature-complete.yml. An existing manifest is kept unless force is
// set. The draft is checked against the schema before it is written.
func Write(dir string, force bool) (string, error) {
	path := filepath.Join(dir, config.ManifestFile)
	if _, err := os.Lstat(path); err == nil && !force {
		return "", fmt.Errorf("%s: %w", path, ErrManifestExists)
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("check %s: %w", path, err)
	}
	draft, err := Draft(os.DirFS(dir))
	if err != nil {
		return "", err
	}
	if _, err := config.ParseManifest([]byte(draft)); err != nil {
		return "", fmt.Errorf("the draft manifest does not validate, which is a bug in fcx init: %w", err)
	}
	// A manifest is committed and read by everyone, so it is not private.
	if err := os.WriteFile(path, []byte(draft), 0o644); err != nil { //nolint:gosec // a committed, world-readable config file
		return "", fmt.Errorf("write %s: %w", path, err)
	}
	return path, nil
}

func detect(fsys fs.FS) (project, error) {
	var p project
	for _, name := range composeFiles() {
		data, err := fs.ReadFile(fsys, name)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return p, fmt.Errorf("read %s: %w", name, err)
		}
		services, err := parseCompose(data)
		if err != nil {
			return p, fmt.Errorf("read %s: %w", name, err)
		}
		p.compose, p.services = name, services
		break
	}
	if data, err := fs.ReadFile(fsys, "Dockerfile"); err == nil {
		p.dockerfile = true
		p.exposed = exposedPort(string(data))
	}
	if data, err := fs.ReadFile(fsys, "package.json"); err == nil {
		p.node = true
		var pkg struct {
			Scripts         map[string]string `json:"scripts"`
			Dependencies    map[string]string `json:"dependencies"`
			DevDependencies map[string]string `json:"devDependencies"`
		}
		if err := json.Unmarshal(data, &pkg); err != nil {
			return p, fmt.Errorf("read package.json: %w", err)
		}
		test := pkg.Scripts["test"]
		p.nodeTest = test != "" && !strings.Contains(test, "no test specified")
		p.nodeBuild = pkg.Scripts["build"] != ""
		p.nodeStart = pkg.Scripts["start"] != ""
		_, p.next = pkg.Dependencies["next"]
		_, p.prisma = pkg.DevDependencies["prisma"]
	}
	if exists(fsys, "prisma/schema.prisma") {
		p.prisma = p.prisma || p.node
	}
	var py strings.Builder
	for _, name := range []string{"pyproject.toml", "requirements.txt", "setup.py"} {
		if data, err := fs.ReadFile(fsys, name); err == nil {
			p.python = true
			py.Write(data)
		}
	}
	lower := strings.ToLower(py.String())
	p.fastapi = strings.Contains(lower, "fastapi")
	p.django = strings.Contains(lower, "django")
	p.alembic = exists(fsys, "alembic.ini")
	p.manage = exists(fsys, "manage.py")
	if data, err := fs.ReadFile(fsys, "Gemfile"); err == nil {
		p.rails = railsGem().Match(data)
	}
	p.goMod = exists(fsys, "go.mod")
	p.detectDockerfileInputs(fsys)
	return p, nil
}

func railsGem() *regexp.Regexp { return regexp.MustCompile(`(?m)^\s*gem\s+["']rails["']`) }

func exists(fsys fs.FS, name string) bool {
	_, err := fs.Stat(fsys, name)
	return err == nil
}

// parseCompose reads the services of a compose file, in file order.
func parseCompose(data []byte) ([]service, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("YAML: %w", err)
	}
	if len(doc.Content) == 0 {
		return nil, nil
	}
	services := value(doc.Content[0], "services")
	if services == nil || services.Kind != yaml.MappingNode {
		return nil, nil
	}
	// Compose service names match this pattern; a quoted key can otherwise
	// smuggle newlines into the drafted manifest.
	validName := regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*$`)
	var out []service
	for i := 0; i+1 < len(services.Content); i += 2 {
		name := services.Content[i].Value
		if !validName.MatchString(name) {
			return nil, fmt.Errorf("invalid service name %q", name)
		}
		body := services.Content[i+1]
		s := service{name: name}
		s.build = value(body, "build") != nil
		if img := value(body, "image"); img != nil {
			s.image = img.Value
		}
		if prof := value(body, "profiles"); prof != nil && len(prof.Content) > 0 {
			s.profile = true
		}
		s.port = firstPort(value(body, "ports"))
		if s.port == "" {
			s.port = firstPort(value(body, "expose"))
		}
		out = append(out, s)
	}
	return out, nil
}

// value is a mapping node's value for key, or nil.
func value(n *yaml.Node, key string) *yaml.Node {
	if n == nil || n.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			return n.Content[i+1]
		}
	}
	return nil
}

// firstPort is the container port of the first entry in a ports or expose
// list: the part after the last colon, without a protocol, the first of a
// range, or the long syntax's target.
func firstPort(list *yaml.Node) string {
	if list == nil || list.Kind != yaml.SequenceNode || len(list.Content) == 0 {
		return ""
	}
	first := list.Content[0]
	if first.Kind == yaml.MappingNode {
		if t := value(first, "target"); t != nil {
			// The long syntax's target is container text like the short
			// syntax's port: a numeric 1..65535 or nothing, never a string
			// carrying newlines into the draft manifest.
			n, err := strconv.Atoi(t.Value)
			if err != nil || n < 1 || n > 65535 {
				return ""
			}
			return t.Value
		}
		return ""
	}
	port := first.Value
	if i := strings.LastIndex(port, ":"); i >= 0 {
		port = port[i+1:]
	}
	port, _, _ = strings.Cut(port, "/")
	port, _, _ = strings.Cut(port, "-")
	if _, err := strconv.Atoi(port); err != nil {
		return ""
	}
	return port
}

// exposedPort is the first port a Dockerfile EXPOSEs.
func exposedPort(dockerfile string) string {
	m := regexp.MustCompile(`(?mi)^\s*EXPOSE\s+(\d+)`).FindStringSubmatch(dockerfile)
	if m == nil {
		return ""
	}
	return m[1]
}

// mainService is the service the app is reached on: the first built,
// long-running service with a port, else the first built one, else the
// first that is neither a one-off nor a data store. Without one, it is the
// app service the draft asks for, and ok is false.
func (p project) mainService() (main service, ok bool) {
	running := slices.DeleteFunc(slices.Clone(p.services), func(s service) bool { return s.oneOff() })
	for _, pick := range []func(service) bool{
		func(s service) bool { return s.build && s.port != "" },
		func(s service) bool { return s.build },
		func(s service) bool { return !s.dataStore() },
	} {
		if i := slices.IndexFunc(running, pick); i >= 0 {
			return running[i], true
		}
	}
	return service{name: "app"}, false
}

// testRunner is a one-off service named for tests, if the compose file has
// one.
func (p project) testRunner() string {
	for _, name := range []string{"tests", "test"} {
		if slices.ContainsFunc(p.services, func(s service) bool { return s.name == name }) {
			return name
		}
	}
	return ""
}

func (p project) defaultPort() string {
	switch {
	case p.exposed != "":
		return p.exposed
	case p.fastapi, p.django:
		return "8000"
	case p.rails, p.node:
		return "3000"
	}
	return "8080"
}

func (p project) healthPath() string {
	switch {
	case p.rails:
		return "/up"
	case p.next:
		return "/api/health"
	}
	return "/health"
}

// testCommand is the command the test runner service or the main service
// would run, for the repo's language.
func (p project) testCommand() string {
	switch {
	case p.goMod:
		return "go test -json ./..."
	case p.nodeTest:
		return "npm test --"
	case p.python:
		return "pytest -q"
	case p.rails:
		return "bin/rails test"
	}
	return ""
}
