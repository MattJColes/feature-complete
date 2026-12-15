package sandbox

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

// ErrUnsupportedCommand marks a manifest command the sandbox will not run.
// The manifest names shell commands, but fc-runner never hands one to a
// shell: it runs Docker Compose itself, so every command must be a
// `docker compose` call it can check word by word.
var ErrUnsupportedCommand = errors.New("unsupported manifest command")

// Command is one manifest command, parsed. fc-runner keeps only the parts it
// understands and rebuilds the call itself against the frozen compose file.
type Command struct {
	// Files are the -f/--file values, relative to the workspace.
	Files []string
	// Profiles are the --profile values.
	Profiles []string
	// EnvFile is the --env-file value, relative to the workspace.
	EnvFile string
	// Sub is the compose subcommand: build, up, exec or run.
	Sub string
	// Flags are the subcommand's flags, as written.
	Flags []string
	// Service is the target of exec and run.
	Service string
	// Args are the services for build and up, or the command for exec and
	// run.
	Args []string
}

// subFlags lists, per subcommand, the flags fc-runner passes through, and
// whether each takes a value. Anything else is refused: a flag that could
// raise privilege, mount a host path or publish a port has no entry.
func subFlags(sub string) (map[string]bool, bool) {
	switch sub {
	case "build":
		return map[string]bool{"--pull": false, "--no-cache": false, "-q": false, "--quiet": false}, true
	case "up":
		return map[string]bool{
			"-d": false, "--detach": false, "--wait": false, "--build": false, "--no-build": false,
			"--force-recreate": false, "--remove-orphans": false, "--no-deps": false, "--quiet-pull": false,
		}, true
	case "exec":
		return map[string]bool{
			"-T": false, "--no-TTY": false, "-e": true, "--env": true,
			"-w": true, "--workdir": true, "--index": true,
		}, true
	case "run":
		return map[string]bool{
			"--rm": false, "-T": false, "--no-TTY": false, "--no-deps": false, "--quiet-pull": false,
			"-e": true, "--env": true, "-w": true, "--workdir": true, "--entrypoint": true,
		}, true
	}
	return nil, false
}

// ParseCommand reads one manifest command. It accepts only `docker compose`
// with -f/--file, --profile and --env-file before a build, up, exec or run
// subcommand, and refuses any shell syntax: there is no shell to read it.
func ParseCommand(s string) (Command, error) {
	words, err := splitWords(s)
	if err != nil {
		return Command{}, err
	}
	if len(words) < 3 || words[0] != "docker" || words[1] != "compose" {
		return Command{}, fmt.Errorf("%w: %q must start with \"docker compose\"", ErrUnsupportedCommand, s)
	}
	var c Command
	rest := words[2:]
	for len(rest) > 0 && strings.HasPrefix(rest[0], "-") {
		name, value, used, err := flagValue(rest, true)
		if err != nil {
			return Command{}, err
		}
		switch name {
		case "-f", "--file":
			if err := checkLocalPath(name, value); err != nil {
				return Command{}, err
			}
			c.Files = append(c.Files, value)
		case "--profile":
			c.Profiles = append(c.Profiles, value)
		case "--env-file":
			if err := checkLocalPath(name, value); err != nil {
				return Command{}, err
			}
			c.EnvFile = value
		default:
			return Command{}, fmt.Errorf("%w: compose flag %s is not allowed", ErrUnsupportedCommand, name)
		}
		rest = rest[used:]
	}
	if len(rest) == 0 {
		return Command{}, fmt.Errorf("%w: %q has no subcommand", ErrUnsupportedCommand, s)
	}
	c.Sub, rest = rest[0], rest[1:]
	allowed, ok := subFlags(c.Sub)
	if !ok {
		return Command{}, fmt.Errorf("%w: docker compose %s is not allowed; use build, up, exec or run", ErrUnsupportedCommand, c.Sub)
	}
	for len(rest) > 0 && strings.HasPrefix(rest[0], "-") {
		name, _, used, err := flagValue(rest, false)
		if err != nil {
			return Command{}, err
		}
		takesValue, known := allowed[name]
		if !known {
			return Command{}, fmt.Errorf("%w: docker compose %s flag %s is not allowed", ErrUnsupportedCommand, c.Sub, name)
		}
		if takesValue {
			name, value, n, err := flagValue(rest, true)
			if err != nil {
				return Command{}, err
			}
			c.Flags = append(c.Flags, name, value)
			used = n
		} else {
			if strings.Contains(rest[0], "=") {
				return Command{}, fmt.Errorf("%w: flag %s takes no value", ErrUnsupportedCommand, name)
			}
			c.Flags = append(c.Flags, name)
		}
		rest = rest[used:]
	}
	if c.Sub == "exec" || c.Sub == "run" {
		if len(rest) == 0 {
			return Command{}, fmt.Errorf("%w: docker compose %s needs a service", ErrUnsupportedCommand, c.Sub)
		}
		c.Service, rest = rest[0], rest[1:]
	}
	if len(rest) > 0 {
		c.Args = rest
	}
	return c, nil
}

