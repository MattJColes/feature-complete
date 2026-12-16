package sandbox_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/MattJColes/feature-complete/internal/runner/sandbox"
	"github.com/MattJColes/feature-complete/internal/runner/sandbox/sandboxtest"
)

// TestBootRemovesOrphanedSandboxes leaves behind what a killed run would:
// a labelled project made five hours ago with a one-hour max age, with a
// network, its own and compose's containers, a builder, volumes and an
// image. The next Boot must remove all of it, and leave a fresh project,
// unlabelled resources and a builder whose name only starts the same alone.
func TestBootRemovesOrphanedSandboxes(t *testing.T) {
	sandboxtest.RequireDocker(t)
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	suffix := hex.EncodeToString(b)
	old, fresh := "fc-reapold"+suffix, "fc-reapnew"+suffix
	builder := "buildx_buildkit_" + old + "0"
	docker := func(args ...string) string {
		t.Helper()
		out, err := sandboxtest.Docker(t, args...)
		if err != nil {
			t.Fatalf("docker %s: %v: %s", strings.Join(args, " "), err, out)
		}
		return out
	}
	labels := func(project string, created time.Time) []string {
		return []string{
			"--label", "dev.feature-complete.sandbox=" + project,
			"--label", fmt.Sprintf("dev.feature-complete.created=%d", created.Unix()),
			"--label", "dev.feature-complete.max-age=3600",
		}
	}
	importImage := func(tag string, change ...string) {
		t.Helper()
		args := []string{"import"}
		for _, c := range change {
			args = append(args, "--change", c)
		}
		cmd := exec.CommandContext(t.Context(), "docker", append(args, "-", tag)...)
		// A tar archive with no files: just the end-of-archive marker.
		cmd.Stdin = bytes.NewReader(make([]byte, 1024))
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("docker import %s: %v: %s", tag, err, out)
		}
	}
	oldImage, keepImage := old+"-image", "fc-reapkeep"+suffix
	oldNet, freshNet, decoyNet := old+"-run", fresh+"-run", "fc-reapdecoy"+suffix+"-run"
	oldCtrs := []string{old + "-proxy", old + "-app-1", builder}
	keepCtrs := []string{fresh + "-proxy", builder + "decoy", "fc-reapdecoy" + suffix}
	oldVols := []string{old + "_data", builder + "_state"}
	t.Cleanup(func() {
		ctx := context.WithoutCancel(t.Context())
		for _, args := range [][]string{
			append([]string{"rm", "-f", "-v"}, append(oldCtrs, keepCtrs...)...),
			append([]string{"volume", "rm", "-f"}, oldVols...),
			{"network", "rm", oldNet, freshNet, decoyNet},
			{"image", "rm", "-f", oldImage, keepImage},
		} {
			// Most are gone already; what is left is removed here.
			_ = exec.CommandContext(ctx, "docker", args...).Run()
		}
	})

	now := time.Now()
	// Other test packages boot sandboxes on the same daemon at the same
	// time, and every boot reaps. A fresh guard container in the old
	// project keeps their reapers off it until it is fully made; it is
	// removed just before this test's own boot.
	guard := old + "-guard"
	oldCtrs = append(oldCtrs, guard)
	importImage(keepImage)
	docker(append(append([]string{"create", "--name", guard}, labels(old, now)...), keepImage, "/x")...)
	// The image carries the labels as the browser image does; a container
	// made from it inherits them.
	importImage(oldImage, fmt.Sprintf("LABEL dev.feature-complete.sandbox=%s dev.feature-complete.created=%d dev.feature-complete.max-age=3600", old, now.Add(-5*time.Hour).Unix()))
	docker(append(append([]string{"network", "create", "--internal"}, labels(old, now.Add(-5*time.Hour))...), oldNet)...)
	docker(append(append([]string{"network", "create", "--internal"}, labels(fresh, now)...), freshNet)...)
	docker("network", "create", "--internal", decoyNet)
	docker(append(append([]string{"create", "--name", old + "-proxy", "--network", oldNet}, labels(old, now.Add(-5*time.Hour))...), oldImage, "/x")...)
	docker("create", "--name", old+"-app-1", "--network", oldNet, "--label", "com.docker.compose.project="+old, oldImage, "/x")
	docker("create", "--name", builder, keepImage, "/x")
	docker("volume", "create", "--label", "com.docker.compose.project="+old, old+"_data")
	docker("volume", "create", builder+"_state")
	docker(append(append([]string{"create", "--name", fresh + "-proxy", "--network", freshNet}, labels(fresh, now)...), keepImage, "/x")...)
	docker("create", "--name", builder+"decoy", keepImage, "/x")
	docker("create", "--name", "fc-reapdecoy"+suffix, "--network", decoyNet, keepImage, "/x")
	docker("rm", guard)

	// An empty workspace stops the boot at its first step after the
	// reaper, so the test needs no build.
	log := &sandboxtest.LockedBuffer{}
	opts := sandboxtest.Options(t, ".feature-complete.yml", log)
	opts.Workspace = t.TempDir()
	sb, err := sandbox.Boot(t.Context(), opts)
	if err == nil {
		_ = sb.Close(t.Context())
		t.Fatal("a boot with an empty workspace succeeded")
	}
	t.Logf("the boot stopped as planned: %v", err)
	// In the moment between removing the guard and this boot, another
	// package's boot can reap the orphan first. Then this log is silent, and
	// the checks below still prove the orphan is gone.
	if !strings.Contains(log.String(), "removed orphaned sandbox "+old) {
		t.Logf("this boot did not name the orphan, so another boot reaped it:\n%s", log)
	}
	exists := func(kind, name string) bool {
		return exec.CommandContext(t.Context(), "docker", "inspect", "--type", kind, name).Run() == nil
	}
	for kind, names := range map[string][]string{
		"network": {oldNet}, "container": oldCtrs, "volume": oldVols, "image": {oldImage},
	} {
		for _, n := range names {
			if exists(kind, n) {
				t.Errorf("the orphaned %s %s survived the boot", kind, n)
			}
		}
	}
	for kind, names := range map[string][]string{
		"network": {freshNet, decoyNet}, "container": keepCtrs, "image": {keepImage},
	} {
		for _, n := range names {
			if !exists(kind, n) {
				t.Errorf("the boot removed %s %s, which is not an orphan", kind, n)
			}
		}
	}
}

