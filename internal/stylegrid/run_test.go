package stylegrid

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeGridConfig(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("api:\n  google_api_key: test-key\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestShapedMontageOptions(t *testing.T) {
	t.Parallel()

	for ratio, height := range map[string]int{"16:9": 360, "2:3": 960, "1:1": 640} {
		opts, err := shapedMontageOptions(ratio, 27)
		if err != nil || opts.CellW != 640 || opts.CellH != height {
			t.Errorf("options for %s = %+v, %v; want 640x%d", ratio, opts, err, height)
		}
	}
}

func TestGridsRejectBadRatioBeforeGenerating(t *testing.T) {
	installMontageCommands(t, "")
	configPath, dir := writeGridConfig(t), t.TempDir()
	out := filepath.Join(dir, "grid.png")
	errs := map[string]error{
		"styles": Run(context.Background(), configPath, out, "scene", "wide"),
		"models": RunModels(context.Background(), ModelGridOptions{
			ConfigPath: configPath, OutPath: out, Scene: "scene", AspectRatio: "wide", Models: []string{"openai:model"},
		}),
	}
	for name, err := range errs {
		if err == nil || !strings.Contains(err.Error(), "aspect ratio") {
			t.Errorf("%s: error = %v, want the malformed ratio", name, err)
		}
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatalf("output = %v, %v; want nothing written", entries, err)
	}
}

// openai is known but not implemented, so this needs no network.
func TestRunModelsReportsWhenEveryModelFails(t *testing.T) {
	installMontageCommands(t, "")
	out := filepath.Join(t.TempDir(), "models.png")
	err := RunModels(context.Background(), ModelGridOptions{
		ConfigPath: writeGridConfig(t), OutPath: out, Scene: "scene", AspectRatio: "2:3",
		Models: []string{"openai:one", "openai:two"},
	})
	if err == nil || !strings.Contains(err.Error(), "one: ") || !strings.Contains(err.Error(), "two: ") {
		t.Fatalf("error = %v, want both failures", err)
	}
	if _, statErr := os.Stat(out); !os.IsNotExist(statErr) {
		t.Fatalf("grid stat = %v, want no grid", statErr)
	}
}
