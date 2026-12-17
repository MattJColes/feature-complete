package scaffold

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// dockerfileName is the file fcx init drafts, at the repo root.
const dockerfileName = "Dockerfile"

// detectDockerfileInputs reads what the Dockerfile draft needs, and sets
// draftDockerfile when the repo has no Dockerfile and a stack to draft for.
func (p *project) detectDockerfileInputs(fsys fs.FS) {
	switch {
	case exists(fsys, "pnpm-lock.yaml"):
		p.nodeLock = "pnpm"
	case exists(fsys, "yarn.lock"):
		p.nodeLock = "yarn"
	case exists(fsys, "package-lock.json"):
		p.nodeLock = "npm"
	}
	p.uvLock = exists(fsys, "uv.lock") && exists(fsys, "pyproject.toml")
	p.requirements = exists(fsys, "requirements.txt")
	p.goSum = exists(fsys, "go.sum")
	switch {
	case exists(fsys, "app/main.py"):
		p.fastapiModule = "app.main:app"
	case exists(fsys, "main.py"):
		p.fastapiModule = "main:app"
	}
	p.draftDockerfile = !p.dockerfile && p.stack() != ""
}

// stack is the language the Dockerfile is drafted for. A Rails repo often
// carries a package.json and a Go or Python service often carries one for
// tooling, so Node is the last resort.
func (p project) stack() string {
	switch {
	case p.rails:
		return "rails"
	case p.goMod:
		return "go"
	case p.python:
		return "python"
	case p.node:
		return "node"
	}
	return ""
}

// WriteDockerfile drafts a Dockerfile at the root of the repo at dir when it
// has none and a stack fcx init knows, and returns its path. It returns an
// empty path when there is nothing to write. It never overwrites a file.
func WriteDockerfile(dir string) (string, error) {
	path := filepath.Join(dir, dockerfileName)
	if _, err := os.Lstat(path); err == nil {
		return "", nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("check %s: %w", path, err)
	}
	p, err := detect(os.DirFS(dir))
	if err != nil {
		return "", err
	}
	if !p.draftDockerfile {
		return "", nil
	}
	main, _ := p.mainService()
	port := main.port
	if port == "" {
		port = p.defaultPort()
	}
	// A Dockerfile is committed and read by everyone, so it is not private.
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644) //nolint:gosec // a committed, world-readable file
	if err != nil {
		if errors.Is(err, fs.ErrExist) {
			return "", nil
		}
		return "", fmt.Errorf("write %s: %w", path, err)
	}
	if _, err := f.WriteString(p.draftDockerfileText(port)); err != nil {
		_ = f.Close()
		return "", fmt.Errorf("write %s: %w", path, err)
	}
	if err := f.Close(); err != nil {
		return "", fmt.Errorf("write %s: %w", path, err)
	}
	return path, nil
}

const dockerfileTodo = "# TODO: drafted by fcx init. Review every line before you rely on it: base image, install, start command and port.\n"

// draftDockerfileText is the draft for the repo's stack. Every draft installs
// packages only at build time, runs as a non-root user, listens on
// 0.0.0.0 and writes nothing outside /tmp, because the sandbox makes the
// root filesystem read-only.
func (p project) draftDockerfileText(port string) string {
	switch p.stack() {
	case "rails":
		return railsDockerfile(port)
	case "go":
		return p.goDockerfile(port)
	case "python":
		return p.pythonDockerfile(port)
	}
	return p.nodeDockerfile(port)
}

func (p project) nodeDockerfile(port string) string {
	var install, run, build string
	switch p.nodeLock {
	case "pnpm":
		install, run, build = "corepack enable pnpm && pnpm install --frozen-lockfile", "pnpm", "pnpm build"
	case "yarn":
		install, run, build = "corepack enable yarn && yarn install --frozen-lockfile", "yarn", "yarn build"
	case "npm":
		install, run, build = "npm ci", "npm", "npm run build"
	default:
		install, run, build = "npm install", "npm", "npm run build"
	}
	var b strings.Builder
	b.WriteString(dockerfileTodo)
	b.WriteString("FROM node:24-bookworm-slim\nWORKDIR /app\n")
	b.WriteString("ENV NODE_ENV=development HOST=0.0.0.0 HOSTNAME=0.0.0.0 PORT=" + port + " npm_config_cache=/tmp/.npm\n")
	b.WriteString("COPY --chown=node:node . .\n")
	b.WriteString("RUN " + install + "\n")
	if p.nodeBuild {
		b.WriteString("RUN " + build + "\n")
	}
	b.WriteString("RUN chown -R node:node /app\nUSER node\nEXPOSE " + port + "\n")
	if p.nodeStart {
		fmt.Fprintf(&b, "CMD [%q, \"start\"]\n", run)
	} else {
		b.WriteString("# TODO: the package has no start script. Set the command that serves the app.\nCMD [\"node\", \"index.js\"]\n")
	}
	return b.String()
}

