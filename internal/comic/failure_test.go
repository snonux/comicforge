package comic

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"git.buetow.org/comicforge/internal/provider"
)

// hookTTSProvider records requests and calls hook before each result.
type hookTTSProvider struct {
	languages []string
	hook      func(context.Context) error
}

func (p *hookTTSProvider) Name() string       { return "hook-tts" }
func (p *hookTTSProvider) IsAvailable() error { return nil }
func (p *hookTTSProvider) GenerateAudio(ctx context.Context, req provider.SpeechRequest) error {
	p.languages = append(p.languages, req.Language)
	if p.hook != nil {
		return p.hook(ctx)
	}
	return os.WriteFile(req.OutputFile, []byte("mp3"), 0o644)
}

// Ctrl-C is not a failed optional output: reporting success would hide that the comic
// is unfinished.
func TestRunReportsCancellationOfOptionalOutputs(t *testing.T) {
	for _, stage := range []string{"pdf", "narration"} {
		t.Run(stage, func(t *testing.T) {
			root, batch := identityBatch(t)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			interrupt := func(ctx context.Context) error {
				cancel()
				return ctx.Err()
			}
			r := identityRunner(t, root, "Горска тайна", "история", "chosen", &identityImageProvider{})
			if stage == "pdf" {
				r.pdfAssembler = funcPDFAssembler{fn: func(ctx context.Context, _, _ string, _ []string, _ PDFAssembleOptions) (string, error) {
					return "", interrupt(ctx)
				}}
			} else {
				r.config.NarrateEnabled = true
				r.narrator = NewNarrator(&NarratorConfig{MainProvider: &hookTTSProvider{hook: interrupt}, Prompts: fakePromptRenderer{}, AudioMixer: copyMixer{}})
			}
			if err := r.Run(ctx, batch); !errors.Is(err, context.Canceled) {
				t.Fatalf("Run() error = %v, want context.Canceled", err)
			}
		})
	}
}

func TestFailedOptionalOutputsOnlyWarn(t *testing.T) {
	root, batch := identityBatch(t)
	r := identityRunner(t, root, "Горска тайна", "история", "chosen", &identityImageProvider{})
	r.pdfAssembler = funcPDFAssembler{fn: func(context.Context, string, string, []string, PDFAssembleOptions) (string, error) {
		return "", errors.New("convert is missing")
	}}
	r.config.NarrateEnabled = true
	broken := &hookTTSProvider{hook: func(context.Context) error { return errors.New("no voice") }}
	r.narrator = NewNarrator(&NarratorConfig{MainProvider: broken, Prompts: fakePromptRenderer{}, AudioMixer: copyMixer{}})
	if err := r.Run(context.Background(), batch); err != nil {
		t.Fatalf("Run() error = %v, want only warnings", err)
	}
	if _, err := os.Stat(ttsPlaceholderPath("chosen", comicAssetsDir(root, "chosen"))); err != nil {
		t.Fatalf("the note about missing narration must be written: %v", err)
	}
}

