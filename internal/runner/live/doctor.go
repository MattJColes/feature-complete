package live

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/deps"
	"github.com/MattJColes/feature-complete/internal/core/redact"
	"github.com/MattJColes/feature-complete/internal/runner/browser"
	"github.com/MattJColes/feature-complete/internal/runner/gateway"
	"github.com/MattJColes/feature-complete/internal/runner/sandbox"
)

// detailMax caps a check's detail and fix, as the doctor report schema does.
const detailMax = 300

// The doctor's check names that are not boot steps.
const (
	checkSandbox = "sandbox"
	checkLogin   = "login"
	checkOutside = "outside calls"
)

// photosDir is where the photos go, inside the output folder.
const photosDir = "photos"

// Doctor boots the head app as a run does, logs each test user in and
// takes one photo of app.base_url per role into out/photos. It reports
// each boot step in order: the steps before a failure pass, the failure
// fails with a fix, and the steps after it are skipped. A failed check is
// a finding, not an error: the error is for trouble doctor itself had.
func (s *Stages) Doctor(ctx context.Context, out string) (rep contract.DoctorReport, err error) {
	rep = contract.DoctorReport{SchemaVersion: contract.DoctorSchemaVersion, Photos: []string{}}
	refused := &refusals{next: s.o.Log}
	st := &Stages{o: s.o}
	st.o.Log = refused
	steps := bootSteps(s.o.Request.Manifest)
	sess, err := st.Boot(ctx)
	if err != nil {
		checks, ok := bootFailure(steps, err, appHosts(refused.hosts(), s.o.RegistryMirrors))
		if !ok {
			return rep, err
		}
		rep.Checks = checks
		return rep, nil
	}
	defer func() {
		if cerr := sess.Close(context.WithoutCancel(ctx)); cerr != nil {
			err = errors.Join(err, fmt.Errorf("close the sandbox: %w", cerr))
		}
	}()
	for _, step := range steps {
		rep.Checks = append(rep.Checks, passed(step, s.o.Request.Manifest))
	}
	ls, ok := sess.(*session)
	if !ok {
		return rep, errors.New("live: doctor needs a live session")
	}
	if gw := ls.sb.Gateway(); gw != nil {
		calls, _, err := gw.Calls(ctx, 0)
		if err != nil {
			return rep, fmt.Errorf("live: read the gateway's log: %w", err)
		}
		rep.Checks = append(rep.Checks, outsideCheck(calls))
	}
	if s.o.Request.Manifest.CLIOnly() {
		return rep, nil
	}
	photos, checks, err := ls.photos(ctx, out)
	if err != nil {
		return rep, err
	}
	rep.Photos = photos
	rep.Checks = append(rep.Checks, checks...)
	return rep, nil
}

// bootSteps names the checks a boot makes, in order: build when the
// manifest has app.build, start, health, each setup command, then login.
func bootSteps(m contract.Manifest) []string {
	var steps []string
	if m.App.Build != "" {
		steps = append(steps, sandbox.StepBuild)
	}
	steps = append(steps, sandbox.StepStart)
	if !m.CLIOnly() {
		steps = append(steps, sandbox.StepHealth)
	}
	for i := range m.Setup {
		steps = append(steps, sandbox.StepSetup(i))
	}
	if m.CLIOnly() {
		return steps
	}
	return append(steps, checkLogin)
}

// passed is a step that passed, or login skipped when there are no users.
func passed(step string, m contract.Manifest) contract.DoctorCheck {
	c := contract.DoctorCheck{Name: step, Status: contract.DoctorPass}
	switch step {
	case sandbox.StepBuild:
		c.Detail = m.App.Build
	case sandbox.StepStart:
		c.Detail = m.App.Start
	case sandbox.StepHealth:
		c.Detail = m.App.Health + " answered"
	case checkLogin:
		roles := roles(m)
		if len(roles) == 0 {
			c.Status, c.Detail = contract.DoctorSkip, "no auth.users to log in"
		} else {
			c.Detail = strings.Join(roles, ", ") + " logged in"
		}
	default:
		c.Detail = setupCommand(m, step)
	}
	c.Detail = clip(c.Detail)
	return c
}

