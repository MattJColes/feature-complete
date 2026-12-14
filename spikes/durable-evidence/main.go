// Command durable-evidence is a throwaway spike. It checks that a durable Go
// harness (DBOS Transact Go on SQLite) survives SIGKILL mid-run, resumes the
// same workflow ID, records browser evidence with playwright-go, and never
// runs a side-effecting tool twice.
//
// A scripted fake agent stands in for the model. It calls four tools in a
// fixed order inside one criterion attempt (a child workflow):
//
//	screenshot "before"  replay-safe, re-run if interrupted
//	submit_form          NOT replay-safe, intent row first, never re-run
//	screenshot "after"   replay-safe
//	read_count           replay-safe HTTP probe of the app's counter
//
// FC_SPIKE_HANG_AT makes the process print a marker and block at a known
// point, so run.sh can SIGKILL it there. See README.md.
package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/dbos-inc/dbos-transact-golang/dbos"
	// Registers the pure-Go modernc.org/sqlite driver for "sqlite:" URLs.
	_ "github.com/dbos-inc/dbos-transact-golang/dbos/driver/sqlite"
	"github.com/mxschmitt/playwright-go"
)

// ---------------------------------------------------------------------------
// Process-wide state. None of this is durable. It is rebuilt on every boot.

var (
	epoch   string // one ID per process boot, like the spec's sandbox epoch
	outDir  string // absolute path of output/
	hangAt  string // FC_SPIKE_HANG_AT
	ffmpeg  string // path to ffmpeg
	toolLog *os.File
	logMu   sync.Mutex
)

// ---------------------------------------------------------------------------
// Durable types. These are JSON-encoded into the DBOS system database.

type EvidenceItem struct {
	Kind        string `json:"kind"`
	Path        string `json:"path"` // relative to output/
	SHA256      string `json:"sha256"`
	Size        int64  `json:"size"`
	MediaType   string `json:"media_type"`
	CriterionID string `json:"criterion_id"`
	Source      string `json:"source"`
	Tool        string `json:"tool,omitempty"`
	Epoch       string `json:"epoch"`              // process boot that wrote the file
	Verified    *bool  `json:"verified,omitempty"` // set when the manifest re-hashes the file
}

type ToolResult struct {
	Tool     string         `json:"tool"`
	Status   string         `json:"status"` // ok | interrupted
	Epoch    string         `json:"epoch"`
	Note     string         `json:"note,omitempty"`
	Count    *int           `json:"count,omitempty"`
	Evidence []EvidenceItem `json:"evidence,omitempty"`
}

type Intent struct {
	Tool  string            `json:"tool"`
	Args  map[string]string `json:"args"`
	Epoch string            `json:"epoch"`
	At    time.Time         `json:"at"`
}

type CriterionInput struct {
	RunKey      string `json:"run_key"`
	CriterionID string `json:"criterion_id"`
	Attempt     int    `json:"attempt"`
	AppURL      string `json:"app_url"`
}

type CriterionResult struct {
	CriterionID string         `json:"criterion_id"`
	Attempt     int            `json:"attempt"`
	Tools       []ToolResult   `json:"tools"`
	Evidence    []EvidenceItem `json:"evidence"`
	FinalCount  int            `json:"final_count"`
}

type RunInput struct {
	RunKey string `json:"run_key"`
	AppURL string `json:"app_url"`
}

type RunResult struct {
	RunKey   string            `json:"run_key"`
	Criteria []CriterionResult `json:"criteria"`
	Manifest string            `json:"manifest"`
}

// ---------------------------------------------------------------------------
// Workflows.

// runWorkflow is the parent. Its ID is the run key.
func runWorkflow(ctx dbos.Context, in RunInput) (RunResult, error) {
	res := RunResult{RunKey: in.RunKey}
	cin := CriterionInput{RunKey: in.RunKey, CriterionID: "c1", Attempt: 1, AppURL: in.AppURL}
	childID := fmt.Sprintf("%s/c/%d/a/%d", in.RunKey, 1, cin.Attempt)
	h, err := dbos.RunWorkflow(ctx, criterionWorkflow, cin, dbos.WithWorkflowID(childID))
	if err != nil {
		return res, fmt.Errorf("start criterion: %w", err)
	}
	cr, err := h.GetResult()
	if err != nil {
		return res, fmt.Errorf("criterion result: %w", err)
	}
	res.Criteria = append(res.Criteria, cr)

	manifest, err := dbos.RunAsStep(ctx, func(context.Context) (string, error) {
		return writeManifest(in.RunKey, res.Criteria)
	}, dbos.WithStepName("write_evidence_manifest"))
	if err != nil {
		return res, err
	}
	res.Manifest = manifest
	return res, nil
}

