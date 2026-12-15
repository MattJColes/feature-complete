package sandbox

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	"debug/elf"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
)

// errDynamicHelper says the helper binary needs a C library the empty helper
// image does not have.
var errDynamicHelper = errors.New("the helper binary is dynamically linked; build fc-runner with CGO_ENABLED=0")

// helperImage imports binary as a one-file image, fc-runner-helper:<hash>,
// unless it is there already. The image needs no registry: it is an empty
// filesystem with fc-runner in it, run as a non-root user.
func helperImage(ctx context.Context, d *dockerCLI, binary string) (string, error) {
	data, err := os.ReadFile(binary) //nolint:gosec // the path is fc-runner's own executable or a test build
	if err != nil {
		return "", fmt.Errorf("read the helper binary: %w", err)
	}
	if err := checkStatic(data); err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	tag := "fc-runner-helper:" + hex.EncodeToString(sum[:])[:16]
	if _, err := d.output(ctx, "image", "inspect", "--format", "{{.Id}}", tag); err == nil {
		return tag, nil
	}
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for _, dir := range []string{"etc/", "tmp/"} {
		if err := tw.WriteHeader(&tar.Header{Name: dir, Typeflag: tar.TypeDir, Mode: 0o755}); err != nil {
			return "", fmt.Errorf("write the helper image: %w", err)
		}
	}
	if err := tw.WriteHeader(&tar.Header{Name: "fc-runner", Mode: 0o555, Size: int64(len(data)), Typeflag: tar.TypeReg}); err != nil {
		return "", fmt.Errorf("write the helper image: %w", err)
	}
	if _, err := tw.Write(data); err != nil {
		return "", fmt.Errorf("write the helper image: %w", err)
	}
	if err := tw.Close(); err != nil {
		return "", fmt.Errorf("write the helper image: %w", err)
	}
	res, err := d.run(ctx, &buf, "image", "import",
		"--change", `ENTRYPOINT ["/fc-runner"]`, "--change", "USER "+nonRootUser, "-", tag)
	if err != nil {
		return "", err
	}
	if res.exit != 0 {
		// Another run may have imported the same binary between the inspect
		// and the import. The tag is the binary's hash, so an image under it
		// now is this image.
		if _, err := d.output(ctx, "image", "inspect", "--format", "{{.Id}}", tag); err == nil {
			return tag, nil
		}
		return "", fmt.Errorf("import the helper image: exit %d: %s", res.exit, res.tail)
	}
	return tag, nil
}

// checkStatic refuses a binary that is not ELF or asks for an interpreter.
func checkStatic(data []byte) error {
	f, err := elf.NewFile(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("the helper binary is not a Linux executable: %w", err)
	}
	defer f.Close()
	for _, p := range f.Progs {
		if p.Type == elf.PT_INTERP {
			return errDynamicHelper
		}
	}
	return nil
}
