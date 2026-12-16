package sweep

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"os"
	"path"
	"path/filepath"

	"github.com/mxschmitt/playwright-go"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/runner/browser"
	"github.com/MattJColes/feature-complete/internal/runner/capture"
)

// DefaultDiffThreshold is the share of pixels that must change before base
// and head count as different: 0.5%. A default to tune.
const DefaultDiffThreshold = 0.005

// channelTolerance is how far a colour channel may move, out of 255,
// before its pixel counts as changed, so font smoothing is not a change. A
// default to tune.
const channelTolerance = 16

// Shot is a photo of a page at one viewport.
type Shot struct {
	Path     string
	Viewport contract.Viewport
	PNG      []byte
}

// PixelDiff compares two images and returns the share of pixels that
// changed, over the area both cover, and a picture of the change: changed
// pixels red on a pale copy of head. A pixel only one image covers has
// changed.
func PixelDiff(base, head image.Image) (float64, *image.RGBA) {
	bb, hb := base.Bounds(), head.Bounds()
	w, h := max(bb.Dx(), hb.Dx()), max(bb.Dy(), hb.Dy())
	diff := image.NewRGBA(image.Rect(0, 0, w, h))
	if w == 0 || h == 0 {
		return 0, diff
	}
	changed := 0
	for y := range h {
		for x := range w {
			inBase := x < bb.Dx() && y < bb.Dy()
			inHead := x < hb.Dx() && y < hb.Dy()
			var b, hd color.Color
			if inBase {
				b = base.At(bb.Min.X+x, bb.Min.Y+y)
			}
			if inHead {
				hd = head.At(hb.Min.X+x, hb.Min.Y+y)
			}
			if !inBase || !inHead || !near(b, hd) {
				changed++
				diff.SetRGBA(x, y, color.RGBA{R: 255, A: 255})
				continue
			}
			g := color.GrayModel.Convert(hd).(color.Gray).Y
			pale := 255 - (255-g)/5
			diff.SetRGBA(x, y, color.RGBA{R: pale, G: pale, B: pale, A: 255})
		}
	}
	return float64(changed) / float64(w*h), diff
}

// near is true when no channel of a and b differs by more than the
// tolerance.
func near(a, b color.Color) bool {
	ar, ag, ab, aa := a.RGBA()
	br, bg, bb, ba := b.RGBA()
	for _, d := range [4][2]uint32{{ar, br}, {ag, bg}, {ab, bb}, {aa, ba}} {
		x, y := d[0]>>8, d[1]>>8
		if max(x, y)-min(x, y) > channelTolerance {
			return false
		}
	}
	return true
}

// PhotoKey names a base photo: the base commit, the page, the viewport and
// a hash of the manifest that booted it.
type PhotoKey struct {
	BaseCommit   string
	Path         string
	Viewport     contract.Viewport
	ManifestHash string
}

// PhotoCache keeps base photos on disk for one repository, so pull
// requests on the same base do not build it again. Each repository has its
// own folder, and a photo is never shared across repos.
type PhotoCache struct {
	dir string
}

// NewPhotoCache opens the cache for repo under root.
func NewPhotoCache(root, repo string) (*PhotoCache, error) {
	sum := sha256.Sum256([]byte(repo))
	dir := filepath.Join(root, hex.EncodeToString(sum[:16]))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("photo cache: %w", err)
	}
	return &PhotoCache{dir: dir}, nil
}

func (c *PhotoCache) file(k PhotoKey) string {
	raw, _ := json.Marshal([]any{k.BaseCommit, k.Path, k.Viewport.Name, k.Viewport.Width, k.Viewport.Height, k.ManifestHash})
	sum := sha256.Sum256(raw)
	return filepath.Join(c.dir, hex.EncodeToString(sum[:])+".png")
}

// Get returns the photo for k. A missing or broken file is a miss.
func (c *PhotoCache) Get(k PhotoKey) ([]byte, bool) {
	raw, err := os.ReadFile(c.file(k))
	if err != nil {
		return nil, false
	}
	if _, err := png.DecodeConfig(bytes.NewReader(raw)); err != nil {
		return nil, false
	}
	return raw, true
}

// Put stores the photo for k. A reader never sees half a file.
func (c *PhotoCache) Put(k PhotoKey, photo []byte) error {
	tmp, err := os.CreateTemp(c.dir, ".put-*")
	if err != nil {
		return fmt.Errorf("photo cache: %w", err)
	}
	_, werr := tmp.Write(photo)
	if err := errors.Join(werr, tmp.Close()); err != nil {
		_ = os.Remove(tmp.Name())
		return fmt.Errorf("photo cache: %w", err)
	}
	if err := os.Rename(tmp.Name(), c.file(k)); err != nil {
		_ = os.Remove(tmp.Name())
		return fmt.Errorf("photo cache: %w", err)
	}
	return nil
}