// flagValue reads the flag at words[0]. With wantValue it also reads the
// value, from --name=value or the next word, and says how many words it used.
func flagValue(words []string, wantValue bool) (name, value string, used int, err error) {
	name, value, inline := strings.Cut(words[0], "=")
	if !wantValue {
		return name, "", 1, nil
	}
	if inline {
		return name, value, 1, nil
	}
	if len(words) < 2 {
		return "", "", 0, fmt.Errorf("%w: flag %s needs a value", ErrUnsupportedCommand, name)
	}
	return name, words[1], 2, nil
}

// checkLocalPath refuses a path that is absolute or climbs out of the
// workspace.
func checkLocalPath(flag, path string) error {
	if !filepath.IsLocal(path) {
		return fmt.Errorf("%w: %s %q must be a path inside the repository", ErrUnsupportedCommand, flag, path)
	}
	return nil
}

// checkStep refuses a subcommand in the wrong boot step: app.build builds,
// app.start starts, and setup and tests.command run commands in containers.
func checkStep(step string, c Command) error {
	var want []string
	switch {
	case step == StepBuild:
		want = []string{"build"}
	case step == StepStart:
		want = []string{"up"}
	case strings.HasPrefix(step, "setup["), step == StepTests:
		want = []string{"exec", "run"}
	}
	if !slices.Contains(want, c.Sub) {
		return fmt.Errorf("%w: %s must use docker compose %s, not %s",
			ErrUnsupportedCommand, step, strings.Join(want, " or "), c.Sub)
	}
	return nil
}

// splitWords splits s the way a POSIX shell splits plain words with quotes,
// and refuses everything a shell would expand or act on: there is no shell
// here, so such syntax would not mean what its author expected.
func splitWords(s string) ([]string, error) {
	var (
		words   []string
		cur     strings.Builder
		inWord  bool
		refused = func(what string) error {
			return fmt.Errorf("%w: %s is not allowed; fc-runner runs the command without a shell", ErrUnsupportedCommand, what)
		}
	)
	r := []rune(s)
	for i := 0; i < len(r); i++ {
		c := r[i]
		switch {
		case c == ' ' || c == '\t':
			if inWord {
				words = append(words, cur.String())
				cur.Reset()
				inWord = false
			}
		case c == '\'':
			end := slices.Index(r[i+1:], '\'')
			if end < 0 {
				return nil, refused("an unterminated quote")
			}
			cur.WriteString(string(r[i+1 : i+1+end]))
			i += end + 1
			inWord = true
		case c == '"':
			i++
			for ; i < len(r) && r[i] != '"'; i++ {
				switch r[i] {
				case '$', '`':
					return nil, refused(fmt.Sprintf("%q", r[i]))
				case '\\':
					if i+1 < len(r) && strings.ContainsRune(`"\$`+"`", r[i+1]) {
						i++
					}
				}
				cur.WriteRune(r[i])
			}
			if i >= len(r) {
				return nil, refused("an unterminated quote")
			}
			inWord = true
		case c == '\\':
			if i+1 >= len(r) || r[i+1] == '\n' {
				return nil, refused("a trailing backslash")
			}
			i++
			cur.WriteRune(r[i])
			inWord = true
		case strings.ContainsRune(";&|<>()$`\n\r*?[]{}", c):
			return nil, refused(fmt.Sprintf("%q", c))
		case (c == '#' || c == '~') && !inWord:
			return nil, refused(fmt.Sprintf("%q at the start of a word", c))
		default:
			cur.WriteRune(c)
			inWord = true
		}
	}
	if inWord {
		words = append(words, cur.String())
	}
	if len(words) == 0 {
		return nil, fmt.Errorf("%w: the command is empty", ErrUnsupportedCommand)
	}
	return words, nil
}
