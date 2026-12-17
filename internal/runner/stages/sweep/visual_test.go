package sweep_test

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/runner/browser"
	"github.com/MattJColes/feature-complete/internal/runner/capture"
	"github.com/MattJColes/feature-complete/internal/runner/stages/sweep"
)

func desktop() contract.Viewport { return contract.Viewport{Name: "desktop", Width: 1280, Height: 800} }
func mobile() contract.Viewport  { return contract.Viewport{Name: "mobile", Width: 390, Height: 844} }

// picture is a w x h white image with the given pixels set.
func picture(w, h int, set map[image.Point]color.Color) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, color.White)
		}
	}
	for p, c := range set {
		img.Set(p.X, p.Y, c)
	}
	return img
}

func pngOf(t *testing.T, img image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestPixelDiff(t *testing.T) {
	red := color.RGBA{R: 255, A: 255}
	near := color.RGBA{R: 250, G: 250, B: 250, A: 255}
	for _, c := range []struct {
		name       string
		base, head image.Image
		want       float64
	}{
		{"identical", picture(10, 10, nil), picture(10, 10, nil), 0},
		{"one pixel of a hundred", picture(10, 10, nil), picture(10, 10, map[image.Point]color.Color{{3, 4}: red}), 0.01},
		{"noise under the tolerance", picture(10, 10, nil), picture(10, 10, map[image.Point]color.Color{{3, 4}: near}), 0},
		{"at the tolerance", picture(10, 10, nil), picture(10, 10, map[image.Point]color.Color{{3, 4}: color.Gray{Y: 255 - 16}}), 0},
		{"just over the tolerance", picture(10, 10, nil), picture(10, 10, map[image.Point]color.Color{{3, 4}: color.Gray{Y: 255 - 17}}), 0.01},
		{"a light grey", picture(10, 10, nil), picture(10, 10, map[image.Point]color.Color{{3, 4}: color.Gray{Y: 200}}), 0.01},
		{"a taller head", picture(10, 10, nil), picture(10, 12, nil), 20.0 / 120},
		{"a wider base", picture(12, 10, nil), picture(10, 10, nil), 20.0 / 120},
	} {
		t.Run(c.name, func(t *testing.T) {
			ratio, diff := sweep.PixelDiff(c.base, c.head)
			if ratio != c.want {
				t.Errorf("ratio = %v, want %v", ratio, c.want)
			}
			bu, hu := c.base.Bounds(), c.head.Bounds()
			if b := diff.Bounds(); b.Dx() != max(bu.Dx(), hu.Dx()) || b.Dy() != max(bu.Dy(), hu.Dy()) {
				t.Errorf("the diff covers both images, got %v", b)
			}
		})
	}
	dark := map[image.Point]color.Color{{5, 5}: color.Black}
	_, diff := sweep.PixelDiff(picture(10, 10, dark), picture(10, 10, map[image.Point]color.Color{{3, 4}: color.Black, {5, 5}: color.Black}))
	if got := color.RGBAModel.Convert(diff.At(3, 4)).(color.RGBA); got.R != 255 || got.G != 0 || got.B != 0 {
		t.Errorf("a changed pixel is red in the diff, got %v", got)
	}
	for _, p := range []image.Point{{0, 0}, {5, 5}} {
		if got := color.RGBAModel.Convert(diff.At(p.X, p.Y)).(color.RGBA); got.R != got.G || got.R < 200 {
			t.Errorf("an unchanged pixel is a pale grey of the head, got %v at %v", got, p)
		}
	}
}

func TestThePhotoCacheIsPerRepoAndKey(t *testing.T) {
	root := t.TempDir()
	c, err := sweep.NewPhotoCache(root, "github.com/acme/app")
	if err != nil {
		t.Fatal(err)
	}
	photo := pngOf(t, picture(4, 4, nil))
	key := sweep.PhotoKey{BaseCommit: "abc123", Path: "/", Viewport: desktop(), ManifestHash: "m1"}
	if _, ok := c.Get(key); ok {
		t.Fatal("an empty cache has nothing")
	}
	if err := c.Put(key, photo); err != nil {
		t.Fatal(err)
	}
	if got, ok := c.Get(key); !ok || !bytes.Equal(got, photo) {
		t.Errorf("Get after Put = %d bytes, %v", len(got), ok)
	}
	for _, other := range []sweep.PhotoKey{
		{BaseCommit: "abc124", Path: "/", Viewport: desktop(), ManifestHash: "m1"},
		{BaseCommit: "abc123", Path: "/reports", Viewport: desktop(), ManifestHash: "m1"},
		{BaseCommit: "abc123", Path: "/", Viewport: mobile(), ManifestHash: "m1"},
		{BaseCommit: "abc123", Path: "/", Viewport: contract.Viewport{Name: "desktop", Width: 1280, Height: 720}, ManifestHash: "m1"},
		{BaseCommit: "abc123", Path: "/", Viewport: desktop(), ManifestHash: "m2"},
	} {
		if _, ok := c.Get(other); ok {
			t.Errorf("%+v must miss", other)
		}
	}
	elsewhere, err := sweep.NewPhotoCache(root, "github.com/acme/other")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := elsewhere.Get(key); ok {
		t.Error("a photo is never shared across repos")
	}

	// A broken file is a miss, so it is taken again.
	matches, _ := filepath.Glob(filepath.Join(root, "*", "*.png"))
	if len(matches) != 1 {
		t.Fatalf("cache files = %v", matches)
	}
	if err := os.WriteFile(matches[0], []byte("not a png"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok := c.Get(key); ok {
		t.Error("a file that is not a PNG must miss")
	}
}

// fakeBase is a base build that counts its boots and visits.
type fakeBase struct {
	mu     sync.Mutex
	boots  int
	closed int
	visits []string
	photos map[string][]byte // by "path viewport"
	err    error
}

func (f *fakeBase) Boot(context.Context) (sweep.BaseSession, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.boots++
	return sweep.BaseSession{Browser: f, BaseURL: "http://base:8080", Close: func(context.Context) error {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.closed++
		return nil
	}}, nil
}

func (f *fakeBase) Visit(_ context.Context, url string, opts browser.VisitOptions) (browser.Visit, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return browser.Visit{}, f.err
	}
	p := strings.TrimPrefix(url, "http://base:8080")
	f.visits = append(f.visits, p)
	for key, photo := range f.photos {
		if key == p+" "+viewportName(opts.Viewport) {
			return browser.Visit{URL: url, Status: 200, Photo: photo}, nil
		}
	}
	return browser.Visit{}, errors.New("no photo for " + url)
}

func viewportName(v browser.Viewport) string {
	if v.Width == mobile().Width {
		return "mobile"
	}
	return "desktop"
}

func TestVisualBootsBaseOnceAndThenUsesTheCache(t *testing.T) {
	plain, changed := picture(40, 30, nil), picture(40, 30, nil)
	for y := range 10 {
		for x := range 40 {
			changed.Set(x, y, color.Black)
		}
	}
	base := &fakeBase{photos: map[string][]byte{
		"/ desktop": pngOf(t, plain), "/ mobile": pngOf(t, plain),
		"/reports desktop": pngOf(t, plain), "/reports mobile": pngOf(t, plain),
	}}
	shots := []sweep.Shot{
		{Path: "/", Viewport: desktop(), PNG: pngOf(t, changed)},
		{Path: "/", Viewport: mobile(), PNG: pngOf(t, plain)},
		{Path: "/reports", Viewport: desktop(), PNG: pngOf(t, plain)},
		{Path: "/reports", Viewport: mobile(), PNG: pngOf(t, plain)},
	}
	cache, err := sweep.NewPhotoCache(t.TempDir(), "github.com/acme/app")
	if err != nil {
		t.Fatal(err)
	}
	run := func() []sweep.Change {
		t.Helper()
		dir := t.TempDir()
		w, err := capture.NewWriter(dir, "fc/1/local/repo/abc/def", nil, capture.DefaultCaps())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = w.Close() })
		vis, err := sweep.Visual(t.Context(), sweep.VisualDeps{
			Cache: cache, BaseCommit: "abc123", ManifestHash: "m1", Boot: base.Boot, Evidence: w,
		}, shots)
		if err != nil {
			t.Fatal(err)
		}
		if vis.Compared != len(shots) || vis.Skipped != 0 || len(vis.Warnings) != 0 {
			t.Errorf("every shot is compared: %+v", vis)
		}
		if n := vis.Count(); n == nil || *n != len(vis.Changes) {
			t.Errorf("Count() = %v, want %d", n, len(vis.Changes))
		}
		changes := vis.Changes
		for _, ch := range changes {
			for variant, it := range map[string]contract.EvidenceItem{"base": ch.Base, "head": ch.Head, "diff": ch.Diff} {
				if it.Kind != contract.EvidencePhoto || it.Variant != variant || it.Viewport == nil || *it.Viewport != ch.Viewport ||
					it.Stage != contract.StageSweep {
					t.Errorf("%s photo = %+v", variant, it)
				}
				if _, err := os.Stat(filepath.Join(dir, it.Path)); err != nil {
					t.Error(err)
				}
			}
			if ch.Diff.Subkind != "visual_diff" {
				t.Errorf("diff subkind = %q", ch.Diff.Subkind)
			}
		}
		return changes
	}

	first := run()
	if len(first) != 1 || first[0].Path != "/" || first[0].Viewport != desktop() || first[0].Ratio != 1.0/3 {
		t.Fatalf("changes = %+v", first)
	}
	if base.boots != 1 || base.closed != 1 || len(base.visits) != 4 {
		t.Fatalf("base booted %d times, closed %d, visited %v", base.boots, base.closed, base.visits)
	}
	second := run()
	if len(second) != 1 || second[0].Ratio != first[0].Ratio {
		t.Errorf("second run changes = %+v", second)
	}
	if base.boots != 1 || len(base.visits) != 4 {
		t.Errorf("a second run on the same base must reuse the photos: %d boots, visits %v", base.boots, base.visits)
	}
}

