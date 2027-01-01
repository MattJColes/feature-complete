package capture

import (
	"encoding/binary"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// requireFFmpeg skips without ffmpeg and ffprobe, unless FC_REQUIRE_FFMPEG=1
// says this run must have them (CI on Linux sets it).
func requireFFmpeg(t *testing.T) FFmpeg {
	t.Helper()
	ff, err := FindFFmpeg()
	if err != nil {
		if os.Getenv("FC_REQUIRE_FFMPEG") == "1" {
			t.Fatalf("FC_REQUIRE_FFMPEG=1 but %v", err)
		}
		t.Skip(err)
	}
	if _, err := exec.LookPath("ffprobe"); err != nil {
		if os.Getenv("FC_REQUIRE_FFMPEG") == "1" {
			t.Fatalf("FC_REQUIRE_FFMPEG=1 but ffprobe is missing: %v", err)
		}
		t.Skip(err)
	}
	return ff
}

// fixture is a real Playwright recording: 2.56 s of VP9 at 1280x720.
func fixture(t *testing.T) string {
	t.Helper()
	p, err := filepath.Abs("../../../testdata/media/attempt.webm")
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func probe(t *testing.T, path, entries string) string {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), "ffprobe", "-v", "error", "-select_streams", "v:0",
		"-show_entries", entries, "-of", "default=noprint_wrappers=1", path).Output()
	if err != nil {
		t.Fatalf("ffprobe %s: %v", path, err)
	}
	return strings.TrimSpace(string(out))
}

// topLevelAtoms lists an MP4's top-level box types in file order.
func topLevelAtoms(t *testing.T, path string) []string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var atoms []string
	var off int64
	head := make([]byte, 16)
	for {
		if _, err := f.ReadAt(head[:8], off); err != nil {
			if errors.Is(err, io.EOF) {
				return atoms
			}
			t.Fatal(err)
		}
		size := int64(binary.BigEndian.Uint32(head[:4]))
		atoms = append(atoms, string(head[4:8]))
		if size == 1 {
			if _, err := f.ReadAt(head[8:16], off+8); err != nil {
				t.Fatal(err)
			}
			size = int64(binary.BigEndian.Uint64(head[8:16])) //nolint:gosec // an MP4 box size from our own encode
		}
		if size < 8 {
			return atoms
		}
		off += size
	}
}

func TestMP4IsH264Yuv420pWithFaststart(t *testing.T) {
	ff := requireFFmpeg(t)
	out := filepath.Join(t.TempDir(), "video.mp4")
	if err := ff.MP4(t.Context(), fixture(t), out); err != nil {
		t.Fatal(err)
	}
	got := probe(t, out, "stream=codec_name,pix_fmt")
	if got != "codec_name=h264\npix_fmt=yuv420p" {
		t.Fatalf("ffprobe says %q", got)
	}
	atoms := strings.Join(topLevelAtoms(t, out), " ")
	moov, mdat := strings.Index(atoms, "moov"), strings.Index(atoms, "mdat")
	if moov < 0 || mdat < 0 || moov > mdat {
		t.Fatalf("moov is not before mdat, so faststart is off: %s", atoms)
	}
	t.Logf("mp4 atoms: %s; %s", atoms, strings.ReplaceAll(got, "\n", ", "))
}

func TestPreviewIsAGIFAt10fpsAnd640Wide(t *testing.T) {
	ff := requireFFmpeg(t)
	dir := t.TempDir()
	p, err := ff.Preview(t.Context(), fixture(t), filepath.Join(dir, "preview"), DefaultCaps().Preview)
	if err != nil {
		t.Fatal(err)
	}
	if p.MediaType != "image/gif" || !strings.HasSuffix(p.Path, ".gif") {
		t.Fatalf("preview %+v, want a GIF", p)
	}
	st, err := os.Stat(p.Path)
	if err != nil {
		t.Fatal(err)
	}
	if st.Size() >= DefaultCaps().Preview {
		t.Fatalf("GIF is %d bytes", st.Size())
	}
	got := probe(t, p.Path, "stream=width,r_frame_rate")
	if got != "width=640\nr_frame_rate=10/1" {
		t.Fatalf("ffprobe says %q", got)
	}
	t.Logf("gif: %d bytes, %s", st.Size(), strings.ReplaceAll(got, "\n", ", "))
}

// noiseVideo makes a WebM of random noise, whose GIF is large.
func noiseVideo(t *testing.T, ff FFmpeg, seconds string) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), "noise.webm")
	cmd := exec.CommandContext(t.Context(), ff.Bin, "-hide_banner", "-loglevel", "error",
		"-f", "lavfi", "-i", "nullsrc=s=1280x720:r=25:d="+seconds+",geq=random(1)*255:128:128",
		"-c:v", "libvpx-vp9", "-b:v", "2M", "-deadline", "realtime", out)
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("make a noise video: %v\n%s", err, b)
	}
	return out
}

