package image

import (
	"bytes"
	"image"
	"image/png"
	"math/rand/v2"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"git.buetow.org/comicforge/internal/provider"
)

func TestPrepareReference(t *testing.T) {
	t.Parallel()

	large := noisePNG(t, 2000, 1000)
	for _, tt := range []struct {
		name      string
		data      []byte
		edge      int
		wantWidth int
		wantMIME  string
	}{
		{"small image is untouched", mustPNGBytes(t), 1536, 1, "image/png"},
		{"large image is scaled", large, 500, 500, "image/jpeg"},
		{"heavy edit source keeps its resolution", large, 4096, 2000, "image/jpeg"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, mimeType := prepareReference(tt.data, tt.edge)
			cfg, _, err := image.DecodeConfig(bytes.NewReader(got))
			if err != nil || cfg.Width != tt.wantWidth || mimeType != tt.wantMIME {
				t.Fatalf("got width %d, %s, %v; want %d, %s", cfg.Width, mimeType, err, tt.wantWidth, tt.wantMIME)
			}
		})
	}
	if got, _ := prepareReference([]byte("not an image"), 10); string(got) != "not an image" {
		t.Fatal("undecodable references must pass through")
	}
}

func TestWritePNG(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	out := filepath.Join(dir, "page.png")
	if err := writePNG(out, mustJPEGBytes(t)); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(out)
	if err != nil || http.DetectContentType(data) != "image/png" {
		t.Fatalf("output must be PNG: %v", err)
	}
	if err = writePNG(filepath.Join(dir, "bad.png"), []byte("garbage")); err == nil {
		t.Fatal("expected an error for undecodable bytes")
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("directory holds %d entries, want only the finished page: %v", len(entries), err)
	}
}

func TestPixelSize(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct{ ratio, size, want string }{
		{"2:3", "1K", "832x1248"},
		{"16:9", "1K", "1280x720"},
		{"3:4", "2K", "1728x2304"},
		{"16:9", "4k", "3840x2160"},
		{"32:18", "4K", "3840x2160"},
		{"1:8", "4K", "480x3840"},
		{"2:3", "8K", ""},
		{"wide", "1K", ""},
		{"0:1", "1K", ""},
	} {
		got, err := pixelSize(tt.ratio, tt.size)
		if got != tt.want || (err == nil) != (tt.want != "") {
			t.Errorf("pixelSize(%q, %q) = %q, %v; want %q", tt.ratio, tt.size, got, err, tt.want)
		}
	}
}

func TestRequestPromptForEditsIsUnchanged(t *testing.T) {
	t.Parallel()

	req := provider.ImageRequest{Prompt: " fix the sign ", OutputFile: "x", References: [][]byte{{1}}, Edit: true}
	if got := requestPrompt(req); got != "fix the sign" {
		t.Fatalf("requestPrompt() = %q, want no identity-only note on an edit", got)
	}
	req.References = nil
	if err := checkRequest(req); !provider.IsPermanent(err) {
		t.Fatalf("an edit without a source must fail for good, got %v", err)
	}
}

// noisePNG builds an incompressible image, so its size exceeds the byte limit.
func noisePNG(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for i := range img.Pix {
		img.Pix[i] = byte(rand.IntN(256))
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