func TestVisualRecordsNothingUnderTheThreshold(t *testing.T) {
	head := picture(100, 100, map[image.Point]color.Color{{1, 1}: color.Black})
	base := &fakeBase{photos: map[string][]byte{"/ desktop": pngOf(t, picture(100, 100, nil))}}
	cache, err := sweep.NewPhotoCache(t.TempDir(), "r")
	if err != nil {
		t.Fatal(err)
	}
	w, err := capture.NewWriter(t.TempDir(), "fc/1/local/repo/abc/def", nil, capture.DefaultCaps())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.Close() })
	deps := sweep.VisualDeps{Cache: cache, BaseCommit: "c", ManifestHash: "m", Boot: base.Boot, Evidence: w}
	shots := []sweep.Shot{{Path: "/", Viewport: desktop(), PNG: pngOf(t, head)}}
	vis, err := sweep.Visual(t.Context(), deps, shots)
	if err != nil {
		t.Fatal(err)
	}
	if len(vis.Changes) != 0 || len(w.Index().Items) != 0 {
		t.Errorf("0.01%% is under the default 0.5%%: %+v", vis.Changes)
	}
	if n := vis.Count(); n == nil || *n != 0 {
		t.Errorf("a comparison that found nothing counts 0 changes, got %v", n)
	}
	deps.Threshold = 0.00001
	if vis, err = sweep.Visual(t.Context(), deps, shots); err != nil || len(vis.Changes) != 1 {
		t.Errorf("over a set threshold: %+v, %v", vis.Changes, err)
	}
}

