package azuredevops

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/pmezard/go-difflib/difflib"
)

const (
	maxFileBytes = 1 << 20
	maxDiffBytes = 32 << 20
)

type fileContent struct {
	text   string
	binary bool
}

type filePatch struct {
	oldPath, newPath string
	old, new         fileContent
}

func (g *Gateway) buildDiff(ctx context.Context, changes []change, baseSHA, headSHA string) (string, error) {
	var diff strings.Builder
	for _, c := range changes {
		p := filePatch{oldPath: c.oldPath, newPath: c.newPath}
		var err error
		if c.oldPath != "" {
			if p.old, err = g.fetchFile(ctx, c.oldPath, baseSHA); err != nil {
				return "", err
			}
		}
		if c.newPath != "" {
			if p.new, err = g.fetchFile(ctx, c.newPath, headSHA); err != nil {
				return "", err
			}
		}
		patch := renderFilePatch(p)
		if diff.Len()+len(patch) > maxDiffBytes {
			return "", fmt.Errorf("diff for Azure DevOps exceeds %d bytes", maxDiffBytes)
		}
		diff.WriteString(patch)
	}
	return diff.String(), nil
}

func (g *Gateway) fetchFile(ctx context.Context, path, sha string) (fileContent, error) {
	query := url.Values{
		"path":                          {"/" + path},
		"versionDescriptor.version":     {sha},
		"versionDescriptor.versionType": {"commit"},
	}
	data, status, err := g.request(ctx, http.MethodGet, g.repoURL+"/items", query, "application/octet-stream", nil, maxFileBytes)
	if errors.Is(err, errResponseTooLarge) {
		return fileContent{binary: true}, nil
	}
	if err != nil {
		return fileContent{}, err
	}
	// The change list promises this path exists at this commit, so a 404 is a
	// contradiction, not an absent side: fail closed rather than inventing a diff.
	if status != http.StatusOK {
		return fileContent{}, fmt.Errorf("file GET for Azure DevOps: HTTP %d", status)
	}
	text := string(data)
	if strings.ContainsRune(text, 0) || !utf8.ValidString(text) {
		return fileContent{binary: true}, nil
	}
	return fileContent{text: text}, nil
}

func renderFilePatch(p filePatch) string {
	old := p.oldPath
	if old == "" {
		old = p.newPath
	}
	new := p.newPath
	if new == "" {
		new = p.oldPath
	}
	// shortcut: mode is always 100644, Azure's change and item payloads carry no
	// file mode, so symlinks and exec bits are not preserved; revisit if they ever are.
	header := []string{"diff --git a/" + old + " b/" + new}
	if p.oldPath == "" {
		header = append(header, "new file mode 100644")
	} else if p.newPath == "" {
		header = append(header, "deleted file mode 100644")
	} else if p.oldPath != p.newPath {
		header = append(header, "rename from "+p.oldPath, "rename to "+p.newPath)
	}
	if p.old.binary || p.new.binary {
		return strings.Join(append(header, "Binary files "+oldLabel(p.oldPath)+" and "+newLabel(p.newPath)+" differ"), "\n") + "\n"
	}
	if p.old.text == p.new.text {
		return strings.Join(header, "\n") + "\n"
	}
	var output strings.Builder
	if err := difflib.WriteUnifiedDiff(&output, difflib.UnifiedDiff{
		A:        diffLines(p.old.text),
		B:        diffLines(p.new.text),
		FromFile: oldLabel(p.oldPath),
		ToFile:   newLabel(p.newPath),
		Context:  3,
	}); err != nil {
		return strings.Join(header, "\n") + "\n"
	}
	if output.Len() == 0 {
		// Only a trailing-newline difference can produce no hunks: header only.
		return strings.Join(header, "\n") + "\n"
	}
	lines := strings.Split(strings.TrimSuffix(output.String(), "\n"), "\n")
	patch := append(header, noNewlineMarkers(lines, p.old.text, p.new.text)...)
	return strings.Join(patch, "\n") + "\n"
}

// noNewlineMarkers inserts git's "\ No newline at end of file" marker after the
// last line of a side that lacks a trailing newline. Each hunk header resets
// the side counters to its start position, so hunks that skip lines or split
// across the file still place the marker on the file's last line, and
// duplicate or header-like line text cannot misplace it.
func noNewlineMarkers(lines []string, oldText, newText string) []string {
	oldNoNL, newNoNL := noTrailingNewline(oldText), noTrailingNewline(newText)
	if !oldNoNL && !newNoNL {
		return lines
	}
	oldTotal, newTotal := lineCount(oldText), lineCount(newText)
	out := make([]string, 0, len(lines)+2)
	oldSeen, newSeen, inHunk := 0, 0, false
	for _, line := range lines {
		out = append(out, line)
		if strings.HasPrefix(line, "@@") {
			inHunk = true
			oldSeen, newSeen = hunkStarts(line)
			continue
		}
		if !inHunk || line == "" {
			continue // file headers ---/+++ before the first hunk
		}
		oldFinal, newFinal := false, false
		if oldNoNL && (line[0] == '-' || line[0] == ' ') {
			oldFinal = oldSeen+1 == oldTotal
			oldSeen++
		}
		if newNoNL && (line[0] == '+' || line[0] == ' ') {
			newFinal = newSeen+1 == newTotal
			newSeen++
		}
		if oldFinal || newFinal {
			out = append(out, "\\ No newline at end of file")
		}
	}
	return out
}

// hunkStarts returns the side counters implied by a hunk header: "@@ -2,3 +4,5 @@"
// skips one old and three new lines before the first emitted line.
func hunkStarts(line string) (int, int) {
	fields := strings.Fields(line)
	oldStart, newStart := 1, 1
	if len(fields) >= 2 {
		oldStart = rangeStart(fields[1])
	}
	if len(fields) >= 3 {
		newStart = rangeStart(fields[2])
	}
	return oldStart - 1, newStart - 1
}

func rangeStart(s string) int {
	if i := strings.IndexByte(s, ','); i >= 0 {
		s = s[:i]
	}
	s = strings.TrimLeft(s, "-+")
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 {
		return 1
	}
	return n
}

func noTrailingNewline(text string) bool { return text != "" && !strings.HasSuffix(text, "\n") }

func lineCount(text string) int {
	if text == "" {
		return 0
	}
	n := strings.Count(text, "\n")
	if !strings.HasSuffix(text, "\n") {
		n++
	}
	return n
}

func diffLines(text string) []string {
	if text == "" {
		return nil
	}
	lines := strings.Split(text, "\n")
	if strings.HasSuffix(text, "\n") {
		lines = lines[:len(lines)-1]
	}
	for i := range lines {
		lines[i] += "\n"
	}
	return lines
}

func oldLabel(path string) string {
	if path == "" {
		return "/dev/null"
	}
	return "a/" + path
}

func newLabel(path string) string {
	if path == "" {
		return "/dev/null"
	}
	return "b/" + path
}