func TestALargeGIFFallsBackToWebP(t *testing.T) {
	ff := requireFFmpeg(t)
	dir := t.TempDir()
	src := noiseVideo(t, ff, "3")
	p, err := ff.Preview(t.Context(), src, filepath.Join(dir, "preview"), DefaultCaps().Preview)
	if err != nil {
		t.Fatal(err)
	}
	if p.MediaType != "image/webp" || p.GIFSize < DefaultCaps().Preview {
		t.Fatalf("preview %+v, want WebP after a GIF over the cap", p)
	}
	st, err := os.Stat(p.Path)
	if err != nil {
		t.Fatal(err)
	}
	if st.Size() >= DefaultCaps().Preview {
		t.Fatalf("WebP is %d bytes", st.Size())
	}
	if _, err := os.Stat(filepath.Join(dir, "preview.gif")); !os.IsNotExist(err) {
		t.Error("the oversized GIF was left on disk")
	}
	t.Logf("gif would be %d bytes; webp is %d bytes", p.GIFSize, st.Size())
}

// fakeFFmpeg is an ffmpeg that fills its output file with the size the
// FC_FAKE_GIF_SIZE and FC_FAKE_WEBP_SIZE environment names, so a test can
// land a file exactly on a cap.
func fakeFFmpeg(t *testing.T) FFmpeg {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "ffmpeg")
	script := "#!/bin/sh\n" +
		"out=\"\"\n" +
		"for a in \"$@\"; do out=\"$a\"; done\n" +
		"case \"$out\" in\n" +
		"  *.gif) head -c \"$FC_FAKE_GIF_SIZE\" /dev/zero > \"$out\" ;;\n" +
		"  *.webp) head -c \"$FC_FAKE_WEBP_SIZE\" /dev/zero > \"$out\" ;;\n" +
		"  *) exit 0 ;;\n" +
		"esac\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil { //nolint:gosec // a test's own executable script
		t.Fatal(err)
	}
	return FFmpeg{Bin: bin}
}

// The writer keeps a file up to and including its cap, so a preview exactly
// at the cap is kept, not replaced by a WebP or listed as too large.
func TestAPreviewExactlyAtTheCapIsKept(t *testing.T) {
	ff := fakeFFmpeg(t)
	t.Run("the gif", func(t *testing.T) {
		t.Setenv("FC_FAKE_GIF_SIZE", "100")
		t.Setenv("FC_FAKE_WEBP_SIZE", "1")
		dir := t.TempDir()
		p, err := ff.Preview(t.Context(), "x.webm", filepath.Join(dir, "preview"), 100)
		if err != nil || p.MediaType != "image/gif" || !strings.HasSuffix(p.Path, ".gif") {
			t.Fatalf("preview %+v, %v: want the GIF kept at exactly the cap", p, err)
		}
	})
	t.Run("the webp", func(t *testing.T) {
		t.Setenv("FC_FAKE_GIF_SIZE", "101")
		t.Setenv("FC_FAKE_WEBP_SIZE", "100")
		dir := t.TempDir()
		p, err := ff.Preview(t.Context(), "x.webm", filepath.Join(dir, "preview"), 100)
		if err != nil || p.MediaType != "image/webp" || !strings.HasSuffix(p.Path, ".webp") {
			t.Fatalf("preview %+v, %v: want the WebP kept at exactly the cap", p, err)
		}
	})
}

func TestAPreviewOverTheCapEitherWayIsTooLarge(t *testing.T) {
	ff := requireFFmpeg(t)
	dir := t.TempDir()
	_, err := ff.Preview(t.Context(), fixture(t), filepath.Join(dir, "preview"), 1024)
	var tooLarge *PreviewTooLargeError
	if !errors.As(err, &tooLarge) || tooLarge.Cap != 1024 || tooLarge.Size <= 1024 {
		t.Fatalf("error %v, want a PreviewTooLargeError", err)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 0 {
		t.Errorf("files left behind: %v", entries)
	}
}

// Playwright records yuv420p, but the MP4 must be yuv420p whatever comes in,
// or some browsers will not play it inline.
func TestMP4ConvertsOtherPixelFormatsToYuv420p(t *testing.T) {
	ff := requireFFmpeg(t)
	src := filepath.Join(t.TempDir(), "yuv444.webm")
	cmd := exec.CommandContext(t.Context(), ff.Bin, "-hide_banner", "-loglevel", "error",
		"-f", "lavfi", "-i", "testsrc=s=320x240:r=10:d=1", "-pix_fmt", "yuv444p",
		"-c:v", "libvpx-vp9", "-deadline", "realtime", src)
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("make a yuv444p video: %v\n%s", err, b)
	}
	out := filepath.Join(t.TempDir(), "video.mp4")
	if err := ff.MP4(t.Context(), src, out); err != nil {
		t.Fatal(err)
	}
	if got := probe(t, out, "stream=pix_fmt"); got != "pix_fmt=yuv420p" {
		t.Fatalf("ffprobe says %q", got)
	}
}
