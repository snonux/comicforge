package comic

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"git.buetow.org/comicforge/internal/vocab"
)

const (
	storyBundleFile    = ".comicforge-story.json"
	storyBundleVersion = 1
)

// StoryBundle is everything needed to finish an interrupted comic without asking the
// story model again, which would write a different story and orphan the paid artwork.
type StoryBundle struct {
	Version  int
	Result   GenerateResult
	Entries  []vocab.WordEntry
	Settings StorySettings
}

// StorySettings are the choices that shape the artwork, including those picked at
// random. Providers, models and image size are left out on purpose, so a comic can be
// resumed on another provider after one fails.
type StorySettings struct {
	Style           string
	StyleMode       string
	Theme           string
	Language        string
	Script          string
	AspectRatio     string
	PDFPresentation string
	StoryPages      int
	GalleryPages    int
	PanelsPerPage   int
	PromptMaxChars  int
	CharacterSheet  bool
}

func (r *Runner) storyBundle(result GenerateResult, entries []vocab.WordEntry) StoryBundle {
	a := r.artist
	return StoryBundle{
		Version: storyBundleVersion,
		Result:  result,
		Entries: entries,
		Settings: StorySettings{
			Style:           a.style,
			StyleMode:       a.styleMode,
			Theme:           a.theme,
			Language:        a.language,
			Script:          a.script,
			AspectRatio:     a.aspectRatio,
			PDFPresentation: r.config.PDF.Presentation,
			StoryPages:      a.storyPages,
			GalleryPages:    a.galleryPages,
			PanelsPerPage:   a.panelsPerPage,
			PromptMaxChars:  a.promptMaxChars,
			CharacterSheet:  a.characterSheet,
		},
	}
}

// restore returns cfg with the stored settings in place of the configured ones.
func (s StorySettings) restore(cfg RunnerConfig) *RunnerConfig {
	cfg.Style = s.Style
	cfg.StyleMode = s.StyleMode
	cfg.Theme = s.Theme
	cfg.Language = s.Language
	cfg.Script = s.Script
	cfg.AspectRatio = s.AspectRatio
	cfg.PDF.Presentation = s.PDFPresentation
	cfg.StoryPages = s.StoryPages
	cfg.GalleryPages = s.GalleryPages
	cfg.PanelsPerPage = s.PanelsPerPage
	cfg.PromptMaxChars = s.PromptMaxChars
	cfg.CharacterSheet = s.CharacterSheet
	return &cfg
}

// SaveStoryBundle stores the bundle in the comic's assets directory.
func (s *FSAssetStore) SaveStoryBundle(outputRoot, slug string, bundle StoryBundle) error {
	data, err := json.MarshalIndent(bundle, "", "  ")
	if err != nil {
		return fmt.Errorf("encode story bundle: %w", err)
	}
	path := filepath.Join(comicAssetsDir(outputRoot, slug), storyBundleFile)
	if err := os.WriteFile(path, append(data, '\n'), 0o644); err != nil {
		return fmt.Errorf("write story bundle: %w", err)
	}
	return nil
}

// LoadStoryBundle reads the bundle of an earlier run.
func (s *FSAssetStore) LoadStoryBundle(outputRoot, slug string) (StoryBundle, error) {
	dir := comicAssetsDir(outputRoot, slug)
	data, err := os.ReadFile(filepath.Join(dir, storyBundleFile))
	if errors.Is(err, os.ErrNotExist) {
		return StoryBundle{}, fmt.Errorf("nothing to resume in %q: no saved story (check --slug and --output)", dir)
	}
	if err != nil {
		return StoryBundle{}, fmt.Errorf("read story bundle: %w", err)
	}
	var bundle StoryBundle
	if err := json.Unmarshal(data, &bundle); err != nil {
		return StoryBundle{}, fmt.Errorf("decode story bundle in %q: %w", dir, err)
	}
	if bundle.Version != storyBundleVersion {
		return StoryBundle{}, fmt.Errorf("story bundle in %q has unsupported version %d", dir, bundle.Version)
	}
	return bundle, nil
}