// criterionWorkflow is one criterion attempt. The scripted "agent" lives here.
func criterionWorkflow(ctx dbos.Context, in CriterionInput) (CriterionResult, error) {
	res := CriterionResult{CriterionID: in.CriterionID, Attempt: in.Attempt}
	add := func(r ToolResult, err error) error {
		if err != nil {
			return err
		}
		res.Tools = append(res.Tools, r)
		res.Evidence = append(res.Evidence, r.Evidence...)
		if r.Count != nil {
			res.FinalCount = *r.Count
		}
		return nil
	}

	if err := add(screenshotTool(ctx, in, "before")); err != nil {
		return res, err
	}
	if err := add(submitFormTool(ctx, in, "Ada Lovelace")); err != nil {
		return res, err
	}
	if err := add(screenshotTool(ctx, in, "after")); err != nil {
		return res, err
	}
	if err := add(readCountTool(ctx, in)); err != nil {
		return res, err
	}

	ev, err := dbos.RunAsStep(ctx, func(context.Context) ([]EvidenceItem, error) {
		return finaliseBrowser(in)
	}, dbos.WithStepName("finalise_browser_evidence"))
	if err != nil {
		return res, err
	}
	res.Evidence = append(res.Evidence, ev...)
	return res, nil
}

// ---------------------------------------------------------------------------
// Tools. Each tool call is one DBOS step.

// screenshotTool is replay-safe: if the process dies inside it, DBOS simply
// runs the step again on recovery.
func screenshotTool(ctx dbos.Context, in CriterionInput, name string) (ToolResult, error) {
	return dbos.RunAsStep(ctx, func(context.Context) (ToolResult, error) {
		page, err := getPage(in)
		if err != nil {
			return ToolResult{}, err
		}
		if _, err := page.Goto(in.AppURL+"/", playwright.PageGotoOptions{WaitUntil: playwright.WaitUntilStateNetworkidle}); err != nil {
			return ToolResult{}, err
		}
		page.WaitForTimeout(700) // a few video frames of the settled page
		rel := fmt.Sprintf("%s-screenshot-%s.png", in.CriterionID, name)
		if _, err := page.Screenshot(playwright.PageScreenshotOptions{Path: playwright.String(filepath.Join(outDir, rel)), FullPage: playwright.Bool(true)}); err != nil {
			return ToolResult{}, err
		}
		item, err := evidence("screenshot", rel, "image/png", in.CriterionID, "screenshot")
		if err != nil {
			return ToolResult{}, err
		}
		logTool("screenshot", name, "executed")
		maybeHang("screenshot:" + name)
		return ToolResult{Tool: "screenshot", Status: "ok", Epoch: epoch, Note: name, Evidence: []EvidenceItem{item}}, nil
	}, dbos.WithStepName("tool.screenshot."+name))
}