// A base that cannot boot, or cannot show a page, skips the comparisons it
// was needed for and warns; the rest are still compared.
func TestVisualSkipsWhatBaseCannotShow(t *testing.T) {
	token := "ghp_" + strings.Repeat("a1B2", 9)
	plain, changed := picture(40, 30, nil), picture(40, 30, map[image.Point]color.Color{})
	for x := range 40 {
		changed.Set(x, 0, color.Black)
	}
	shots := func(t *testing.T) []sweep.Shot {
		return []sweep.Shot{
			{Path: "/", Viewport: desktop(), PNG: pngOf(t, changed)},
			{Path: "/reports", Viewport: desktop(), PNG: pngOf(t, plain)},
			{Path: "/reports", Viewport: mobile(), PNG: pngOf(t, plain)},
		}
	}
	key := func(p string, v contract.Viewport) sweep.PhotoKey {
		return sweep.PhotoKey{BaseCommit: "c", Path: p, Viewport: v, ManifestHash: "m"}
	}
	bootFails := func(context.Context) (sweep.BaseSession, error) {
		return sweep.BaseSession{}, errors.New("health check failed: " + token)
	}
	for _, tt := range []struct {
		name string
		// cached are the base photos already in the cache.
		cached []sweep.PhotoKey
		// base is what base shows; nil means it does not boot.
		base              *fakeBase
		compared, skipped int
		changes           int
		count             bool
		inWarning         []string
	}{
		{name: "base does not boot, nothing cached", skipped: 3,
			inWarning: []string{"3 of 3", "did not boot", "health check failed"}},
		{name: "base does not boot, one photo cached", cached: []sweep.PhotoKey{key("/", desktop())},
			compared: 1, skipped: 2, changes: 1, count: true,
			inWarning: []string{"2 of 3", "did not boot", "health check failed"}},
		{name: "base cannot show one page", base: &fakeBase{photos: map[string][]byte{
			"/ desktop": pngOf(t, plain), "/reports desktop": pngOf(t, plain),
		}}, compared: 2, skipped: 1, changes: 1, count: true,
			inWarning: []string{"1 of 3", "GET /reports at mobile", "no photo for"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cache, err := sweep.NewPhotoCache(t.TempDir(), "r")
			if err != nil {
				t.Fatal(err)
			}
			for _, k := range tt.cached {
				if err := cache.Put(k, pngOf(t, plain)); err != nil {
					t.Fatal(err)
				}
			}
			w, err := capture.NewWriter(t.TempDir(), "fc/1/local/repo/abc/def", nil, capture.DefaultCaps())
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = w.Close() })
			boot := bootFails
			if tt.base != nil {
				boot = tt.base.Boot
			}
			vis, err := sweep.Visual(t.Context(), sweep.VisualDeps{Cache: cache, BaseCommit: "c", ManifestHash: "m", Boot: boot, Evidence: w},
				shots(t))
			if err != nil {
				t.Fatalf("a base problem must not fail the sweep: %v", err)
			}
			if vis.Compared != tt.compared || vis.Skipped != tt.skipped || len(vis.Changes) != tt.changes {
				t.Errorf("compared %d, skipped %d, changes %d; want %d, %d, %d",
					vis.Compared, vis.Skipped, len(vis.Changes), tt.compared, tt.skipped, tt.changes)
			}
			if n := vis.Count(); (n != nil) != tt.count || (n != nil && *n != tt.changes) {
				t.Errorf("Count() = %v: it is absent only when nothing was compared", n)
			}
			if len(vis.Warnings) != 1 || vis.Warnings[0].Code != "base_photos_missing" {
				t.Fatalf("warnings = %+v", vis.Warnings)
			}
			msg := vis.Warnings[0].Message
			for _, want := range tt.inWarning {
				if !strings.Contains(msg, want) {
					t.Errorf("warning %q does not say %q", msg, want)
				}
			}
			if strings.Contains(msg, token) {
				t.Errorf("the warning is not redacted: %q", msg)
			}
			if tt.base != nil && tt.base.closed != 1 {
				t.Errorf("the base build is closed once, closed %d", tt.base.closed)
			}
		})
	}
}