// TestBootRemovesASandboxWhoseRunDied leaves behind what a run killed a
// minute ago would: a fresh project whose labels name a process that has
// exited. The next Boot must remove it at once, not hours later, and leave
// a fresh project whose process still runs alone.
func TestBootRemovesASandboxWhoseRunDied(t *testing.T) {
	sandboxtest.RequireDocker(t)
	if runtime.GOOS != "linux" {
		t.Skip("a sandbox's owner is read from /proc, which only Linux has")
	}
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	suffix := hex.EncodeToString(b)
	dead, live := "fc-reapdead"+suffix, "fc-reaplive"+suffix
	owner := func(cmd *exec.Cmd) string {
		t.Helper()
		if err := cmd.Start(); err != nil {
			t.Fatalf("start %s: %v", cmd.Path, err)
		}
		o, err := sandbox.OwnerOf(cmd.Process.Pid)
		if err != nil {
			t.Fatalf("OwnerOf: %v", err)
		}
		return o
	}
	running := exec.CommandContext(t.Context(), "sleep", "600")
	liveOwner := owner(running)
	t.Cleanup(func() { _ = running.Process.Kill(); _ = running.Wait() })
	exited := exec.CommandContext(t.Context(), "sleep", "600")
	deadOwner := owner(exited)
	_ = exited.Process.Kill()
	_ = exited.Wait()

	labels := func(project, owner string) []string {
		return []string{
			"--label", "dev.feature-complete.sandbox=" + project,
			"--label", fmt.Sprintf("dev.feature-complete.created=%d", time.Now().Unix()),
			"--label", "dev.feature-complete.max-age=3600",
			"--label", "dev.feature-complete.owner=" + owner,
		}
	}
	deadNet, liveNet := dead+"-run", live+"-run"
	t.Cleanup(func() {
		_ = exec.CommandContext(context.WithoutCancel(t.Context()), "docker", "network", "rm", deadNet, liveNet).Run()
	})
	for _, n := range []struct{ name, project, owner string }{{deadNet, dead, deadOwner}, {liveNet, live, liveOwner}} {
		args := append(append([]string{"network", "create", "--internal"}, labels(n.project, n.owner)...), n.name)
		if out, err := sandboxtest.Docker(t, args...); err != nil {
			t.Fatalf("docker %s: %v: %s", strings.Join(args, " "), err, out)
		}
	}

	log := &sandboxtest.LockedBuffer{}
	opts := sandboxtest.Options(t, ".feature-complete.yml", log)
	opts.Workspace = t.TempDir()
	sb, err := sandbox.Boot(t.Context(), opts)
	if err == nil {
		_ = sb.Close(t.Context())
		t.Fatal("a boot with an empty workspace succeeded")
	}
	exists := func(name string) bool {
		return exec.CommandContext(t.Context(), "docker", "inspect", "--type", "network", name).Run() == nil
	}
	if exists(deadNet) {
		t.Errorf("the network of a run that died, %s, survived the boot:\n%s", deadNet, log)
	}
	if !exists(liveNet) {
		t.Errorf("the boot removed %s, whose run is still going:\n%s", liveNet, log)
	}
}