// BaseSession is the base build, booted with the same seed and logged in
// as the same role as head.
type BaseSession struct {
	Browser Visitor
	State   *playwright.StorageState
	// Client reaches the base app, such as one dialling through its sandbox.
	Client  *http.Client
	BaseURL string
	Close   func(ctx context.Context) error
}

// VisualDeps is what the visual comparison needs.
type VisualDeps struct {
	Cache        *PhotoCache
	BaseCommit   string
	ManifestHash string
	// Boot starts the base build. It is called once, and only when a base
	// photo is not in the cache.
	Boot     func(ctx context.Context) (BaseSession, error)
	Evidence *capture.Writer
	// Threshold is the share of pixels that must change; zero means
	// DefaultDiffThreshold.
	Threshold float64
}

// Change is a page that looks different on head.
type Change struct {
	Path             string
	Viewport         contract.Viewport
	Ratio            float64
	Base, Head, Diff contract.EvidenceItem
}

// Visual compares each head shot with the base photo of the same page and
// viewport, from the cache or from the base build, and records base, head
// and diff photos for each that changed beyond the threshold.
func Visual(ctx context.Context, deps VisualDeps, shots []Shot) (changes []Change, err error) {
	threshold := deps.Threshold
	if threshold <= 0 {
		threshold = DefaultDiffThreshold
	}
	key := func(s Shot) PhotoKey {
		return PhotoKey{BaseCommit: deps.BaseCommit, Path: s.Path, Viewport: s.Viewport, ManifestHash: deps.ManifestHash}
	}
	bases := make([][]byte, len(shots))
	var missing []int
	for i, s := range shots {
		if photo, ok := deps.Cache.Get(key(s)); ok {
			bases[i] = photo
		} else {
			missing = append(missing, i)
		}
	}
	if len(missing) > 0 {
		session, err := deps.Boot(ctx)
		if err != nil {
			return nil, fmt.Errorf("visual comparison: boot base: %w", err)
		}
		defer func() {
			if cerr := session.Close(context.WithoutCancel(ctx)); cerr != nil && err == nil {
				err = fmt.Errorf("visual comparison: close base: %w", cerr)
			}
		}()
		for _, i := range missing {
			s := shots[i]
			v, err := session.Browser.Visit(ctx, session.BaseURL+s.Path, browser.VisitOptions{
				State: session.State, Viewport: browser.Viewport{Width: s.Viewport.Width, Height: s.Viewport.Height},
			})
			if err != nil {
				return nil, fmt.Errorf("visual comparison: base %s at %s: %w", s.Path, s.Viewport.Name, err)
			}
			if err := deps.Cache.Put(key(s), v.Photo); err != nil {
				return nil, err
			}
			bases[i] = v.Photo
		}
	}

	for i, s := range shots {
		base, err := png.Decode(bytes.NewReader(bases[i]))
		if err != nil {
			return nil, fmt.Errorf("visual comparison: base %s at %s: %w", s.Path, s.Viewport.Name, err)
		}
		head, err := png.Decode(bytes.NewReader(s.PNG))
		if err != nil {
			return nil, fmt.Errorf("visual comparison: head %s at %s: %w", s.Path, s.Viewport.Name, err)
		}
		ratio, diff := PixelDiff(base, head)
		if ratio <= threshold {
			continue
		}
		ch, err := recordChange(ctx, deps.Evidence, s, bases[i], diff)
		if err != nil {
			return nil, err
		}
		ch.Ratio = ratio
		changes = append(changes, ch)
	}
	return changes, nil
}

// recordChange writes the base, head and diff photos of one change.
func recordChange(ctx context.Context, w *capture.Writer, s Shot, base []byte, diff image.Image) (Change, error) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, diff); err != nil {
		return Change{}, fmt.Errorf("visual comparison: %w", err)
	}
	ch := Change{Path: s.Path, Viewport: s.Viewport}
	vp := s.Viewport
	for _, p := range []struct {
		variant, subkind, alt string
		data                  []byte
		into                  *contract.EvidenceItem
	}{
		{"base", "", "GET " + s.Path + " on base at " + vp.Name, base, &ch.Base},
		{"head", "", "GET " + s.Path + " on head at " + vp.Name, s.PNG, &ch.Head},
		{"diff", "visual_diff", "What changed on GET " + s.Path + " at " + vp.Name + ", in red", buf.Bytes(), &ch.Diff},
	} {
		item, err := w.Write(ctx, path.Join("sweep", slug(s.Path), vp.Name+"-"+p.variant+".png"), p.data, capture.Meta{
			Kind: contract.EvidencePhoto, Subkind: p.subkind, MediaType: "image/png", Stage: contract.StageSweep,
			Source: capture.SourceTool, Tool: "sweep", Alt: p.alt, Viewport: &vp, Variant: p.variant,
		})
		// A photo over its size cap is left out and listed as dropped; the
		// change stands without it, and Judge does not ask about it.
		if errors.Is(err, capture.ErrDropped) {
			continue
		}
		if err != nil {
			return Change{}, fmt.Errorf("visual comparison: %w", err)
		}
		*p.into = item
	}
	return ch, nil
}