func setupCommand(m contract.Manifest, step string) string {
	for i, cmd := range m.Setup {
		if sandbox.StepSetup(i) == step {
			return cmd
		}
	}
	return ""
}

func roles(m contract.Manifest) []string {
	if m.Auth == nil {
		return nil
	}
	var out []string
	for _, u := range m.Auth.Users {
		out = append(out, u.Role)
	}
	return out
}

// bootFailure turns a boot error into checks: the steps before the failed
// one pass, it fails, and the rest are skipped. A sandbox that could not
// start is one failed sandbox check. ok is false for any other error,
// which is doctor's own trouble.
func bootFailure(steps []string, err error, refused []string) ([]contract.DoctorCheck, bool) {
	var unavailable *sandbox.UnavailableError
	if errors.As(err, &unavailable) {
		checks := []contract.DoctorCheck{{
			Name: checkSandbox, Status: contract.DoctorFail, Detail: clip(unavailable.Error()),
			Fix: "check Docker is running and that fc-runner can reach it; the full log is in runner.log",
		}}
		for _, step := range steps {
			checks = append(checks, contract.DoctorCheck{Name: step, Status: contract.DoctorSkip, Detail: "the sandbox did not start"})
		}
		return checks, true
	}
	var boot *sandbox.BootError
	if !errors.As(err, &boot) {
		return nil, false
	}
	failed := slices.Index(steps, boot.Step)
	if failed < 0 {
		return nil, false
	}
	checks := make([]contract.DoctorCheck, 0, len(steps))
	for i, step := range steps {
		switch {
		case i < failed:
			checks = append(checks, contract.DoctorCheck{Name: step, Status: contract.DoctorPass, Detail: "passed"})
		case i == failed:
			fix := fixFor(step, refused)
			if step != sandbox.StepBuild {
				if add := addFakes(boot.Refused); add != "" {
					fix = add + "; or " + fix
				}
			}
			checks = append(checks, contract.DoctorCheck{
				Name: step, Status: contract.DoctorFail, Detail: clip(failureDetail(boot)), Fix: clip(fix),
			})
		default:
			checks = append(checks, contract.DoctorCheck{Name: step, Status: contract.DoctorSkip, Detail: "not reached"})
		}
	}
	return checks, true
}

// failureDetail is the step's exit code and the last line of its output,
// or its error.
func failureDetail(e *sandbox.BootError) string {
	var parts []string
	if e.ExitCode > 0 {
		parts = append(parts, fmt.Sprintf("exit code %d", e.ExitCode))
	}
	if line := lastLine(e.Output); line != "" {
		parts = append(parts, line)
	} else if e.Err != nil {
		parts = append(parts, e.Err.Error())
	}
	if len(parts) == 0 {
		return "failed"
	}
	return strings.Join(parts, ": ")
}

// fixFor says what to do about a failed step. A build the proxy refused
// names the hosts to add.
func fixFor(step string, refused []string) string {
	switch {
	case step == sandbox.StepBuild && len(refused) > 0:
		return "the build reached " + strings.Join(refused, ", ") +
			", which egress.build does not allow: add it there, or stub the call inside the sandbox"
	case step == sandbox.StepBuild:
		return "fix app.build or the Dockerfile it builds; the full output is in runner.log"
	case step == sandbox.StepStart:
		return "fix app.start or the compose file; the full output is in runner.log"
	case step == sandbox.StepHealth:
		return "check app.health answers 2xx once the app is up, and that app.boot_timeout is long enough"
	case step == checkLogin:
		return "check password_env names a variable set inside the app container, and that setup seeds that user"
	default:
		return "fix " + step + " in the manifest, or the script it runs; the full output is in runner.log"
	}
}

