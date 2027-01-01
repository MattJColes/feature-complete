package sandbox

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/MattJColes/feature-complete/internal/core/buildinfo"
)

// DefaultBrowserImage is the Playwright image the browser server is built
// on. It lives in buildinfo so fcx doctor can check for it too.
const DefaultBrowserImage = buildinfo.BrowserImage

// browserPort is the port `playwright run-server` listens on.
const browserPort = "3000"

// browserUser is pwuser in the Playwright image.
const browserUser = "1001:1001"

// browserPolicyPath is where Chrome for Testing reads managed policy. The
// headless shell reads none, so the runner always asks for the full
// chromium channel.
const browserPolicyPath = "/etc/opt/chrome_for_testing/policies/managed/fc.json"

// BrowserLimits are the browser container's limits: defaults to tune, not
// measured caps. Chromium needs more threads and shared memory than an app.
func BrowserLimits() Limits { return Limits{Memory: "2g", CPUs: 2, PIDs: 1024} }

// BrowserOptions configure the browser server.
type BrowserOptions struct {
	Headed bool
	// DriverDir is playwright-go's driver directory; its package/ folder
	// holds the cli.js that serves the browser.
	DriverDir string
	// Image is the Playwright base image. Empty means DefaultBrowserImage.
	Image string
	// Hosts are the target lock's host names. Single-label ones such as
	// app join Chrome's HSTS bypass list, since app, dev and page are
	// preloaded top-level domains that Chrome would otherwise upgrade to
	// HTTPS.
	Hosts []string
}

// StartBrowser starts a Playwright server on the run network and returns its
// WebSocket endpoint. The container is hardened like the app's, created and
// inspected before it starts, and its endpoint path is a random token so the
// app on the same network cannot drive it. Close removes it.
func (s *Sandbox) StartBrowser(ctx context.Context, opts BrowserOptions) (string, error) {
	if s.docker == nil || s.frozen == "" {
		return "", errors.New("start the browser: the sandbox is not booted")
	}
	if s.browser != "" {
		return "", errors.New("start the browser: it is already running")
	}
	if opts.Image == "" {
		opts.Image = DefaultBrowserImage
	}
	dir := filepath.Join(s.stateDir, "browser")
	if err := browserContext(dir, opts.DriverDir, opts.Image, opts.Hosts, opts.Headed); err != nil {
		return "", err
	}
	image := s.project + "-browser"
	if _, err := s.docker.output(ctx, append(append([]string{"build", "-q"}, s.labels()...), "-t", image, dir)...); err != nil {
		return "", fmt.Errorf("build the browser image: %w", err)
	}
	s.browserImage = image
	token, err := randomToken()
	if err != nil {
		return "", err
	}
	name := s.project + "-browser"
	limits := BrowserLimits()
	args := []string{
		"create", "--name", name,
		"--network", s.RunNetwork(), "--init",
		// The browser user must own its home: Chrome keeps its profile
		// and crash folder there, and a root-owned tmpfs makes the crash
		// handler exit and close the browser on some hosts.
		"--read-only", "--tmpfs", "/tmp", "--tmpfs", "/home/pwuser:uid=1001,gid=1001,mode=0700",
		"--cap-drop", "ALL", "--security-opt", "no-new-privileges:true",
		"--user", browserUser, "--shm-size", "1g",
		"--memory", limits.Memory, "--memory-swap", limits.Memory,
		"--cpus", fmt.Sprint(limits.CPUs), "--pids-limit", fmt.Sprint(limits.PIDs),
	}
	if s.runtime != "" {
		args = append(args, "--runtime", s.runtime)
	}
	args = append(args, s.labels()...)
	args = append(args, image, "--path", "/"+token)
	if _, err := s.docker.output(ctx, args...); err != nil {
		return "", fmt.Errorf("create the browser container: %w", err)
	}
	s.browser = name
	raw, err := s.docker.output(ctx, "inspect", name)
	if err != nil {
		return "", fmt.Errorf("inspect the browser container: %w", err)
	}
	if problems := checkContainer([]byte(raw), s.RunNetwork(), limits); len(problems) > 0 {
		return "", fmt.Errorf("the browser container is not hardened: %s", strings.Join(problems, "; "))
	}
	if _, err := s.docker.output(ctx, "start", name); err != nil {
		return "", fmt.Errorf("start the browser container: %w", err)
	}
	ip, err := s.docker.output(ctx, "inspect", "--format", "{{(index .NetworkSettings.Networks \""+s.RunNetwork()+"\").IPAddress}}", name)
	if err != nil {
		return "", fmt.Errorf("find the browser's address: %w", err)
	}
	addr, err := runNetworkAddr(ip, browserPort)
	if err != nil {
		return "", fmt.Errorf("find the browser's address: %w", err)
	}
	if err := waitListening(ctx, addr, 60*time.Second); err != nil {
		return "", fmt.Errorf("the browser server did not start: %w", err)
	}
	return "ws://" + addr + "/" + token, nil
}

