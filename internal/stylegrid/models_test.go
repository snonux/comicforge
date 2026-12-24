package stylegrid

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseModelSpecs(t *testing.T) {
	t.Parallel()

	specs, err := parseModelSpecs([]string{" Gemini:gemini-nano-banana-3 ", "openrouter:vendor/model:free"})
	if err != nil {
		t.Fatal(err)
	}
	want := []modelSpec{{"gemini", "gemini-nano-banana-3"}, {"openrouter", "vendor/model:free"}}
	for i := range want {
		if specs[i] != want[i] {
			t.Fatalf("specs = %v, want %v", specs, want)
		}
	}
	for _, bad := range [][]string{nil, {"gemini"}, {":model"}, {"gemini:"}} {
		if _, err := parseModelSpecs(bad); err == nil {
			t.Errorf("parseModelSpecs(%q) must fail", bad)
		}
	}
}

func TestModelMontageOptionsMatchImageShape(t *testing.T) {
	t.Parallel()

	opts, err := modelMontageOptions("2:3", 5)
	if err != nil || opts.CellW != 640 || opts.CellH != 960 || opts.TileX != 3 {
		t.Fatalf("options = %+v, %v", opts, err)
	}
	if _, err := modelMontageOptions("wide", 1); err == nil {
		t.Fatal("expected an error for a malformed ratio")
	}
}

func TestAssembleModelGridKeepsFailedModelsVisible(t *testing.T) {
	logPath, _ := installMontageCommands(t, "")
	dir := t.TempDir()
	good := filepath.Join(dir, "good.png")
	if err := os.WriteFile(good, []byte("raw"), 0o600); err != nil {
		t.Fatal(err)
	}
	specs := []modelSpec{{"gemini", "a"}, {"openrouter", "b"}}
	out := filepath.Join(dir, "grid.png")
	results := []modelResult{{path: good, elapsed: time.Second}, {err: errors.New("no credit")}}
	if err := assembleModelGrid(context.Background(), specs, results, out, defaultMontageOptions(2)); err != nil {
		t.Fatal(err)
	}
	// The fake convert reports the failure cell as "normalize": it takes no "(".
	assertCommandLog(t, logPath, "normalize\ncaption\nnormalize\nnormalize\ncaption\nmontage\n")

	results[0].err = errors.New("no key")
	err := assembleModelGrid(context.Background(), specs, results, out, defaultMontageOptions(2))
	if err == nil || !strings.Contains(err.Error(), "every model failed") {
		t.Fatalf("error = %v, want a failure when nothing was drawn", err)
	}
}