// addFakes says which fake files would answer the hosts the gateway
// refused, or "" when none can be named. A host that is not a DNS name or
// an address is the app's markup, not a name, so it is left out.
func addFakes(hosts []string) string {
	var named, files []string
	for _, h := range hosts {
		if deps.Nameable(h) {
			named = append(named, h)
			files = append(files, deps.FakesDir+"/"+h+".yml")
		}
	}
	if len(named) == 0 {
		return ""
	}
	return "the app called " + strings.Join(named, ", ") + " outside the sandbox and nothing answered: add " +
		strings.Join(files, ", ") + " to answer it"
}

// outsideCheck lists the hosts the app called during boot and who
// answered. It fails when the gateway refused any, naming the fake files
// that would answer them.
func outsideCheck(calls []deps.Call) contract.DoctorCheck {
	c := contract.DoctorCheck{Name: checkOutside, Status: contract.DoctorPass}
	var hosts, refused []string
	answer := map[string]string{}
	for _, call := range calls {
		if call.Scope != gateway.BootScope {
			continue
		}
		h := call.Host
		if !deps.Nameable(h) {
			h = "a host that is not a DNS name"
		}
		if _, seen := answer[h]; !seen {
			hosts = append(hosts, h)
			answer[h] = ""
		}
		switch {
		case call.AnsweredBy == deps.AnsweredFake && answer[h] == "":
			answer[h] = call.FakeFile
		case call.AnsweredBy == deps.AnsweredRefused || call.AnsweredBy == deps.AnsweredHandshakeFailed:
			if !slices.Contains(refused, h) {
				refused = append(refused, h)
			}
		case answer[h] == "":
			// The test provider or a synthesised answer answered: answered,
			// not refused. The gateway spells the provider's answer "provider".
			answer[h] = call.AnsweredBy
		}
	}
	if len(hosts) == 0 {
		c.Detail = "no outside calls during boot"
		return c
	}
	parts := make([]string, 0, len(hosts))
	for _, h := range hosts {
		by := answer[h]
		if by == "" || slices.Contains(refused, h) {
			by = "refused"
		}
		parts = append(parts, h+" ("+by+")")
	}
	c.Detail = clip("boot called " + strings.Join(parts, ", "))
	if len(refused) > 0 {
		c.Status = contract.DoctorFail
		c.Fix = clip(addFakes(refused) + "; refused calls get a 502 at once")
		if addFakes(refused) == "" {
			c.Fix = "the gateway refused a call to a host that is not a DNS name; the full log is in the evidence"
		}
	}
	return c
}

// photos takes one photo of app.base_url per role, or one logged out when
// there are no test users, into out/photos.
func (s *session) photos(ctx context.Context, out string) ([]string, []contract.DoctorCheck, error) {
	dir := filepath.Join(out, photosDir)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, nil, fmt.Errorf("live: %w", err)
	}
	who := roles(s.st.o.Request.Manifest)
	if len(who) == 0 {
		who = []string{""}
	}
	v := s.viewport()
	var photos []string
	var checks []contract.DoctorCheck
	used := map[string]bool{}
	for _, role := range who {
		name := "photo " + role
		file := uniqueName(used, photoName(role))
		if role == "" {
			name = "photo"
		}
		visit, err := s.br.Visit(ctx, s.base+"/", browser.VisitOptions{State: s.states[role], Viewport: v})
		if err == nil && len(visit.Photo) == 0 {
			err = errors.New("the page gave no photo")
		}
		if err != nil {
			checks = append(checks, contract.DoctorCheck{
				Name: name, Status: contract.DoctorFail, Detail: clip(redact.Redact(err.Error(), s.secrets)),
				Fix: "check app.base_url opens in a browser for this role; the full log is in runner.log",
			})
			continue
		}
		rel := photosDir + "/" + file
		if err := os.WriteFile(filepath.Join(out, filepath.FromSlash(rel)), visit.Photo, 0o600); err != nil {
			return nil, nil, fmt.Errorf("live: write %s: %w", rel, err)
		}
		photos = append(photos, rel)
		detail := fmt.Sprintf("%s answered %d", s.base+"/", visit.Status)
		checks = append(checks, contract.DoctorCheck{Name: name, Status: contract.DoctorPass, Detail: clip(detail + ", " + rel)})
	}
	return photos, checks, nil
}

