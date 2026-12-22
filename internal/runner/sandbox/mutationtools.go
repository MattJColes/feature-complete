package sandbox

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// ToolsDir is where a mutation container finds the tools volume, mounted
// read-only.
const ToolsDir = "/fc-tools"

// The tool versions the tools image holds. TestToolVersionsMatchTheImage
// holds them to images/mutation-tools, which the image is built from.
const (
	GremlinsVersion = "v0.9.2"
	MutmutVersion   = "3.10.0"
	StrykerVersion  = "10.2.0"
)

// GremlinsPath is the static gremlins binary in the tools volume. It runs
// against any Go version the app's image has.
const GremlinsPath = ToolsDir + "/go/gremlins"

// pythonMinors are the Python versions the image has mutmut wheels for.
const pythonMinors = "3.10 3.11 3.12 3.13 3.14"

// PythonMinors lists the Python versions mutmut can be installed for.
func PythonMinors() []string { return strings.Fields(pythonMinors) }

// ToolsUnavailableError says the mutation tools cannot be used, so the
// mutation check skips. Reason is the skip reason, written for the report.
type ToolsUnavailableError struct {
	Reason string
}

func (e *ToolsUnavailableError) Error() string { return "mutation tools unavailable: " + e.Reason }

// MutationTools is the pinned tools image, unpacked into a volume.
type MutationTools struct {
	// Ref is the image, repository@sha256:digest.
	Ref string `json:"ref"`
	// Volume holds the image's /tools, filled once per digest.
	Volume string `json:"volume"`
}

// Mount is the --mount value that puts the tools at ToolsDir, read-only.
func (t MutationTools) Mount() string {
	return "type=volume,src=" + t.Volume + ",dst=" + ToolsDir + ",readonly"
}

// MutationTools pulls the pinned tools image by digest and unpacks it into
// a volume for the mutation containers. A missing pin, a failed pull or an
// image under another digest is a ToolsUnavailableError: the check skips
// with its reason and no tool runs. A sandbox prepares them once and
// answers later calls for the same image from what it holds.
func (s *Sandbox) MutationTools(ctx context.Context, ref string) (MutationTools, error) {
	if s.tools != nil && s.tools.Ref == ref {
		return *s.tools, nil
	}
	tools, err := prepareTools(ctx, s.docker, ref)
	if err != nil {
		return MutationTools{}, err
	}
	s.tools = &tools
	return tools, nil
}

// toolsRef is an image pinned by digest, with no tag.
var toolsRef = regexp.MustCompile(`^([a-z0-9][a-z0-9._:/-]*)@(sha256:[0-9a-f]{64})$`)

func prepareTools(ctx context.Context, d *dockerCLI, ref string) (MutationTools, error) {
	if ref == "" {
		return MutationTools{}, &ToolsUnavailableError{Reason: "this build of fc-runner pins no mutation tools image"}
	}
	m := toolsRef.FindStringSubmatch(ref)
	if m == nil || strings.Contains(m[1][strings.LastIndex(m[1], "/")+1:], ":") {
		return MutationTools{}, &ToolsUnavailableError{Reason: fmt.Sprintf("the mutation tools image %q is not pinned by digest", ref)}
	}
	repo, digest := m[1], m[2]
	res, err := d.run(ctx, nil, "pull", "--quiet", ref)
	if err != nil {
		return MutationTools{}, err
	}
	if res.exit != 0 {
		return MutationTools{}, &ToolsUnavailableError{Reason: fmt.Sprintf("could not pull the mutation tools image %s: exit %d: %s", ref, res.exit, lastLine(res.tail))}
	}
	if err := checkToolsDigest(ctx, d, ref, repo, digest); err != nil {
		return MutationTools{}, err
	}
	tools := MutationTools{Ref: ref, Volume: "fc-mutation-tools-" + strings.TrimPrefix(digest, "sha256:")[:16]}
	if err := fillTools(ctx, d, tools, digest); err != nil {
		return MutationTools{}, err
	}
	return tools, nil
}