// submitFormTool is NOT replay-safe. It writes a durable intent row first
// (its own step). The execute step compares the intent's epoch with this
// process's epoch. A different epoch means the call started in a process
// that died before the result was recorded, so the tool returns
// "interrupted" and does not submit again. If the execute step had finished,
// DBOS returns its recorded result and the function body never runs.
func submitFormTool(ctx dbos.Context, in CriterionInput, name string) (ToolResult, error) {
	intent, err := dbos.RunAsStep(ctx, func(context.Context) (Intent, error) {
		logTool("submit_form", "intent", "recorded")
		return Intent{Tool: "submit_form", Args: map[string]string{"name": name}, Epoch: epoch, At: time.Now().UTC()}, nil
	}, dbos.WithStepName("tool.submit_form.intent"))
	if err != nil {
		return ToolResult{}, err
	}

	return dbos.RunAsStep(ctx, func(context.Context) (ToolResult, error) {
		if intent.Epoch != epoch {
			note := fmt.Sprintf("intent recorded in epoch %s has no result; not re-run in epoch %s", intent.Epoch, epoch)
			logTool("submit_form", "execute", "interrupted: "+note)
			return ToolResult{Tool: "submit_form", Status: "interrupted", Epoch: epoch, Note: note}, nil
		}
		page, err := getPage(in)
		if err != nil {
			return ToolResult{}, err
		}
		if _, err := page.Goto(in.AppURL+"/", playwright.PageGotoOptions{WaitUntil: playwright.WaitUntilStateNetworkidle}); err != nil {
			return ToolResult{}, err
		}
		if err := page.Locator("#name").Fill(intent.Args["name"]); err != nil {
			return ToolResult{}, err
		}
		if err := page.Locator("#submit").Click(); err != nil {
			return ToolResult{}, err
		}
		if err := page.Locator("#result[data-done=yes]").WaitFor(); err != nil {
			return ToolResult{}, err
		}
		page.WaitForTimeout(500)
		rel := fmt.Sprintf("%s-screenshot-submitted.png", in.CriterionID)
		if _, err := page.Screenshot(playwright.PageScreenshotOptions{Path: playwright.String(filepath.Join(outDir, rel))}); err != nil {
			return ToolResult{}, err
		}
		item, err := evidence("screenshot", rel, "image/png", in.CriterionID, "submit_form")
		if err != nil {
			return ToolResult{}, err
		}
		logTool("submit_form", "execute", "executed (POST sent)")
		// The POST has reached the app. Dying here is the worst case: the side
		// effect happened but its result was never recorded.
		maybeHang("submit_form")
		return ToolResult{Tool: "submit_form", Status: "ok", Epoch: epoch, Evidence: []EvidenceItem{item}}, nil
	}, dbos.WithStepName("tool.submit_form"))
}

// readCountTool is a replay-safe HTTP probe of the app's submission counter.
func readCountTool(ctx dbos.Context, in CriterionInput) (ToolResult, error) {
	return dbos.RunAsStep(ctx, func(context.Context) (ToolResult, error) {
		client := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{Proxy: nil}}
		resp, err := client.Get(in.AppURL + "/api/count")
		if err != nil {
			return ToolResult{}, err
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			return ToolResult{}, err
		}
		var parsed struct {
			Count int `json:"count"`
		}
		if err := json.Unmarshal(body, &parsed); err != nil {
			return ToolResult{}, fmt.Errorf("parse count: %w", err)
		}
		rel := fmt.Sprintf("%s-app-count.json", in.CriterionID)
		if err := os.WriteFile(filepath.Join(outDir, rel), body, 0o644); err != nil {
			return ToolResult{}, err
		}
		item, err := evidence("http_response", rel, "application/json", in.CriterionID, "read_count")
		if err != nil {
			return ToolResult{}, err
		}
		logTool("read_count", "GET /api/count", fmt.Sprintf("executed count=%d", parsed.Count))
		maybeHang("read_count")
		c := parsed.Count
		return ToolResult{Tool: "read_count", Status: "ok", Epoch: epoch, Count: &c, Evidence: []EvidenceItem{item}}, nil
	}, dbos.WithStepName("tool.read_count"))
}

// ---------------------------------------------------------------------------
// Browser session. Process-local and lazily created, one context per
// criterion attempt per process boot.

type session struct {
	pw      *playwright.Playwright
	browser playwright.Browser
	bctx    playwright.BrowserContext
	page    playwright.Page
	rawDir  string
	harPath string
}

var (
	sessMu sync.Mutex
	sess   *session
)