func (p project) pythonDockerfile(port string) string {
	var b strings.Builder
	b.WriteString(dockerfileTodo)
	b.WriteString("FROM python:3.13-slim\nWORKDIR /app\n")
	b.WriteString("ENV PYTHONDONTWRITEBYTECODE=1 PYTHONUNBUFFERED=1 PORT=" + port + "\n")
	switch {
	case p.uvLock:
		b.WriteString("ENV UV_PROJECT_ENVIRONMENT=/app/.venv UV_CACHE_DIR=/tmp/uv PATH=/app/.venv/bin:$PATH\n")
		b.WriteString("RUN pip install --no-cache-dir uv\n")
		b.WriteString("COPY . .\nRUN uv sync --frozen --no-dev\n")
	case p.requirements:
		b.WriteString("COPY . .\nRUN pip install --no-cache-dir -r requirements.txt\n")
	default:
		b.WriteString("COPY . .\nRUN pip install --no-cache-dir .\n")
	}
	b.WriteString("RUN useradd --uid 10001 --no-create-home app && chown -R app:app /app\nUSER app\nEXPOSE " + port + "\n")
	switch {
	case p.fastapi:
		module := p.fastapiModule
		note := ""
		if module == "" {
			module, note = "app.main:app", " # TODO: check the module\n"
		}
		fmt.Fprintf(&b, "CMD [\"uvicorn\", %q, \"--host\", \"0.0.0.0\", \"--port\", %q]%s", module, port, note)
		if note == "" {
			b.WriteString("\n")
		}
	case p.django && p.manage:
		fmt.Fprintf(&b, "CMD [\"python\", \"manage.py\", \"runserver\", \"0.0.0.0:%s\"]\n", port)
	default:
		b.WriteString("# TODO: set the start command. It must listen on 0.0.0.0.\nCMD [\"python\", \"main.py\"]\n")
	}
	return b.String()
}

func (p project) goDockerfile(port string) string {
	var b strings.Builder
	b.WriteString(dockerfileTodo)
	b.WriteString("FROM golang:1.26 AS build\nWORKDIR /src\n")
	if p.goSum {
		b.WriteString("COPY go.mod go.sum ./\n")
	} else {
		b.WriteString("COPY go.mod ./\n")
	}
	b.WriteString("RUN go mod download\nCOPY . .\n")
	b.WriteString("# TODO: point go build at your main package if it is not the repo root.\n")
	b.WriteString("RUN CGO_ENABLED=0 go build -trimpath -o /out/app .\n\n")
	b.WriteString("FROM debian:bookworm-slim\n")
	b.WriteString("RUN useradd --uid 10001 --no-create-home app\n")
	b.WriteString("COPY --from=build /out/app /usr/local/bin/app\n")
	b.WriteString("ENV PORT=" + port + "\nUSER app\nEXPOSE " + port + "\nCMD [\"app\"]\n")
	return b.String()
}

func railsDockerfile(port string) string {
	var b strings.Builder
	b.WriteString(dockerfileTodo)
	b.WriteString("FROM ruby:3.4-slim\nWORKDIR /app\n")
	b.WriteString("RUN apt-get update \\\n && apt-get install -y --no-install-recommends build-essential git libpq-dev libyaml-dev \\\n && rm -rf /var/lib/apt/lists/*\n")
	b.WriteString("ENV RAILS_ENV=development RAILS_LOG_TO_STDOUT=1 PORT=" + port + "\n")
	b.WriteString("COPY Gemfile Gemfile.lock* ./\nRUN bundle install\nCOPY . .\n")
	b.WriteString("# The root filesystem is read-only in the sandbox; /tmp is the one writable place.\n")
	b.WriteString("RUN rm -rf tmp log && ln -s /tmp tmp && ln -s /tmp log\n")
	b.WriteString("RUN useradd --uid 10001 --no-create-home app\nUSER app\nEXPOSE " + port + "\n")
	fmt.Fprintf(&b, "CMD [\"bin/rails\", \"server\", \"-b\", \"0.0.0.0\", \"-p\", %q, \"-P\", \"/tmp/server.pid\"]\n", port)
	return b.String()
}
