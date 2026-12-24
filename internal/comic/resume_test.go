package comic

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"git.buetow.org/comicforge/internal/provider"
)

// flakyImageProvider fails every request after the first okCalls.
type flakyImageProvider struct {
	okCalls int
	files   []string
}

func (p *flakyImageProvider) Name() string       { return "flaky-image" }
func (p *flakyImageProvider) IsAvailable() error { return nil }
func (p *flakyImageProvider) GenerateImage(_ context.Context, req provider.ImageRequest) error {
	if len(p.files) >= p.okCalls {
		return provider.Permanent(errors.New("out of credit"))
	}
	p.files = append(p.files, filepath.Base(req.OutputFile))
	return os.WriteFile(req.OutputFile, []byte("png"), 0o644)
}

func resumeRunner(root string, text provider.TextProvider, images provider.ImageProvider, change func(*RunnerConfig)) *Runner {
	cfg := &RunnerConfig{
		TextProvider: text, ImageProvider: images, Prompts: fakePromptRenderer{},
		OutputDir: root, Slug: "chosen", StoryPages: 2, PanelsPerPage: 1, GalleryPages: 1,
		CharacterSheet: true, AspectRatio: "2:3",
		PDFAssembler: funcPDFAssembler{fn: func(_ context.Context, dir, slug string, _ []string, _ PDFAssembleOptions) (string, error) {
			path := filepath.Join(dir, slug+".pdf")
			return path, os.WriteFile(path, []byte("pdf"), 0o644)
		}},
	}
	if change != nil {
		change(cfg)
	}
	r := NewRunner(cfg)
	stubRunnerArtistSeams(r)
	return r
}

func TestResumeFinishesInterruptedComicWithoutNewStory(t *testing.T) {
	root, batch := identityBatch(t)
	bundle := strings.Join([]string{"история", storyBibleSeparator, "библия", storyTitleSeparator, "Заглавие", storyPanelSeparator, "P1-A: а", "P2-A: б"}, "\n")
	first := &flakyImageProvider{okCalls: 3}
	err := resumeRunner(root, &scriptedTextProvider{responses: []string{bundle, "описание"}}, first, nil).Run(context.Background(), batch)
	if err == nil || !strings.Contains(err.Error(), "out of credit") {
		t.Fatalf("Run() error = %v, want the provider failure", err)
	}

	if err = os.RemoveAll(comicsPDFDir(root)); err != nil { // resuming must recreate it
		t.Fatal(err)
	}

	// The second run uses other defaults and a text model that would write another
	// story. Neither may matter.
	second := &flakyImageProvider{okCalls: 100}
	resumed := resumeRunner(root, fakeTextProvider{text: "друго"}, second, func(cfg *RunnerConfig) {
		cfg.StoryPages, cfg.GalleryPages, cfg.AspectRatio, cfg.Style = 9, 9, "16:9", "другият стил"
	})
	if err = resumed.Resume(context.Background()); err != nil {
		t.Fatalf("Resume() error = %v", err)
	}
	if got, want := strings.Join(first.files, " "), "chosen_character_sheet.png chosen_cover.png chosen_page_1.png"; got != want {
		t.Fatalf("first run drew %q, want %q", got, want)
	}
	if got, want := strings.Join(second.files, " "), "chosen_page_2.png chosen_gallery_1.png chosen_back.png"; got != want {
		t.Fatalf("resume drew %q, want only the missing pages %q", got, want)
	}
	story, err := os.ReadFile(filepath.Join(comicAssetsDir(root, "chosen"), "chosen_story.txt"))
	if err != nil || strings.TrimSpace(string(story)) != "история" {
		t.Fatalf("story = %q, %v; want the original", story, err)
	}
	if _, err := os.Stat(filepath.Join(comicsPDFDir(root), "chosen.pdf")); err != nil {
		t.Fatal(err)
	}
}

func TestResumeRejectsUnusableDestinations(t *testing.T) {
	root := t.TempDir()
	r := resumeRunner(root, fakeTextProvider{}, &flakyImageProvider{}, nil)
	if err := r.Resume(context.Background()); err == nil || !strings.Contains(err.Error(), "nothing to resume") {
		t.Fatalf("Resume() error = %v, want nothing to resume", err)
	}
	dir, err := NewFSAssetStore().EnsureAssetsDir(root, "chosen")
	if err != nil {
		t.Fatal(err)
	}
	for content, want := range map[string]string{"{broken": "decode", `{"Version":99}`: "version 99"} {
		if err := os.WriteFile(filepath.Join(dir, storyBundleFile), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := r.Resume(context.Background()); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("Resume() with %q error = %v, want %q", content, err, want)
		}
	}
	r.config.Slug = " "
	if err := r.Resume(context.Background()); err == nil || !strings.Contains(err.Error(), "slug") {
		t.Fatalf("Resume() error = %v, want missing slug", err)
	}
}

func TestPermanentFailureIsNotRetried(t *testing.T) {
	calls := 0
	a := newRetryTestArtist(t, func(context.Context) error {
		calls++
		return provider.Permanent(errors.New("API key not valid"))
	})
	a.sleep = func(context.Context, time.Duration) error {
		t.Fatal("a permanent failure must not wait for a retry")
		return nil
	}
	err := a.generateWithRetry(context.Background(), provider.ImageRequest{Prompt: "p", OutputFile: "unused.png"}, "cover")
	if calls != 1 || err == nil || !strings.Contains(err.Error(), "API key not valid") {
		t.Fatalf("calls = %d, error = %v; want one call and the cause", calls, err)
	}
}