func getPage(in CriterionInput) (playwright.Page, error) {
	sessMu.Lock()
	defer sessMu.Unlock()
	if sess != nil {
		return sess.page, nil
	}
	s := &session{rawDir: filepath.Join(outDir, "raw", epoch)}
	if err := os.MkdirAll(s.rawDir, 0o755); err != nil {
		return nil, err
	}
	// A .zip path makes "attach" pack the HAR and its bodies into one file.
	// A .har path with "attach" leaves the bodies as loose sidecar files.
	s.harPath = filepath.Join(s.rawDir, "network.har.zip")
	var err error
	if s.pw, err = playwright.Run(&playwright.RunOptions{Verbose: false}); err != nil {
		return nil, fmt.Errorf("playwright run: %w", err)
	}
	s.browser, err = s.pw.Chromium.Launch(playwright.BrowserTypeLaunchOptions{
		Headless: playwright.Bool(true),
		// The browser must never use a proxy: it talks only to the sandbox.
		Args: []string{"--no-proxy-server"},
	})
	if err != nil {
		return nil, fmt.Errorf("launch chromium: %w", err)
	}
	size := &playwright.Size{Width: 1280, Height: 720}
	s.bctx, err = s.browser.NewContext(playwright.BrowserNewContextOptions{
		Viewport:         size,
		RecordVideo:      &playwright.RecordVideo{Dir: playwright.String(s.rawDir), Size: size},
		RecordHarPath:    playwright.String(s.harPath),
		RecordHarContent: playwright.HarContentPolicyAttach,
		RecordHarMode:    playwright.HarModeFull,
		ServiceWorkers:   playwright.ServiceWorkerPolicyBlock,
	})
	if err != nil {
		return nil, fmt.Errorf("new context: %w", err)
	}
	// Target lock (0005): abort any request whose origin is not the app's.
	allowed, err := url.Parse(in.AppURL)
	if err != nil {
		return nil, err
	}
	if err := s.bctx.Route("**", func(r playwright.Route) {
		u, perr := url.Parse(r.Request().URL())
		if perr != nil || u.Scheme != allowed.Scheme || u.Host != allowed.Host {
			logTool("target_lock", r.Request().URL(), "aborted")
			_ = r.Abort("blockedbyclient")
			return
		}
		_ = r.Continue()
	}); err != nil {
		return nil, err
	}
	if err := s.bctx.Tracing().Start(playwright.TracingStartOptions{
		Screenshots: playwright.Bool(true), Snapshots: playwright.Bool(true), Sources: playwright.Bool(true),
		Title: playwright.String(in.RunKey + " " + in.CriterionID + " epoch " + epoch),
	}); err != nil {
		return nil, err
	}
	if s.page, err = s.bctx.NewPage(); err != nil {
		return nil, err
	}
	sess = s
	logTool("browser", "context", "started "+s.browser.BrowserType().Name()+" "+s.browser.Version()+" (video, HAR, trace on)")
	return s.page, nil
}