// photoName is the photo file for a role, with anything a file name should
// not hold replaced.
func photoName(role string) string {
	if role == "" {
		return "logged-out.png"
	}
	return unsafeName().ReplaceAllString(role, "_") + ".png"
}

// uniqueName keeps two roles whose sanitised names collide from overwriting
// each other's photo: the second becomes base-2.png, the third base-3.png,
// and a name already ending in a suffix does not collide with them.
func uniqueName(used map[string]bool, file string) string {
	if !used[file] {
		used[file] = true
		return file
	}
	base := strings.TrimSuffix(file, ".png")
	for n := 2; ; n++ {
		candidate := fmt.Sprintf("%s-%d.png", base, n)
		if !used[candidate] {
			used[candidate] = true
			return candidate
		}
	}
}

func unsafeName() *regexp.Regexp { return regexp.MustCompile(`[^A-Za-z0-9_-]`) }

// lastLine is the last non-empty line of out.
func lastLine(out string) string {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

// clip cuts s to the schema's cap.
func clip(s string) string {
	if len(s) <= detailMax {
		return s
	}
	return strings.ToValidUTF8(s[:detailMax-3], "") + "..."
}

// refusals passes log lines through and keeps the hosts the build proxy
// refused, from its "fc-proxy: refused <method> <target>: <why>" lines.
type refusals struct {
	next    io.Writer
	mu      sync.Mutex
	partial []byte
	seen    []string
}

func (r *refusals) Write(p []byte) (int, error) {
	r.mu.Lock()
	r.partial = append(r.partial, p...)
	for {
		i := bytes.IndexByte(r.partial, '\n')
		if i < 0 {
			break
		}
		if host := refusedHost(string(r.partial[:i])); host != "" && !slices.Contains(r.seen, host) {
			r.seen = append(r.seen, host)
		}
		r.partial = r.partial[i+1:]
	}
	r.mu.Unlock()
	if r.next == nil {
		return len(p), nil
	}
	n, err := r.next.Write(p)
	if err != nil {
		return n, fmt.Errorf("live: log: %w", err)
	}
	return n, nil
}

func (r *refusals) hosts() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.seen)
}

// appHosts drops the registry mirrors from the refused hosts. The build
// proxy lets each mirror's host through, so it refuses one only on a port
// other than 80 or 443 or at an address that is not public. Listing the
// mirror in egress.build would not fix either, and the mirror is
// fc-runner's own setting, which the build falls back from, not a host the
// app's build asked for.
func appHosts(refused, mirrors []string) []string {
	var out []string
	for _, h := range refused {
		mirror := slices.ContainsFunc(mirrors, func(m string) bool {
			return sandbox.MirrorHost(m) == sandbox.MirrorHost(h)
		})
		if !mirror {
			out = append(out, h)
		}
	}
	return out
}

// refusedHost is the host in a proxy refusal line, or "".
func refusedHost(line string) string {
	_, rest, ok := strings.Cut(line, "fc-proxy: refused ")
	if !ok {
		return ""
	}
	fields := strings.Fields(rest)
	if len(fields) < 2 {
		return ""
	}
	target := strings.TrimSuffix(fields[1], ":")
	if u, err := url.Parse(target); err == nil && u.Host != "" {
		return u.Hostname()
	}
	if u, err := url.Parse("//" + target); err == nil && u.Host != "" {
		return u.Hostname()
	}
	return ""
}