func TestCharacterSheetIsPinnedAsReference(t *testing.T) {
	images := &refTrackingImageProvider{t: t}
	a := NewArtist(&ArtistConfig{
		ImageProvider: images, Prompts: fakePromptRenderer{}, OutputDir: t.TempDir(),
		CharacterSheet: true, StoryPages: 2, GalleryPages: 1,
	})
	stubArtistSeams(a)
	paths, err := a.DrawComicPages(context.Background(), "история", "библия", "slug", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Sheet, cover, two story pages, gallery, back.
	want := []int{0, 1, 2, 3, 3, 3}
	if len(images.referenceCounts) != len(want) {
		t.Fatalf("reference counts = %v, want %v", images.referenceCounts, want)
	}
	for i := range want {
		if images.referenceCounts[i] != want[i] {
			t.Fatalf("reference counts = %v, want %v", images.referenceCounts, want)
		}
	}
	if len(paths) != 5 || strings.Contains(strings.Join(paths, " "), "character_sheet") {
		t.Fatalf("pages = %v, want five without the character sheet", paths)
	}
}

// sheetFailingProvider fails only for the character sheet.
type sheetFailingProvider struct {
	fakeImageProvider
	err error
}

func (p sheetFailingProvider) GenerateImage(ctx context.Context, req provider.ImageRequest) error {
	if strings.Contains(req.OutputFile, "character_sheet") {
		return p.err
	}
	return p.fakeImageProvider.GenerateImage(ctx, req)
}

func TestCharacterSheetFailure(t *testing.T) {
	for _, permanent := range []bool{false, true} {
		failure := errors.New("sheet blocked")
		if permanent {
			failure = provider.Permanent(failure)
		}
		a := NewArtist(&ArtistConfig{
			ImageProvider: sheetFailingProvider{fakeImageProvider{t: t}, failure},
			Prompts:       fakePromptRenderer{}, OutputDir: t.TempDir(), CharacterSheet: true, StoryPages: 1,
		})
		stubArtistSeams(a)
		paths, err := a.DrawComicPages(context.Background(), "история", "библия", "slug", nil, nil)
		if permanent && err == nil {
			t.Fatal("a permanent failure must stop before more requests are sent")
		}
		if !permanent && (err != nil || len(paths) != 3) {
			t.Fatalf("paths = %v, error = %v; want the comic without a sheet", paths, err)
		}
	}
}

// copyMixer stands in for ffmpeg.
type copyMixer struct{}

func (copyMixer) ConcatenateMP3s(_ context.Context, _ []string, out, _ string) error {
	return os.WriteFile(out, []byte("mp3"), 0o644)
}
func (copyMixer) ConvertToStereo(_ context.Context, _, out string) error {
	return os.WriteFile(out, []byte("mp3"), 0o644)
}
func (copyMixer) MixAmbientMusic(_ context.Context, _, out, _ string) error {
	return os.WriteFile(out, []byte("mp3"), 0o644)
}

func TestNarrationRemovesOutdatedNote(t *testing.T) {
	dir := t.TempDir()
	r := resumeRunner(dir, nil, &flakyImageProvider{}, func(cfg *RunnerConfig) {
		cfg.MainTTSProvider, cfg.AudioMixer = fakeTTSProvider{}, copyMixer{}
	})
	if err := r.assetStore.SaveTTSPlaceholder("chosen", dir); err != nil {
		t.Fatal(err)
	}
	if err := r.handleNarration(context.Background(), "история", "chosen", dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(ttsPlaceholderPath("chosen", dir)); !os.IsNotExist(err) {
		t.Fatalf("the note must be gone after a successful narration, stat error = %v", err)
	}
}

func TestExplicitStyleIsNotMadePhotorealisticAtRandom(t *testing.T) {
	t.Parallel()

	yes := true
	for _, tt := range []struct {
		name string
		cfg  RunnerConfig
		want string
	}{
		{"style alone", RunnerConfig{Style: "watercolor", RealisticWeight: 1}, styleModeComic},
		{"style with ultra flag", RunnerConfig{Style: "watercolor", UltraRealistic: &yes}, styleModeRealistic},
		{"no style", RunnerConfig{RealisticWeight: 1}, styleModeRealistic},
		{"restored mode", RunnerConfig{Style: "photo", StyleMode: styleModeRealistic}, styleModeRealistic},
	} {
		if got := tt.cfg.resolveStyleMode(); got != tt.want {
			t.Errorf("%s: mode = %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestCoverUsesStoryTitle(t *testing.T) {
	r := resumeRunner(t.TempDir(), fakeTextProvider{text: "описание"}, &flakyImageProvider{okCalls: 100}, nil)
	result := GenerateResult{StoryText: "история", Bible: "библия", Title: "Пазителите на фара"}
	root := t.TempDir()
	if _, err := r.assetStore.PrepareOutputDirs(root, "chosen"); err != nil {
		t.Fatal(err)
	}
	if err := r.produce(context.Background(), root, "chosen", result, nil); err != nil {
		t.Fatal(err)
	}
	cover := r.artist.pageJobs("история", "", "", "", "chosen", nil, nil)[0]
	if cover.data["Title"] != result.Title || !strings.HasPrefix(cover.lettering, result.Title) {
		t.Fatalf("cover data = %v, lettering = %q; want the story title in both", cover.data, cover.lettering)
	}
}