// finaliseBrowser stops the trace, closes the context (which writes the
// video and the HAR), transcodes the video and returns the evidence items.
func finaliseBrowser(in CriterionInput) ([]EvidenceItem, error) {
	sessMu.Lock()
	s := sess
	sess = nil
	sessMu.Unlock()
	if s == nil {
		logTool("browser", "finalise", "no browser session in this epoch; nothing to save")
		return nil, nil
	}
	id := in.CriterionID
	var items []EvidenceItem

	traceRel := id + "-trace.zip"
	if err := s.bctx.Tracing().Stop(filepath.Join(outDir, traceRel)); err != nil {
		return nil, fmt.Errorf("stop trace: %w", err)
	}
	video := s.page.Video()
	if err := s.page.Close(); err != nil {
		return nil, err
	}
	webm := filepath.Join(s.rawDir, id+".webm")
	if err := video.SaveAs(webm); err != nil {
		return nil, fmt.Errorf("video save as: %w", err)
	}
	if err := s.bctx.Close(); err != nil {
		return nil, fmt.Errorf("close context: %w", err)
	}
	_ = s.browser.Close()
	_ = s.pw.Stop()

	harRel := id + "-network.har.zip"
	if err := copyFile(s.harPath, filepath.Join(outDir, harRel)); err != nil {
		return nil, fmt.Errorf("copy har: %w", err)
	}

	mp4Rel := id + "-video.mp4"
	if err := run(ffmpeg, "-hide_banner", "-loglevel", "error", "-y", "-i", webm,
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-movflags", "+faststart", filepath.Join(outDir, mp4Rel)); err != nil {
		return nil, fmt.Errorf("mp4: %w", err)
	}
	gifRel := id + "-preview.gif"
	if err := makeGIF(webm, filepath.Join(outDir, gifRel), filepath.Join(s.rawDir, "palette.png")); err != nil {
		return nil, fmt.Errorf("gif: %w", err)
	}

	for _, e := range []struct{ kind, rel, mt string }{
		{"trace", traceRel, "application/zip"},
		{"har", harRel, "application/zip"},
		{"video", mp4Rel, "video/mp4"},
		{"video_preview", gifRel, "image/gif"},
	} {
		item, err := evidence(e.kind, e.rel, e.mt, id, "browser")
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	logTool("browser", "finalise", fmt.Sprintf("saved %d evidence files", len(items)))
	return items, nil
}

const gifCap = 5 * 1024 * 1024

// makeGIF does a two-pass palette GIF at 10 fps and 640 px wide, then steps
// the width down until the file is under the 5 MB cap.
func makeGIF(in, out, palette string) error {
	for _, w := range []int{640, 480, 320} {
		filters := fmt.Sprintf("fps=10,scale=%d:-1:flags=lanczos", w)
		if err := run(ffmpeg, "-hide_banner", "-loglevel", "error", "-y", "-i", in,
			"-vf", filters+",palettegen", palette); err != nil {
			return err
		}
		if err := run(ffmpeg, "-hide_banner", "-loglevel", "error", "-y", "-i", in, "-i", palette,
			"-lavfi", filters+"[x];[x][1:v]paletteuse", out); err != nil {
			return err
		}
		st, err := os.Stat(out)
		if err != nil {
			return err
		}
		if st.Size() < gifCap {
			return nil
		}
	}
	return errors.New("GIF over 5 MB even at 320 px")
}

// ---------------------------------------------------------------------------
// Evidence manifest.

func writeManifest(runKey string, criteria []CriterionResult) (string, error) {
	var items []EvidenceItem
	for _, c := range criteria {
		for _, it := range c.Evidence {
			sum, size, err := hashFile(filepath.Join(outDir, it.Path))
			ok := err == nil && sum == it.SHA256 && size == it.Size
			it.Verified = &ok
			items = append(items, it)
		}
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].Path < items[j].Path })
	doc := map[string]any{
		"run_key":      runKey,
		"generated_by": "spikes/durable-evidence",
		"items":        items,
		"criteria":     criteria,
	}
	b, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return "", err
	}
	path := filepath.Join(outDir, "evidence.json")
	if err := os.WriteFile(path, append(b, '\n'), 0o644); err != nil {
		return "", err
	}
	logTool("manifest", "evidence.json", fmt.Sprintf("written with %d items", len(items)))
	return "evidence.json", nil
}

func evidence(kind, rel, mediaType, criterionID, tool string) (EvidenceItem, error) {
	sum, size, err := hashFile(filepath.Join(outDir, rel))
	if err != nil {
		return EvidenceItem{}, err
	}
	return EvidenceItem{Kind: kind, Path: rel, SHA256: sum, Size: size, MediaType: mediaType,
		CriterionID: criterionID, Source: "tool", Tool: tool, Epoch: epoch}, nil
}

// ---------------------------------------------------------------------------
// Helpers.

func hashFile(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

func copyFile(src, dst string) error {
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, b, 0o644)
}

func run(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s: %w: %s", name, err, strings.TrimSpace(string(out)))
	}
	return nil
}

// logTool appends one line per tool body execution to output/tool-calls.jsonl.
// It sits outside DBOS on purpose: it shows what really ran in each epoch.
func logTool(tool, what, action string) {
	logMu.Lock()
	defer logMu.Unlock()
	b, _ := json.Marshal(map[string]string{
		"at": time.Now().UTC().Format(time.RFC3339Nano), "epoch": epoch, "tool": tool, "what": what, "action": action,
	})
	_, _ = toolLog.Write(append(b, '\n'))
	_ = toolLog.Sync()
}

func maybeHang(point string) {
	if hangAt != point {
		return
	}
	fmt.Printf("FC_SPIKE_HANG point=%s epoch=%s\n", point, epoch)
	_ = os.Stdout.Sync()
	select {} // wait here for SIGKILL
}

func newEpoch() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// ---------------------------------------------------------------------------

