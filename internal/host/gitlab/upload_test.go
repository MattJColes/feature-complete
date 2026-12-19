package gitlab

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/render"
	"github.com/MattJColes/feature-complete/internal/host/evidencestore"
)

func TestProjectUpload(t *testing.T) {
	gif := []byte("GIF89a")
	hash := fmt.Sprintf("%x", sha256.Sum256(gif))
	name := hash + ".gif"
	path := "/uploads/0123456789abcdef0123456789abcdef/" + name
	for _, reply := range []string{path, "https://other.example" + path, "//other.example" + path, path + "?url=other", path + "/../x", path + "%0a", strings.Replace(path, name, "other.gif", 1)} {
		t.Run(reply, func(t *testing.T) {
			g := fixture(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "POST" || r.URL.EscapedPath() != "/api/v4/projects/group%2Fsub%2Fdemo/uploads" || r.Header.Get("PRIVATE-TOKEN") != "fixture" {
					t.Error("wrong project upload")
				}
				file, h, err := r.FormFile("file")
				if err != nil {
					t.Error(err)
					return
				}
				defer file.Close()
				data, err := io.ReadAll(file)
				if err != nil || string(data) != string(gif) || h.Filename != name || h.Header.Get("Content-Type") != "image/gif" {
					t.Error("incorrect uploaded media")
				}
				if err := json.NewEncoder(w).Encode(map[string]string{"url": reply}); err != nil {
					t.Error(err)
				}
			})
			f := evidencestore.File{Item: contract.EvidenceItem{ID: "ev-1", SHA256: hash, MediaType: "image/gif", Size: int64(len(gif))}, Data: gif}
			links, err := g.Publish(t.Context(), "7", []evidencestore.File{f})
			if reply != path {
				if err == nil {
					t.Fatal("accepted foreign or unexpected upload")
				}
				return
			}
			if err != nil || links["ev-1"].URL != g.origin+"/group/sub/demo"+path {
				t.Fatalf("links %v, error %v", links, err)
			}
		})
	}
}

func TestUploadRejectsUntrustedBytes(t *testing.T) {
	g := fixture(t, func(_ http.ResponseWriter, _ *http.Request) { t.Error("unexpected upload") })
	if _, err := g.UploadEvidence(t.Context(), "x.gif", "image/gif", []byte("html")); err == nil {
		t.Fatal("accepted non-image")
	}
	if _, err := g.UploadEvidence(t.Context(), strings.Repeat("0", 64)+".gif", "image/gif", []byte("GIF89a")); err == nil {
		t.Fatal("accepted a name that does not match the content")
	}
	if _, err := g.Publish(t.Context(), "7", []evidencestore.File{{Item: contract.EvidenceItem{MediaType: "image/png", SHA256: "invalid"}}}); err == nil {
		t.Fatal("accepted corrupted media")
	}
}

func TestInlinePreviewAndArtifactFallback(t *testing.T) {
	dir := filepath.Join("..", "..", "..", "examples", "report")
	var report contract.Result
	var index contract.EvidenceIndex
	for path, dst := range map[string]any{"report.json": &report, "evidence/evidence.json": &index} {
		data, err := os.ReadFile(filepath.Join(dir, path))
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(data, dst); err != nil {
			t.Fatal(err)
		}
	}
	preview := index.Items[8]
	path := "/uploads/0123456789abcdef0123456789abcdef/" + preview.SHA256 + ".gif"
	uploads := 0
	g := fixture(t, func(w http.ResponseWriter, _ *http.Request) {
		uploads++
		fmt.Fprintf(w, `{"url":%q}`, path)
	})
	for _, store := range []evidencestore.EvidenceStore{g, evidencestore.Artifact{}} {
		opts, err := evidencestore.Publish(t.Context(), store, "7", dir, []contract.EvidenceItem{preview})
		if err != nil {
			t.Fatal(err)
		}
		opts.ReportURL = g.origin + "/report"
		md := render.Markdown(report, index, opts)
		if strings.Contains(md, "]("+g.origin+"/group/sub/demo"+path+")") != (store == g) ||
			!strings.Contains(md, "[full report]("+opts.ReportURL+")") || uploads != 1 {
			t.Fatalf("unexpected media for %T (%d uploads): %s", store, uploads, md)
		}
	}
}
