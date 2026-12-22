package sandbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// MutationDir is where a mutation container's writable volume is mounted.
// The head tree is copied to MutationDir/tree once, and the tools run
// there, since the image's own root is read-only.
const MutationDir = "/fc-mutation"

// mutationPrelude copies the image's working directory, the head build's
// tree, to the volume on the first run, and sets the folders a tool writes
// to there. A working directory of / is refused: copying the whole root
// is no tree.
const mutationPrelude = `set -e
if [ "$PWD" = / ]; then echo "fc-mutation: the test image has no working directory" >&2; exit 97; fi
if [ ! -e ` + MutationDir + `/.tree-ready ]; then
  rm -rf ` + MutationDir + `/tree && mkdir -p ` + MutationDir + `/tree
  cp -a "$PWD/." ` + MutationDir + `/tree/
  touch ` + MutationDir + `/.tree-ready
fi
mkdir -p ` + MutationDir + `/home ` + MutationDir + `/tmp ` + MutationDir + `/cache
export HOME=` + MutationDir + `/home TMPDIR=` + MutationDir + `/tmp GOTMPDIR=` + MutationDir + `/tmp GOCACHE=` + MutationDir + `/cache/go
cd ` + MutationDir + `/tree
set +e
`

// Mutate runs script in a mutation container: the test service's own
// container, hardened as the frozen model has it, with no network, the
// tools volume read-only at ToolsDir and a writable volume at MutationDir
// that keeps the copied tree between calls. Its output is capped like a
// test run's; a run past timeout is stopped and its container removed.
func (s *Sandbox) Mutate(ctx context.Context, tools MutationTools, script string, timeout time.Duration) (TestRun, error) {
	if s.plan.tests == nil {
		return TestRun{}, errors.New("mutate: the manifest has no tests.command")
	}
	model, err := s.mutationModel(ctx, tools)
	if err != nil {
		return TestRun{}, err
	}
	s.mutationRuns++
	name := fmt.Sprintf("%s-mutation-%d", s.project, s.mutationRuns)
	args := []string{"compose", "--project-directory", s.opts.Workspace, "-p", s.project, "-f", model,
		"run", "-T", "--rm", "--no-deps", "--name", name, "--entrypoint", "sh", s.plan.tests.Service, "-c", mutationPrelude + script}
	fmt.Fprintf(s.opts.Log, "fc-sandbox: mutate: docker compose run %s\n", name)
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	out, truncated, exit, err := s.docker.capture(runCtx, maxTestOutput, args...)
	if errors.Is(runCtx.Err(), context.DeadlineExceeded) && ctx.Err() == nil {
		rmCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), removeTimeout)
		defer cancel()
		if _, err := s.docker.output(rmCtx, "rm", "-f", name); err != nil {
			return TestRun{}, fmt.Errorf("remove the mutation container after its timeout: %w", err)
		}
		return TestRun{Output: out, Exit: -1, TimedOut: true, Truncated: truncated}, nil
	}
	if err != nil {
		return TestRun{}, fmt.Errorf("mutate: %w", err)
	}
	return TestRun{Output: out, Exit: exit, Truncated: truncated}, nil
}

// mutationModel writes, once, a copy of the frozen model whose test
// service has no network and mounts the tools and the mutation volume.
// Everything else about the service, its limits and hardening included,
// is the frozen model's.
func (s *Sandbox) mutationModel(ctx context.Context, tools MutationTools) (string, error) {
	path := filepath.Join(s.stateDir, "mutation-compose.json")
	if s.mutationVolume != "" {
		return path, nil
	}
	raw, err := os.ReadFile(s.frozen)
	if err != nil {
		return "", fmt.Errorf("mutate: read the frozen model: %w", err)
	}
	volume := s.project + "-mutation"
	model, err := mutationModel(raw, s.plan.tests.Service, tools.Volume, volume)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(path, model, 0o600); err != nil {
		return "", fmt.Errorf("mutate: write the model: %w", err)
	}
	if _, err := s.docker.output(ctx, append(append([]string{"volume", "create"}, s.labels()...), volume)...); err != nil {
		return "", fmt.Errorf("mutate: create the volume: %w", err)
	}
	// The service may run as any user, so the volume's root is open to
	// all, as /tmp is. Nothing else shares the volume.
	res, err := s.docker.run(ctx, nil, "run", "--rm", "--network", "none", "--cap-drop", "ALL",
		"--security-opt", "no-new-privileges", "--read-only", "--mount", "type=volume,src="+volume+",dst=/v", tools.Ref, "chmod", "1777", "/v")
	if err != nil {
		return "", fmt.Errorf("mutate: open the volume: %w", err)
	}
	if res.exit != 0 {
		return "", fmt.Errorf("mutate: open the volume: exit %d: %s", res.exit, lastLine(res.tail))
	}
	s.mutationVolume = volume
	return path, nil
}

// mutationModel edits a frozen model: service loses its networks and
// gains the two volumes, declared external so compose creates nothing.
func mutationModel(frozen []byte, service, toolsVolume, treeVolume string) ([]byte, error) {
	var m map[string]any
	if err := json.Unmarshal(frozen, &m); err != nil {
		return nil, fmt.Errorf("mutate: read the frozen model: %w", err)
	}
	services, _ := m["services"].(map[string]any)
	svc, ok := services[service].(map[string]any)
	if !ok {
		return nil, fmt.Errorf("mutate: the frozen model has no service %q", service)
	}
	for _, k := range []string{"networks", "depends_on", "links", "ports", "expose", "extra_hosts", "dns"} {
		delete(svc, k)
	}
	svc["network_mode"] = "none"
	vols, _ := svc["volumes"].([]any)
	svc["volumes"] = append(vols,
		map[string]any{"type": "volume", "source": toolsVolume, "target": ToolsDir, "read_only": true},
		map[string]any{"type": "volume", "source": treeVolume, "target": MutationDir},
	)
	declared, _ := m["volumes"].(map[string]any)
	if declared == nil {
		declared = map[string]any{}
	}
	declared[toolsVolume] = map[string]any{"external": true, "name": toolsVolume}
	declared[treeVolume] = map[string]any{"external": true, "name": treeVolume}
	m["volumes"] = declared
	out, err := json.Marshal(m)
	if err != nil {
		return nil, fmt.Errorf("mutate: write the model: %w", err)
	}
	return out, nil
}
