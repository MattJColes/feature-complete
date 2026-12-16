package capture

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"

	"github.com/MattJColes/feature-complete/internal/contract"
)

// Recording is the evidence one browser recording becomes.
type Recording struct {
	Video contract.EvidenceItem
	// Preview is nil when the preview was over its cap as both GIF and
	// WebP; it is then listed in the index's dropped list.
	Preview *contract.EvidenceItem
}

// AddRecording transcodes a WebM recording to dir/video.mp4 and a preview
// (dir/preview.gif, or dir/preview.webp when the GIF is over the preview
// cap), and indexes both. meta describes the video: its criterion, attempt,
// stage, tool, alt text, viewport, actions and duration. ffmpeg writes to a
// temporary folder outside the evidence folder and the results are copied
// in, so nothing ffmpeg does can follow a link out of it.
//
// A video over its cap returns an error wrapping ErrDropped and no preview.
// A preview over its cap is listed in dropped and the video is kept. With
// no ffmpeg it records nothing and returns ErrNoFFmpeg.
func AddRecording(ctx context.Context, w *Writer, ff FFmpeg, webm, dir string, meta Meta) (Recording, error) {
	if ff.Bin == "" {
		return Recording{}, ErrNoFFmpeg
	}
	tmp, err := os.MkdirTemp("", "fc-transcode-")
	if err != nil {
		return Recording{}, fmt.Errorf("transcode folder: %w", err)
	}
	defer func() { _ = os.RemoveAll(tmp) }()

	mp4 := filepath.Join(tmp, "video.mp4")
	if err := ff.MP4(ctx, webm, mp4); err != nil {
		return Recording{}, fmt.Errorf("transcode %s: %w", dir, err)
	}
	vm := meta
	vm.Kind, vm.MediaType = contract.EvidenceVideo, "video/mp4"
	video, err := w.Import(ctx, path.Join(dir, "video.mp4"), mp4, vm)
	if err != nil {
		return Recording{}, err
	}

	p, err := ff.Preview(ctx, webm, filepath.Join(tmp, "preview"), w.caps.Preview)
	if tooLarge := (*PreviewTooLargeError)(nil); errors.As(err, &tooLarge) {
		// A dropped preview is listed, and the video stands without it.
		if err := w.drop(path.Join(dir, "preview.webp"), tooLarge.Size, tooLarge.Cap); !errors.Is(err, ErrDropped) {
			return Recording{Video: video}, err
		}
		return Recording{Video: video}, nil
	}
	if err != nil {
		return Recording{Video: video}, fmt.Errorf("preview %s: %w", dir, err)
	}
	pm := Meta{
		Kind: contract.EvidencePreview, MediaType: p.MediaType,
		CriterionID: meta.CriterionID, Attempt: meta.Attempt, Stage: meta.Stage,
		Source: meta.Source, Tool: meta.Tool, Alt: "Preview of: " + meta.Alt,
		Viewport: meta.Viewport, PreviewOf: video.ID,
	}
	preview, err := w.Import(ctx, path.Join(dir, filepath.Base(p.Path)), p.Path, pm)
	if err != nil {
		return Recording{Video: video}, err
	}
	return Recording{Video: video, Preview: &preview}, nil
}
