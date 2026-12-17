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
	"strconv"
	"strings"
	"time"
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
	raw, err := helperTar(data)
	if err != nil {
		return "", err
	}
	return importHelper(ctx, d, raw)
}

func importHelper(ctx context.Context, d *dockerCLI, raw []byte) (string, error) {
	// The tag is the layer's hash, so a change to the image's layout is a
	// new image even for the same binary.
	sum := sha256.Sum256(raw)
	tag := "fc-runner-helper:" + hex.EncodeToString(sum[:])[:16]
	if _, err := d.output(ctx, "image", "inspect", "--format", "{{.Id}}", tag); err == nil {
		return tag, nil
	}
	res, err := d.run(ctx, bytes.NewReader(raw), "image", "import",
		"--change", `ENTRYPOINT ["/fc-runner"]`, "--change", "USER "+nonRootUser, "-", tag)
	if err != nil {
		return "", err
	}
	if res.exit != 0 {
		if helperTagVisible(ctx, d, tag) {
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

// helperTar is the helper image's one layer: fc-runner, read-only and
// root's, the folders a program expects, and the gateway's CA folder,
// owned by the user the helpers run as. Docker fills a new volume mounted
// there from it, owner included, so the gateway can write to the volume.
func helperTar(binary []byte) ([]byte, error) {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	uid, gid := nonRootIDs()
	headers := []*tar.Header{
		{Name: "etc/", Typeflag: tar.TypeDir, Mode: 0o755},
		{Name: "tmp/", Typeflag: tar.TypeDir, Mode: 0o755},
		{Name: strings.TrimPrefix(gatewayCADirInContainer, "/") + "/", Typeflag: tar.TypeDir, Mode: 0o755, Uid: uid, Gid: gid},
		{Name: "fc-runner", Mode: 0o555, Size: int64(len(binary)), Typeflag: tar.TypeReg},
	}
	for _, h := range headers {
		if err := tw.WriteHeader(h); err != nil {
			return nil, fmt.Errorf("write the helper image: %w", err)
		}
	}
	if _, err := tw.Write(binary); err != nil {
		return nil, fmt.Errorf("write the helper image: %w", err)
	}
	if err := tw.Close(); err != nil {
		return nil, fmt.Errorf("write the helper image: %w", err)
	}
	return buf.Bytes(), nil
}

// nonRootIDs are nonRootUser's uid and gid.
func nonRootIDs() (int, int) {
	u, g, _ := strings.Cut(nonRootUser, ":")
	uid, _ := strconv.Atoi(u)
	gid, _ := strconv.Atoi(g)
	return uid, gid
}

// Docker can briefly remove a tag while replacing it during concurrent
// imports. Only poll for the content-addressed tag. Never repeat the import.
func helperTagVisible(ctx context.Context, d *dockerCLI, tag string) bool {
	for _, delay := range []time.Duration{0, 50 * time.Millisecond, 150 * time.Millisecond, 450 * time.Millisecond} {
		select {
		case <-ctx.Done():
			return false
		case <-time.After(delay):
		}
		if _, err := d.output(ctx, "image", "inspect", "--format", "{{.Id}}", tag); err == nil {
			return true
		}
	}
	return false
}
