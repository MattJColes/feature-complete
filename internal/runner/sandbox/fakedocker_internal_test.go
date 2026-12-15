package sandbox

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// fakeDockerScript records each call's arguments in calls and answers by the
// first rule in rules whose glob matches them: an exit code, a file to print
// and, optionally, a name that makes the rule fire once only. An empty field
// is written as "-", since read folds runs of tabs together.
const fakeDockerScript = `#!/bin/bash
d="$(dirname "$0")"
printf '%s\n' "$*" >> "$d/calls"
while IFS=$'\t' read -r pat code out once; do
  [ -z "$pat" ] && continue
  if [[ "$*" == $pat ]]; then
    if [ "$once" != - ]; then
      [ -e "$d/once.$once" ] && continue
      touch "$d/once.$once"
    fi
    [ "$out" != - ] && cat "$d/$out"
    exit "$code"
  fi
done < "$d/rules"
exit 0
`

// fakeDocker is a docker CLI that runs no containers.
type fakeDocker struct {
	t   *testing.T
	dir string
}

// rule is one answer: calls matching pattern exit with code and print
// output; once, if set, names a rule that answers only the first match.
type rule struct {
	pattern, output, once string
	code                  int
}

func newFakeDocker(t *testing.T, rules ...rule) (*fakeDocker, *dockerCLI) {
	t.Helper()
	dir := t.TempDir()
	f := &fakeDocker{t: t, dir: dir}
	bin := filepath.Join(dir, "docker")
	if err := os.WriteFile(bin, []byte(fakeDockerScript), 0o700); err != nil { //nolint:gosec // an executable test script
		t.Fatal(err)
	}
	var lines []string
	for i, r := range rules {
		out, once := "-", r.once
		if once == "" {
			once = "-"
		}
		if r.output != "" {
			out = "out" + strings.Repeat("x", i+1)
			if err := os.WriteFile(filepath.Join(dir, out), []byte(r.output), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		lines = append(lines, strings.Join([]string{r.pattern, strconv.Itoa(r.code), out, once}, "\t"))
	}
	if err := os.WriteFile(filepath.Join(dir, "rules"), []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return f, &dockerCLI{bin: bin, env: []string{"PATH=" + os.Getenv("PATH")}, dir: dir, log: io.Discard}
}

// calls lists each call's arguments, in order.
func (f *fakeDocker) calls() []string {
	f.t.Helper()
	raw, err := os.ReadFile(filepath.Join(f.dir, "calls"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		f.t.Fatal(err)
	}
	return strings.Split(strings.TrimRight(string(raw), "\n"), "\n")
}

// index is the position of the first call that starts with prefix, or -1.
func index(calls []string, prefix string) int {
	for i, c := range calls {
		if strings.HasPrefix(c, prefix) {
			return i
		}
	}
	return -1
}

func count(calls []string, prefix string) int {
	n := 0
	for _, c := range calls {
		if strings.HasPrefix(c, prefix) {
			n++
		}
	}
	return n
}

// cancelled is a context that is already done, as t.Context() is when a
// cleanup runs.
func cancelled() context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return ctx
}