// stopBrowser removes the browser container and its image.
func (s *Sandbox) stopBrowser(ctx context.Context) error {
	var errs []error
	if s.browser != "" {
		if _, err := s.docker.output(ctx, "rm", "-f", s.browser); err != nil {
			errs = append(errs, err)
		} else {
			s.browser = ""
		}
	}
	if s.browserImage != "" {
		if _, err := s.docker.output(ctx, "image", "rm", "-f", s.browserImage); err != nil {
			errs = append(errs, err)
		} else {
			s.browserImage = ""
		}
	}
	return errors.Join(errs...)
}

// Only the headed image needs package access for x11vnc. The headless
// image builds offline once the base image and driver are available.
func browserContext(dir, driverDir, image string, hosts []string, headed bool) error {
	pkg := filepath.Join(driverDir, "package")
	raw, err := os.ReadFile(filepath.Join(pkg, "package.json")) //nolint:gosec // the runner's own driver directory
	if err != nil {
		return fmt.Errorf("read the Playwright driver version: %w", err)
	}
	var meta struct{ Version string }
	if err := json.Unmarshal(raw, &meta); err != nil || meta.Version == "" {
		return fmt.Errorf("read the Playwright driver version from %s: %w", pkg, err)
	}
	tag := image
	if i := strings.LastIndex(tag, "/"); i >= 0 {
		tag = tag[i+1:]
	}
	if !strings.Contains(tag, ":v"+meta.Version+"-") {
		return fmt.Errorf("browser image %s does not match Playwright driver %s", image, meta.Version)
	}
	if err := copyTree(pkg, filepath.Join(dir, "package")); err != nil {
		return fmt.Errorf("copy the Playwright driver: %w", err)
	}
	policy, err := browserPolicy(hosts)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "fc.json"), policy, 0o644); err != nil { //nolint:gosec // read by the browser user in the image
		return fmt.Errorf("write the browser policy: %w", err)
	}
	display, entry := "", ""
	if headed {
		display = "USER root\nRUN apt-get update && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends x11vnc=0.9.16-10 && rm -rf /var/lib/apt/lists/*\nENV DISPLAY=:99\n"
		entry = `"xvfb-run","--server-num=99","--auth-file","/tmp/drive.xauth","--server-args=-screen 0 1440x1000x24 -nolisten tcp",`
	}
	dockerfile := fmt.Sprintf(`FROM %s
%sCOPY package /opt/fc-playwright
COPY fc.json %s
USER pwuser
ENTRYPOINT [%s"node", "/opt/fc-playwright/cli.js", "run-server", "--port", "%s", "--host", "0.0.0.0"]
`, image, display, browserPolicyPath, entry, browserPort)
	if err := os.WriteFile(filepath.Join(dir, "Dockerfile"), []byte(dockerfile), 0o600); err != nil {
		return fmt.Errorf("write the browser Dockerfile: %w", err)
	}
	return nil
}

