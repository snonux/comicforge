package main

import (
	"context"
	"strings"
	"testing"

	"git.buetow.org/comicforge/internal/comic"
	"git.buetow.org/comicforge/internal/config"
	"git.buetow.org/comicforge/internal/provider"
)

// runWithRecorder executes the command with fake providers and returns what the runner saw.
func runWithRecorder(t *testing.T, args ...string) (*recordingRunner, *config.Config, error) {
	t.Helper()
	runner := &recordingRunner{}
	cfg := config.DefaultConfig()
	cfg.Models.Image = "configured-gemini-model"
	cmd := newRootCommandWithDeps(commandDeps{
		loadConfig:       func(string) (*config.Config, error) { return cfg, nil },
		newTextProvider:  func(*config.Config) (provider.TextProvider, error) { return noopProvider{}, nil },
		newImageProvider: func(*config.Config) (provider.ImageProvider, error) { return noopProvider{}, nil },
		newVisionProvider: func(*config.Config) (provider.VisionProvider, error) {
			return noopProvider{}, nil
		},
		newRunner: func(cfg *comic.RunnerConfig) comic.StoryRunner {
			runner.cfg = cfg
			return runner
		},
	})
	cmd.SetArgs(args)
	return runner, cfg, cmd.ExecuteContext(context.Background())
}

func (noopProvider) GenerateTextFromImage(context.Context, string, []byte) (string, error) {
	return `{"issues":[]}`, nil
}

func TestResumeFlag(t *testing.T) {
	runner, _, err := runWithRecorder(t, "--resume", "--slug", "demo")
	if err != nil || runner.resumes != 1 || runner.runs != 0 {
		t.Fatalf("resumes = %d, runs = %d, error = %v; want one resume", runner.resumes, runner.runs, err)
	}
	for want, args := range map[string][]string{
		"needs --slug":        {"--resume"},
		"cannot be combined":  {"--resume", "--slug", "demo", "--vocab", "words.txt"},
		"--vocab is required": {},
	} {
		if _, _, err := runWithRecorder(t, args...); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("args %v error = %v, want %q", args, err, want)
		}
	}
}

func TestArtworkFlags(t *testing.T) {
	runner, cfg, err := runWithRecorder(t, "--vocab", "words.txt", "--image-size", "4k")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Comic.ImageSize != "4K" || !runner.cfg.CharacterSheet || runner.cfg.VisionProvider == nil || runner.cfg.LetteringRetries != 2 {
		t.Fatalf("size = %q, runner = %+v; want 4K with sheet and proofreading on by default", cfg.Comic.ImageSize, runner.cfg)
	}
	runner, _, err = runWithRecorder(t, "--vocab", "words.txt", "--no-character-sheet", "--no-lettering-check")
	if err != nil || runner.cfg.CharacterSheet || runner.cfg.VisionProvider != nil {
		t.Fatalf("runner = %+v, %v; want sheet and proofreading off", runner.cfg, err)
	}
	if _, _, err := runWithRecorder(t, "--vocab", "words.txt", "--image-size", "huge"); err == nil {
		t.Fatal("expected an error for an unknown image size")
	}
}

func TestSwitchingImageProviderDropsForeignModel(t *testing.T) {
	for _, tt := range []struct {
		args []string
		want string
	}{
		{[]string{"--image-provider", "openrouter"}, ""},
		{[]string{"--image-provider", "openrouter", "--image-model", "vendor/model"}, "vendor/model"},
		{[]string{"--image-provider", "gemini"}, "configured-gemini-model"},
	} {
		_, cfg, err := runWithRecorder(t, append(tt.args, "--vocab", "words.txt")...)
		if err != nil || cfg.Models.Image != tt.want {
			t.Errorf("%v: model = %q, %v; want %q", tt.args, cfg.Models.Image, err, tt.want)
		}
	}
}

func TestAspectRatioFlagIsCheckedBeforeAnythingIsPaidFor(t *testing.T) {
	for _, mode := range [][]string{{"--vocab", "words.txt"}, {"--prompt", "a robot"}} {
		runner, _, err := runWithRecorder(t, append(mode, "--aspect-ratio", "wide")...)
		if err == nil || !strings.Contains(err.Error(), "aspect ratio") || runner.cfg != nil {
			t.Errorf("%v: error = %v, runner built = %t; want an early rejection", mode, err, runner.cfg != nil)
		}
	}
	runner, _, err := runWithRecorder(t, "--vocab", "words.txt", "--aspect-ratio", " 21:9 ")
	if err != nil || runner.cfg.AspectRatio != "21:9" {
		t.Fatalf("error = %v, runner = %+v; want ratio 21:9", err, runner.cfg)
	}
}

func TestSlugFlag(t *testing.T) {
	for _, bad := range []string{"a/b", "../x", `a\b`, ".", "..", "a\x00b", strings.Repeat("я", 101)} {
		runner, _, err := runWithRecorder(t, "--vocab", "words.txt", "--slug", bad)
		if err == nil || !strings.Contains(err.Error(), "--slug") || runner.cfg != nil {
			t.Errorf("slug %q: error = %v, runner built = %t; want an early rejection", bad, err, runner.cfg != nil)
		}
	}
	// Run and resume must agree on the directory, so both get the trimmed slug.
	for _, mode := range [][]string{{"--vocab", "words.txt"}, {"--resume"}} {
		runner, _, err := runWithRecorder(t, append(mode, "--slug", " горска-тайна.2 ")...)
		if err != nil || runner.cfg.Slug != "горска-тайна.2" {
			t.Errorf("%v: error = %v, runner = %+v; want the trimmed slug", mode, err, runner.cfg)
		}
	}
}
