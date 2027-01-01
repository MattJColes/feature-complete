package scaffold

import (
	"fmt"
	"strings"
)

func render(p project) string {
	file := p.compose
	if file == "" {
		file = "compose.fc.yml"
	}
	dc := "docker compose -f " + file
	main, found := p.mainService()
	noApp := p.compose != "" && !found
	if noApp {
		dc += " -f compose.fc.yml"
	}
	port := main.port
	if port == "" {
		port = p.defaultPort()
	}
	base := "http://" + main.name + ":" + port

	var b strings.Builder
	b.WriteString("# Drafted by fcx init. Check every line marked TODO, then run fcx doctor.\n")
	b.WriteString("# Every command is a docker compose call: fc-runner runs no shell.\n")
	if p.compose == "" {
		writeComposeHint(&b, p, port)
	}
	if noApp {
		writeAppServiceHint(&b, p, port)
	}
	b.WriteString("version: 1\napp:\n")
	fmt.Fprintf(&b, "  build: %s build\n", dc)
	fmt.Fprintf(&b, "  start: %s\n", startCommand(dc, p))
	fmt.Fprintf(&b, "  health: %s%s # TODO: check the app answers 2xx here once it is up\n", base, p.healthPath())
	fmt.Fprintf(&b, "  base_url: %s # TODO: check the service name and port\n", base)

	if setup := setupCommands(dc, main.name, p); len(setup) > 0 {
		b.WriteString("setup:\n")
		for _, s := range setup {
			fmt.Fprintf(&b, "  - %s # TODO: check, and add your seed command\n", s)
		}
	}
	b.WriteString("# TODO: add the test users, seeded by setup, if the app has a login.\n")
	b.WriteString("# auth:\n#   login: ui\n#   login_path: /login\n#   users:\n")
	b.WriteString("#     - role: admin\n#       email: admin@fc.test\n#       password_env: FC_ADMIN_PW\n")

	if cmd := testsCommand(dc, main.name, p); cmd == "" {
		b.WriteString("# TODO: no test command found. Add tests.command, a docker compose exec or run.\n")
	} else {
		fmt.Fprintf(&b, "tests:\n  command: %s\n", cmd)
	}

	b.WriteString("egress:\n  # Hosts the build may reach through the allowlist proxy. Add any other the build needs.\n  build:\n")
	for _, h := range egressHosts(p) {
		fmt.Fprintf(&b, "    - %s\n", h)
	}
	return b.String()
}

func writeComposeHint(b *strings.Builder, p project, port string) {
	b.WriteString("# TODO: there is no compose file. fc-runner runs the app with Docker Compose,\n")
	if p.dockerfile || p.draftDockerfile {
		b.WriteString("# so add compose.fc.yml next to the Dockerfile, for example:\n")
	} else {
		b.WriteString("# so add a Dockerfile and compose.fc.yml, for example:\n")
	}
	b.WriteString("#   services:\n#     app:\n#       build: .\n")
	fmt.Fprintf(b, "#       ports: [\"%s:%s\"]\n", port, port)
}

// writeAppServiceHint asks for an app service in a second compose file, so
// a compose file kept for local development stays as it is.
func writeAppServiceHint(b *strings.Builder, p project, port string) {
	var stores []string
	for _, s := range p.services {
		if !s.oneOff() {
			stores = append(stores, s.name)
		}
	}
	fmt.Fprintf(b, "# TODO: %s has no service for the app, only data stores (%s).\n", p.compose, strings.Join(stores, ", "))
	b.WriteString("# fc-runner runs the app with Docker Compose,\n")
	b.WriteString("# so add compose.fc.yml next to it, for example:\n")
	b.WriteString("#   services:\n#     app:\n#       build: .\n")
	fmt.Fprintf(b, "#       ports: [\"%s:%s\"]\n", port, port)
}

// startCommand starts every long-running service. When the compose file has
// one-off services, it names the others, so a one-off never starts.
func startCommand(dc string, p project) string {
	if p.compose == "" {
		return dc + " up -d app"
	}
	var names []string
	excluded := false
	for _, s := range p.services {
		if s.oneOff() {
			excluded = true
			continue
		}
		names = append(names, s.name)
	}
	if !excluded || len(names) == 0 {
		return dc + " up -d"
	}
	return dc + " up -d " + strings.Join(names, " ")
}

// testsCommand prefers a compose service made for tests, else runs the
// language's runner, npm's test script included, inside the main service.
// fc-runner runs only docker compose commands, so it is never bare.
func testsCommand(dc, main string, p project) string {
	cmd := p.testCommand()
	if cmd == "" {
		return ""
	}
	if runner := p.testRunner(); runner != "" {
		return dc + " run --rm --no-deps " + runner + " " + cmd
	}
	return dc + " exec -T " + main + " " + cmd
}

func setupCommands(dc, main string, p project) []string {
	exec := dc + " exec -T " + main + " "
	var out []string
	switch {
	case p.rails:
		out = append(out, exec+"bin/rails db:prepare")
	case p.alembic:
		out = append(out, exec+"alembic upgrade head")
	case p.manage:
		out = append(out, exec+"python manage.py migrate")
	case p.prisma:
		out = append(out, exec+"npx prisma migrate deploy")
	}
	return out
}

// egressHosts are Docker Hub, for base images, and the package registries
// of the languages found.
func egressHosts(p project) []string {
	hosts := []string{
		"registry-1.docker.io", "auth.docker.io", "production.cloudflare.docker.com",
		"production.cloudfront.docker.com", "docker-images-prod.s3.dualstack.us-east-1.amazonaws.com",
	}
	if p.node {
		hosts = append(hosts, "registry.npmjs.org")
		if p.prisma {
			hosts = append(hosts, "binaries.prisma.sh")
		}
	}
	if p.python {
		hosts = append(hosts, "pypi.org", "files.pythonhosted.org")
	}
	if p.rails {
		hosts = append(hosts, "rubygems.org", "index.rubygems.org")
		if p.draftDockerfile {
			// The drafted image installs the compilers native gems need.
			hosts = append(hosts, "deb.debian.org", "security.debian.org")
		}
	}
	if p.goMod {
		hosts = append(hosts, "proxy.golang.org", "sum.golang.org")
	}
	return hosts
}