// browserPolicy is Chrome's managed policy for the sandbox browser: no
// proxy, whatever the host sets, and HTTP allowed for single-label hosts on
// Chrome's HSTS preload list.
func browserPolicy(hosts []string) ([]byte, error) {
	bypass := []string{}
	for _, h := range hosts {
		if h != "" && !strings.Contains(h, ".") {
			bypass = append(bypass, h)
		}
	}
	raw, err := json.Marshal(map[string]any{
		"HSTSPolicyBypassList": bypass,
		"ProxyMode":            "direct",
	})
	if err != nil {
		return nil, fmt.Errorf("browser policy: %w", err)
	}
	return raw, nil
}

// copyTree copies regular files and folders from src to dst. Symlinks and
// other special files are skipped.
func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error { //nolint:wrapcheck // walk errors carry the path
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err //nolint:wrapcheck // cannot happen inside the walk
		}
		target := filepath.Join(dst, rel)
		switch {
		case d.IsDir():
			return os.MkdirAll(target, 0o755) //nolint:gosec,wrapcheck // a build context folder
		case d.Type().IsRegular():
			return copyFile(path, target)
		default:
			return nil
		}
	})
}

func copyFile(src, dst string) error {
	in, err := os.Open(src) //nolint:gosec // a file inside the runner's own driver directory
	if err != nil {
		return err //nolint:wrapcheck // os errors name the path
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644) //nolint:gosec // a build context file
	if err != nil {
		return err //nolint:wrapcheck // os errors name the path
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err //nolint:wrapcheck // os errors name the path
	}
	return out.Close() //nolint:wrapcheck // os errors name the path
}

func randomToken() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("random endpoint token: %w", err)
	}
	return hex.EncodeToString(b), nil
}

// waitListening dials addr until it accepts a connection or timeout passes.
func waitListening(ctx context.Context, addr string, timeout time.Duration) error {
	var d net.Dialer
	return waitListeningWithDial(ctx, addr, timeout, d.DialContext)
}

func waitListeningWithDial(ctx context.Context, addr string, timeout time.Duration, dial func(context.Context, string, string) (net.Conn, error)) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	for {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("%s: %w", addr, err)
		}
		// Leave time for another probe if a dial stalls. One second is a default to tune.
		attempt, stop := context.WithTimeout(ctx, time.Second)
		conn, err := dial(attempt, "tcp", addr)
		stop()
		if err == nil {
			return conn.Close() //nolint:wrapcheck // closing a probe connection
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("%s: %w", addr, err)
		case <-time.After(200 * time.Millisecond):
		}
	}
}

// RelayViewer connects a single viewer over stdio. Only the browser and
// relay share this loopback interface. Docker publishes no ports.
func (s *Sandbox) RelayViewer(ctx context.Context, in io.Reader, out io.Writer) error {
	if s.browser == "" {
		return errors.New("no sandbox browser")
	}
	if _, err := s.docker.output(ctx, "exec", s.browser, "x11vnc", "-display", ":99", "-auth", "/tmp/drive.xauth", "-localhost", "-no6", "-rfbport", "5900", "-nopw", "-nosel", "-once", "-bg", "-o", "/tmp/vnc.log"); err != nil {
		return fmt.Errorf("start VNC: %w", err)
	}
	args := []string{"run", "--rm", "-i", "--network", "container:" + s.browser, "--read-only", "--user", browserUser, "--cap-drop", "ALL", "--security-opt", "no-new-privileges:true", "--memory", "128m", "--cpus", "1", "--pids-limit", "64"}
	if s.runtime != "" {
		args = append(args, "--runtime", s.runtime)
	}
	args = append(args, s.labels()...)
	args = append(args, "--entrypoint", "node", s.browserImage, "-e", `const v=require("net").connect(5900,"127.0.0.1");process.stdin.pipe(v).pipe(process.stdout);v.on("close",()=>process.stdin.destroy())`)
	cmd := exec.CommandContext(ctx, s.docker.bin, args...) //nolint:gosec // fixed relay command in the sandbox image
	cmd.Env, cmd.Dir = s.docker.env, s.docker.dir
	cmd.Stdin, cmd.Stdout, cmd.Stderr = in, out, s.docker.log
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("relay VNC: %w", err)
	}
	return nil
}