// checkToolsDigest refuses a pulled image unless it is repo at digest.
func checkToolsDigest(ctx context.Context, d *dockerCLI, ref, repo, digest string) error {
	out, err := d.output(ctx, "image", "inspect", "--format", "{{json .RepoDigests}}", ref)
	if err != nil {
		return &ToolsUnavailableError{Reason: fmt.Sprintf("could not read the mutation tools image's digest: %v", err)}
	}
	var digests []string
	if err := json.Unmarshal([]byte(out), &digests); err != nil {
		return &ToolsUnavailableError{Reason: fmt.Sprintf("could not read the mutation tools image's digest: %v", err)}
	}
	if !slices.Contains(digests, repo+"@"+digest) {
		return &ToolsUnavailableError{Reason: fmt.Sprintf("the mutation tools image's digest %s does not match the pinned %s", strings.Join(digests, ", "), ref)}
	}
	return nil
}

// fillTools copies the image's /tools into the volume unless the volume's
// marker already names the digest. The marker is written last, so a fill
// that was cut short is redone.
func fillTools(ctx context.Context, d *dockerCLI, tools MutationTools, digest string) error {
	if _, err := d.run(ctx, nil, "volume", "create", "--label", "dev.feature-complete.mutation-tools="+strings.TrimPrefix(digest, "sha256:"), tools.Volume); err != nil {
		return err
	}
	hardened := []string{"run", "--rm", "--network", "none", "--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--read-only"}
	out, _, exit, err := d.capture(ctx, 1024, append(hardened, "--mount", "type=volume,src="+tools.Volume+",dst=/check,readonly", tools.Ref, "cat", "/check/.digest")...)
	if err != nil {
		return err
	}
	if exit == 0 && strings.TrimSpace(string(out)) == digest {
		return nil
	}
	// digest matched toolsRef, so it is safe in the script.
	script := "rm -rf /dst/* /dst/.digest && cp -R /tools/. /dst/ && echo " + digest + " > /dst/.digest"
	res, err := d.run(ctx, nil, append(hardened, "--mount", "type=volume,src="+tools.Volume+",dst=/dst", tools.Ref, "sh", "-c", script)...)
	if err != nil {
		return err
	}
	if res.exit != 0 {
		return &ToolsUnavailableError{Reason: fmt.Sprintf("could not unpack the mutation tools: exit %d: %s", res.exit, lastLine(res.tail))}
	}
	return nil
}

func lastLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.LastIndexByte(s, '\n'); i >= 0 {
		return s[i+1:]
	}
	return s
}

// PythonInstall is the arguments to the mutation tree's python that
// install mutmut from the wheelhouse for minor, with no index. An
// unsupported minor is an error naming the ones the image has.
func PythonInstall(minor string) ([]string, error) {
	if !slices.Contains(PythonMinors(), minor) {
		return nil, fmt.Errorf("mutmut %s is shipped for Python %s, not %q", MutmutVersion, pythonMinors, minor)
	}
	return []string{"-m", "pip", "install", "--quiet", "--disable-pip-version-check", "--no-index",
		"--find-links", ToolsDir + "/python/" + minor, "mutmut==" + MutmutVersion}, nil
}

// safeDir is a folder name that needs no quoting in a shell script.
var safeDir = regexp.MustCompile(`^/[A-Za-z0-9._/-]+$`)

// StrykerInstallScript installs Stryker and its runner plugins into the
// current folder, the mutation tree, from the image's npm cache with no
// network. npm writes to its cache, so the script copies the read-only
// cache to scratch first.
func StrykerInstallScript(scratch string) (string, error) {
	if !safeDir.MatchString(scratch) {
		return "", fmt.Errorf("the npm cache folder %q is not an absolute path of plain characters", scratch)
	}
	// Keep npm ci away from the app's dependencies, but let the plugins
	// resolve Jest and Vitest from the parent node_modules.
	return "cp -R " + ToolsDir + "/node/cache " + scratch +
		" && mkdir -p node_modules/.bin node_modules/@stryker-mutator" +
		" && tools=$(mktemp -d node_modules/.fc-XXXXXX)" +
		" && cp " + ToolsDir + "/node/package*.json \"$tools/\"" +
		" && npm ci --offline --prefix \"$tools\" --cache " + scratch +
		" --no-audit --no-fund --ignore-scripts --legacy-peer-deps --loglevel=error" +
		` && for pkg in core jest-runner vitest-runner; do
  dest=node_modules/@stryker-mutator/$pkg
  if [ -e "$dest" ] || [ -L "$dest" ]; then mv "$dest" "$tools/$pkg" || exit 1; fi
  ln -s "../../$tools/node_modules/@stryker-mutator/$pkg" "$dest" || exit 1
done && ln -sfn ../@stryker-mutator/core/bin/stryker.js node_modules/.bin/stryker`, nil
}