// A cancelled run and a head photo that is not a PNG are still errors:
// they are not base problems.
func TestVisualStillFailsOnWhatIsNotABaseProblem(t *testing.T) {
	plain := picture(4, 4, nil)
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	for _, tt := range []struct {
		name string
		ctx  context.Context
		boot func(t *testing.T) func(context.Context) (sweep.BaseSession, error)
		head []byte
		want string
	}{
		{"the run is cancelled", cancelled, func(*testing.T) func(context.Context) (sweep.BaseSession, error) {
			return func(ctx context.Context) (sweep.BaseSession, error) { return sweep.BaseSession{}, ctx.Err() }
		}, pngOf(t, plain), "canceled"},
		{"a visit is cut off by the run's cancellation", cancelled, func(t *testing.T) func(context.Context) (sweep.BaseSession, error) {
			return (&fakeBase{err: context.Canceled}).Boot
		}, pngOf(t, plain), "canceled"},
		{"a head photo is not a PNG", t.Context(), func(t *testing.T) func(context.Context) (sweep.BaseSession, error) {
			return (&fakeBase{photos: map[string][]byte{"/ desktop": pngOf(t, plain)}}).Boot
		}, []byte("not a png"), "head /"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cache, err := sweep.NewPhotoCache(t.TempDir(), "r")
			if err != nil {
				t.Fatal(err)
			}
			w, err := capture.NewWriter(t.TempDir(), "fc/1/local/repo/abc/def", nil, capture.DefaultCaps())
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = w.Close() })
			_, err = sweep.Visual(tt.ctx, sweep.VisualDeps{Cache: cache, BaseCommit: "c", ManifestHash: "m", Boot: tt.boot(t), Evidence: w},
				[]sweep.Shot{{Path: "/", Viewport: desktop(), PNG: tt.head}})
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v, want one naming %q", err, tt.want)
			}
		})
	}
}

// A photo over its size cap is left out, and the change is still returned.
func TestVisualLeavesOutAPhotoOverItsCap(t *testing.T) {
	head := picture(40, 30, map[image.Point]color.Color{{1, 1}: color.Black, {2, 2}: color.Black})
	base := &fakeBase{photos: map[string][]byte{"/ desktop": pngOf(t, picture(40, 30, nil))}}
	cache, err := sweep.NewPhotoCache(t.TempDir(), "r")
	if err != nil {
		t.Fatal(err)
	}
	caps := capture.DefaultCaps()
	caps.Photo = 8
	w, err := capture.NewWriter(t.TempDir(), "fc/1/local/repo/abc/def", nil, caps)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.Close() })
	vis, err := sweep.Visual(t.Context(), sweep.VisualDeps{Cache: cache, BaseCommit: "c", ManifestHash: "m", Boot: base.Boot,
		Evidence: w, Threshold: 0.00001}, []sweep.Shot{{Path: "/", Viewport: desktop(), PNG: pngOf(t, head)}})
	if err != nil {
		t.Fatalf("a drop failed the comparison: %v", err)
	}
	changes := vis.Changes
	if len(changes) != 1 || changes[0].Base.ID != "" || changes[0].Head.ID != "" || changes[0].Diff.ID != "" {
		t.Errorf("changes = %+v", changes)
	}
	if len(w.Index().Dropped) != 3 {
		t.Errorf("dropped = %+v", w.Index().Dropped)
	}
}