func TestResumeNarratesInTheSavedLanguage(t *testing.T) {
	root, batch := identityBatch(t)
	first := identityRunner(t, root, "Горска тайна", "история", "chosen", &identityImageProvider{})
	if err := first.Run(context.Background(), batch); err != nil {
		t.Fatal(err)
	}
	tts := &hookTTSProvider{}
	resumed := resumeRunner(root, fakeTextProvider{text: "описание"}, &flakyImageProvider{}, func(cfg *RunnerConfig) {
		cfg.Language, cfg.Script = "English", "Latin"
		cfg.NarrateEnabled, cfg.MainTTSProvider, cfg.AudioMixer = true, tts, copyMixer{}
	})
	if err := resumed.Resume(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(tts.languages) == 0 {
		t.Fatal("nothing was narrated")
	}
	for _, language := range tts.languages {
		if language != "Bulgarian" {
			t.Fatalf("narration languages = %q, want the comic's own Bulgarian", tts.languages)
		}
	}
}

// brokenOffMixer writes part of the final file and then fails, like a killed ffmpeg.
type brokenOffMixer struct{ copyMixer }

func (brokenOffMixer) ConvertToStereo(_ context.Context, _, out string) error {
	return errors.Join(os.WriteFile(out, []byte("half"), 0o644), errors.New("killed"))
}

func TestFailedNarrationLeavesNoPartialFile(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "story.mp3")
	n := NewNarrator(&NarratorConfig{MainProvider: &hookTTSProvider{}, Prompts: fakePromptRenderer{}, AudioMixer: brokenOffMixer{}})
	narrate := func() string {
		t.Helper()
		if err := n.Narrate(context.Background(), "история", out); err == nil {
			t.Fatal("Narrate() error = nil, want the conversion failure")
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, entry := range entries {
			names = append(names, entry.Name())
		}
		return strings.Join(names, " ")
	}
	if got := narrate(); got != "" {
		t.Fatalf("files after a failed narration = %q, want none", got)
	}
	if err := os.WriteFile(out, []byte("earlier narration"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := narrate(); got != "story.mp3" {
		t.Fatalf("files = %q, want only the earlier narration", got)
	}
	if data, err := os.ReadFile(out); err != nil || string(data) != "earlier narration" {
		t.Fatalf("earlier narration = %q, %v; want it untouched", data, err)
	}
}

func TestUnusableBlurbLeavesTheBoxEmpty(t *testing.T) {
	for name, blurb := range map[string]string{"wrong script": "тайната на DNA", "empty": " ", "leaked prompt": "required words"} {
		t.Run(name, func(t *testing.T) {
			prompts := &recordingPromptRenderer{}
			a := NewArtist(&ArtistConfig{
				ImageProvider: fakeImageProvider{t: t}, TextProvider: fakeTextProvider{text: blurb},
				Prompts: prompts, OutputDir: t.TempDir(), StoryPages: 1,
			})
			stubArtistSeams(a)
			if _, err := a.DrawComicPages(context.Background(), "история", "библия", "slug", nil, nil); err != nil {
				t.Fatalf("DrawComicPages() error = %v, want the comic without a blurb", err)
			}
			last := prompts.calls[len(prompts.calls)-1]
			if last.name != backCoverPromptTemplate || last.data["BlurbBox"] != blurbBoxInstruction("") {
				t.Fatalf("last prompt = %s with box %q, want a back cover without text", last.name, last.data["BlurbBox"])
			}
		})
	}
}

// installTesseract puts a stand-in for tesseract on PATH.
func installTesseract(t *testing.T, script string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "tesseract"), []byte("#!/bin/sh\n"+script+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestValidateImagePromptLeakage(t *testing.T) {
	for _, tt := range []struct{ name, script, comicScript, want string }{
		{"clean", "echo hello", "Cyrillic", ""},
		{"leaked marker", "echo Mandatory Panel Layout", "Latin", "leakage marker"},
		{"English word in Cyrillic comic", "echo the panel", "Cyrillic", "English leakage word"},
		{"English word in English comic", "echo the panel", "Latin", ""},
		// The checker broke, not the page, and the page is already paid for.
		{"broken checker", "echo no eng data >&2; exit 1", "Cyrillic", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			installTesseract(t, tt.script)
			err := validateImagePromptLeakage(context.Background(), "page.png", "cover", tt.comicScript)
			if tt.want == "" && err != nil || tt.want != "" && (err == nil || !strings.Contains(err.Error(), tt.want)) {
				t.Fatalf("error = %v, want %q", err, tt.want)
			}
		})
	}
	t.Run("canceled", func(t *testing.T) {
		installTesseract(t, "exec sleep 10")
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if err := validateImagePromptLeakage(ctx, "page.png", "cover", "Latin"); !errors.Is(err, context.Canceled) {
			t.Fatalf("error = %v, want context.Canceled", err)
		}
	})
}

func TestTextSnippetKeepsWholeLetters(t *testing.T) {
	long := "a" + strings.Repeat("я", 300)
	if got := compactTextSnippet(long); !utf8.ValidString(got) || !strings.HasSuffix(got, "...") {
		t.Fatalf("snippet = %q, want shortened valid UTF-8", got)
	}
	if got := compactTextSnippet(" a \n b "); got != "a b" {
		t.Fatalf("snippet = %q, want %q", got, "a b")
	}
}
