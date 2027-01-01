package capture

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
)

// FFmpeg turns an attempt's WebM recording into the MP4 and preview the
// report shows.
type FFmpeg struct {
	// Bin is the ffmpeg binary.
	Bin string
}

// ErrNoFFmpeg is what AddRecording returns when there is no ffmpeg. The
// attempt carries on without its MP4 and preview.
var ErrNoFFmpeg = errors.New("ffmpeg is not installed")

// FindFFmpeg looks up ffmpeg on PATH.
func FindFFmpeg() (FFmpeg, error) {
	bin, err := exec.LookPath("ffmpeg")
	if err != nil {
		return FFmpeg{}, fmt.Errorf("ffmpeg is not installed: %w", err)
	}
	return FFmpeg{Bin: bin}, nil
}

func (f FFmpeg) run(ctx context.Context, args ...string) error {
	args = append([]string{"-hide_banner", "-loglevel", "error", "-nostdin", "-y"}, args...)
	out, err := exec.CommandContext(ctx, f.Bin, args...).CombinedOutput() //nolint:gosec // the runner's own ffmpeg with fixed arguments
	if err != nil {
		return fmt.Errorf("ffmpeg: %w: %s", err, tail(string(out), 2000))
	}
	return nil
}

func tail(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[len(s)-n:]
}

// MP4 transcodes a recording to H.264 in yuv420p with the index first, so
// it plays inline on GitHub and GitLab.
func (f FFmpeg) MP4(ctx context.Context, webm, out string) error {
	return f.run(ctx, "-i", webm, "-an",
		"-c:v", "libx264", "-preset", "veryfast", "-crf", "28",
		"-pix_fmt", "yuv420p", "-movflags", "+faststart",
		// libx264 needs even dimensions.
		"-vf", "scale=trunc(iw/2)*2:trunc(ih/2)*2",
		out)
}

// Preview is the preview that was kept.
type Preview struct {
	Path      string
	MediaType string
	// GIFSize is the GIF's size when it was over the cap and a WebP was
	// tried instead; zero when the GIF was kept.
	GIFSize int64
}

// PreviewTooLargeError means neither a GIF nor a WebP fitted under the cap.
// The caller lists the preview in dropped.
type PreviewTooLargeError struct {
	Size, Cap int64
}

func (e *PreviewTooLargeError) Error() string {
	return fmt.Sprintf("preview is %d bytes as WebP, over the %d byte cap", e.Size, e.Cap)
}

// previewFilter is 10 fps and 640 px wide.
const previewFilter = "fps=10,scale=640:-2:flags=lanczos"

// Preview writes base+".gif" (two-pass palette, 10 fps, 640 px wide). If
// that is over maxBytes it writes base+".webp" instead, and if that is over
// too it removes both and returns a *PreviewTooLargeError.
func (f FFmpeg) Preview(ctx context.Context, webm, base string, maxBytes int64) (Preview, error) {
	gif := base + ".gif"
	err := f.run(ctx, "-i", webm,
		"-filter_complex", previewFilter+",split[a][b];[a]palettegen=stats_mode=diff[p];[b][p]paletteuse=dither=bayer:bayer_scale=5",
		"-loop", "0", gif)
	if err != nil {
		return Preview{}, err
	}
	gifSize, err := size(gif)
	if err != nil {
		return Preview{}, err
	}
	if gifSize <= maxBytes {
		return Preview{Path: gif, MediaType: "image/gif"}, nil
	}
	if err := os.Remove(gif); err != nil {
		return Preview{}, fmt.Errorf("remove the oversized GIF: %w", err)
	}
	webp := base + ".webp"
	if err := f.run(ctx, "-i", webm, "-vf", previewFilter, "-c:v", "libwebp_anim",
		"-lossless", "0", "-q:v", "50", "-loop", "0", webp); err != nil {
		return Preview{}, err
	}
	webpSize, err := size(webp)
	if err != nil {
		return Preview{}, err
	}
	if webpSize <= maxBytes {
		return Preview{Path: webp, MediaType: "image/webp", GIFSize: gifSize}, nil
	}
	if err := os.Remove(webp); err != nil {
		return Preview{}, fmt.Errorf("remove the oversized WebP: %w", err)
	}
	return Preview{}, &PreviewTooLargeError{Size: webpSize, Cap: maxBytes}
}

func size(path string) (int64, error) {
	st, err := os.Stat(path)
	if err != nil {
		return 0, fmt.Errorf("stat %s: %w", path, err)
	}
	if st.Size() == 0 {
		return 0, errors.New("ffmpeg wrote an empty file: " + path)
	}
	return st.Size(), nil
}
