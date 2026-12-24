package comic

import (
	"context"
	"image"
	"image/color"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"
)

// These tests run the real ImageMagick: only it can tell whether the options work.

// drawTestPage writes a small page. dpi > 0 is stored in the PNG, as some image models do.
func drawTestPage(t *testing.T, dpi int) string {
	t.Helper()
	if _, err := exec.LookPath("convert"); err != nil {
		t.Skip("ImageMagick convert not available")
	}
	path := filepath.Join(t.TempDir(), "page.png")
	args := []string{"-size", "120x160", "xc:#3060c0"}
	if dpi > 0 {
		args = append(args, "-units", "PixelsPerInch", "-density", strconv.Itoa(dpi))
	}
	if out, err := exec.Command("convert", append(args, path)...).CombinedOutput(); err != nil {
		t.Fatalf("draw test page: %v\n%s", err, out)
	}
	return path
}

// pdfPageSizes returns width and height of every page in points.
func pdfPageSizes(t *testing.T, path string) [][2]float64 {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var sizes [][2]float64
	for _, m := range regexp.MustCompile(`/MediaBox \[0 0 ([\d.]+) ([\d.]+)\]`).FindAllSubmatch(data, -1) {
		w, errW := strconv.ParseFloat(string(m[1]), 64)
		h, errH := strconv.ParseFloat(string(m[2]), 64)
		if errW != nil || errH != nil {
			t.Fatalf("unreadable page size %q", m[0])
		}
		sizes = append(sizes, [2]float64{w, h})
	}
	return sizes
}

func TestAssemblePageSizes(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		presentation string
		dpi          int
		w, h         float64
	}{
		{"none", 0, 120, 160},
		{"none", 300, 120, 160},
		{"print", 0, 595, 842},
		{"print", 300, 595, 842},
		{"book", 0, 595, 842},
		{"book", 300, 595, 842},
	} {
		t.Run(tt.presentation+"/"+strconv.Itoa(tt.dpi), func(t *testing.T) {
			t.Parallel()
			page := drawTestPage(t, tt.dpi)
			opts := PDFAssembleOptions{Density: 72, JPEGQuality: 80, Presentation: tt.presentation}
			pdf, err := NewImageMagickPDFAssembler().Assemble(context.Background(), t.TempDir(), "comic", []string{page, page}, opts)
			if err != nil {
				t.Fatal(err)
			}
			sizes := pdfPageSizes(t, pdf)
			if len(sizes) != 2 {
				t.Fatalf("page sizes = %v, want two pages", sizes)
			}
			for _, size := range sizes {
				if math.Abs(size[0]-tt.w) > 1 || math.Abs(size[1]-tt.h) > 1 {
					t.Fatalf("page sizes = %v, want about %.0fx%.0f points", sizes, tt.w, tt.h)
				}
			}
		})
	}
}

func decodeTestImage(t *testing.T, path string) image.Image {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	img, _, err := image.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func assertColorNear(t *testing.T, img image.Image, x, y int, want color.RGBA) {
	t.Helper()
	r, g, b, _ := img.At(x, y).RGBA()
	got := [3]int{int(r >> 8), int(g >> 8), int(b >> 8)}
	for i, w := range [3]int{int(want.R), int(want.G), int(want.B)} {
		if d := got[i] - w; d < -12 || d > 12 {
			t.Fatalf("color at %d,%d = %v, want about %v", x, y, got, want)
		}
	}
}

func TestPrintFrameAddsMatte(t *testing.T) {
	t.Parallel()

	page, dst := drawTestPage(t, 0), filepath.Join(t.TempDir(), "frame.png")
	if err := NewImageMagickPDFAssembler().renderPrintFrame(context.Background(), page, dst); err != nil {
		t.Fatal(err)
	}
	img := decodeTestImage(t, dst)
	size := img.Bounds().Size()
	if size.X <= 120 || size.Y <= 160 {
		t.Fatalf("frame = %v, want room for a border", size)
	}
	assertColorNear(t, img, 0, 0, color.RGBA{R: 0xf4, G: 0xef, B: 0xe6})
	assertColorNear(t, img, size.X/2, size.Y/2, color.RGBA{R: 0x30, G: 0x60, B: 0xc0})
}

func TestBookFrameTiltsAndAddsPageEdge(t *testing.T) {
	t.Parallel()

	a, page := NewImageMagickPDFAssembler(), drawTestPage(t, 0)
	for index := range 2 { // even and odd pages tilt in opposite directions
		dir := t.TempDir()
		dst := filepath.Join(dir, "frame.png")
		if err := a.renderBookFrame(context.Background(), page, dst, dir, index); err != nil {
			t.Fatal(err)
		}
		img := decodeTestImage(t, dst)
		size := img.Bounds().Size()
		if size.X <= 150 || size.Y <= 200 {
			t.Fatalf("frame = %v, want the enlarged and tilted page", size)
		}
		// The page edge runs from paper color at the top to shadow at the bottom.
		assertColorNear(t, img, size.X-2, 1, color.RGBA{R: 0xdd, G: 0xd7, B: 0xcd})
		assertColorNear(t, img, size.X-2, size.Y-2, color.RGBA{R: 0x2c, G: 0x29, B: 0x26})
	}
}