func main() {
	var (
		dbPath     = flag.String("db", "output/state/fc-spike.db", "SQLite system database file")
		out        = flag.String("out", "output", "evidence output directory")
		runKey     = flag.String("run-key", "", "run key, used as the workflow ID")
		appURL     = flag.String("app-url", "", "base URL of the sample app")
		appVersion = flag.String("app-version", "spike+contract.1", "DBOS ApplicationVersion")
		waitOnly   = flag.Bool("wait-only", false, "do not call RunWorkflow; rely on Launch recovery and wait on RetrieveWorkflow")
	)
	flag.Parse()
	if *runKey == "" || *appURL == "" {
		fmt.Fprintln(os.Stderr, "need -run-key and -app-url")
		os.Exit(2)
	}
	boot := time.Now()
	epoch = newEpoch()
	hangAt = os.Getenv("FC_SPIKE_HANG_AT")
	ffmpeg = os.Getenv("FC_SPIKE_FFMPEG")
	if ffmpeg == "" {
		ffmpeg = "/usr/bin/ffmpeg"
	}
	var err error
	if outDir, err = filepath.Abs(*out); err != nil {
		fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(*dbPath), 0o755); err != nil {
		fatal(err)
	}
	if toolLog, err = os.OpenFile(filepath.Join(outDir, "tool-calls.jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err != nil {
		fatal(err)
	}
	fmt.Printf("FC_SPIKE_BOOT epoch=%s run_key=%s hang_at=%q wait_only=%v\n", epoch, *runKey, hangAt, *waitOnly)

	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	ctx, err := dbos.NewContext(context.Background(), dbos.Config{
		AppName:            "fc-spike",
		DatabaseURL:        "sqlite:" + *dbPath,
		ApplicationVersion: *appVersion,
		Logger:             logger,
	})
	if err != nil {
		fatal(err)
	}
	dbos.RegisterWorkflow(ctx, criterionWorkflow, dbos.WithMaxRecoveryAttempts(5), dbos.WithWorkflowName("criterion_attempt"))
	dbos.RegisterWorkflow(ctx, runWorkflow, dbos.WithMaxRecoveryAttempts(5), dbos.WithWorkflowName("run"))

	if err := dbos.Launch(ctx); err != nil {
		fatal(err)
	}
	launched := time.Now()

	var h dbos.WorkflowHandle[RunResult]
	if *waitOnly {
		h, err = dbos.RetrieveWorkflow[RunResult](ctx, *runKey)
	} else {
		h, err = dbos.RunWorkflow(ctx, runWorkflow, RunInput{RunKey: *runKey, AppURL: *appURL}, dbos.WithWorkflowID(*runKey))
	}
	if err != nil {
		fatal(err)
	}
	res, err := h.GetResult()
	if err != nil {
		fatal(err)
	}
	done := time.Now()

	summary := map[string]any{
		"epoch":         epoch,
		"workflow_id":   h.GetWorkflowID(),
		"wait_only":     *waitOnly,
		"launch_ms":     launched.Sub(boot).Milliseconds(),
		"boot_to_done":  done.Sub(boot).Milliseconds(),
		"final_count":   res.Criteria[0].FinalCount,
		"tool_statuses": toolStatuses(res),
	}
	for _, id := range []string{*runKey, *runKey + "/c/1/a/1"} {
		rh, err := dbos.RetrieveWorkflow[any](ctx, id)
		if err != nil {
			fatal(err)
		}
		st, err := rh.GetStatus()
		if err != nil {
			fatal(err)
		}
		summary["status:"+id] = fmt.Sprintf("%s attempts=%d executor=%s version=%s", st.Status, st.Attempts, st.ExecutorID, st.ApplicationVersion)
	}
	b, _ := json.Marshal(summary)
	fmt.Printf("FC_SPIKE_DONE %s\n", b)
	_ = dbos.Shutdown(ctx, 5*time.Second)
}

func toolStatuses(r RunResult) []string {
	var s []string
	for _, c := range r.Criteria {
		for _, t := range c.Tools {
			s = append(s, t.Tool+"="+t.Status+"@"+t.Epoch)
		}
	}
	return s
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "fatal:", err)
	os.Exit(1)
}
