package config

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"git.buetow.org/comicforge/internal/comic"
	"git.buetow.org/comicforge/internal/provider"
)

func TestLoadReturnsDefaultsWhenConfigMissing(t *testing.T) {
	cfg, err := Load("")
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if got, want := cfg.Provider.Text, provider.Gemini; got != want {
		t.Fatalf("Provider.Text = %q, want %q", got, want)
	}
	if got, want := cfg.PromptsDir, DefaultPromptsDir; got != want {
		t.Fatalf("PromptsDir = %q, want %q", got, want)
	}
}

func TestLoadReadsFileAndEnvOverrides(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	if err := os.WriteFile(configPath, []byte(strings.TrimSpace(`
provider:
  text: openai
  image: openai
  tts: openai
prompts_dir: ./custom-prompts
comic:
  story_pages: 7
  panels_per_page: 2
  aspect_ratio: "1:1"
  prompt_max_chars: 321
  page_max_retries: 2
  page_retry_base_seconds: 9
story:
  realistic_weight: 0.8
styles:
  comic:
    - custom comic
  realistic:
    - custom realistic
  cartoon:
    - custom cartoon
  action_90s:
    - custom 90s action
  manga:
    - custom manga
  horror:
    - custom horror
  watercolor:
    - custom watercolor
  pulp:
    - custom pulp
  mecha:
    - custom mecha
  pixel_art:
    - custom pixel art
  ink_wash:
    - custom ink wash
  clay:
    - custom clay
narration:
  chunk_words: 42
`)), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	t.Setenv("COMICFORGE_PROVIDER_TEXT", "gemini")

	cfg, err := Load(configPath)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if got, want := cfg.Provider.Text, provider.Gemini; got != want {
		t.Fatalf("Provider.Text = %q, want %q", got, want)
	}
	if got, want := cfg.Provider.Image, provider.OpenAI; got != want {
		t.Fatalf("Provider.Image = %q, want %q", got, want)
	}
	if got, want := cfg.Comic.StoryPages, 7; got != want {
		t.Fatalf("Comic.StoryPages = %d, want %d", got, want)
	}
	if got, want := cfg.Comic.PanelsPerPage, 2; got != want {
		t.Fatalf("Comic.PanelsPerPage = %d, want %d", got, want)
	}
	if got, want := cfg.Comic.AspectRatio, "1:1"; got != want {
		t.Fatalf("Comic.AspectRatio = %q, want %q", got, want)
	}
	if got, want := cfg.Comic.PromptMaxChars, 321; got != want {
		t.Fatalf("Comic.PromptMaxChars = %d, want %d", got, want)
	}
	if got, want := cfg.Comic.PageMaxRetries, 2; got != want {
		t.Fatalf("Comic.PageMaxRetries = %d, want %d", got, want)
	}
	if got, want := cfg.Comic.PageRetryBaseSeconds, 9; got != want {
		t.Fatalf("Comic.PageRetryBaseSeconds = %d, want %d", got, want)
	}
	if got, want := cfg.Story.RealisticWeight, 0.8; got != want {
		t.Fatalf("Story.RealisticWeight = %v, want %v", got, want)
	}
	if got, want := len(cfg.Styles["comic"]), 1; got != want || cfg.Styles["comic"][0] != "custom comic" {
		t.Fatalf("Styles[comic] = %#v, want %q", cfg.Styles["comic"], "custom comic")
	}
	if got, want := len(cfg.Styles["realistic"]), 1; got != want || cfg.Styles["realistic"][0] != "custom realistic" {
		t.Fatalf("Styles[realistic] = %#v, want %q", cfg.Styles["realistic"], "custom realistic")
	}
	if got, want := len(cfg.Styles["cartoon"]), 1; got != want || cfg.Styles["cartoon"][0] != "custom cartoon" {
		t.Fatalf("Styles[cartoon] = %#v, want %q", cfg.Styles["cartoon"], "custom cartoon")
	}
	if got, want := len(cfg.Styles["action_90s"]), 1; got != want || cfg.Styles["action_90s"][0] != "custom 90s action" {
		t.Fatalf("Styles[action_90s] = %#v, want %q", cfg.Styles["action_90s"], "custom 90s action")
	}
	if got, want := len(cfg.Styles["manga"]), 1; got != want || cfg.Styles["manga"][0] != "custom manga" {
		t.Fatalf("Styles[manga] = %#v, want %q", cfg.Styles["manga"], "custom manga")
	}
	if got, want := len(cfg.Styles["horror"]), 1; got != want || cfg.Styles["horror"][0] != "custom horror" {
		t.Fatalf("Styles[horror] = %#v, want %q", cfg.Styles["horror"], "custom horror")
	}
	if got, want := len(cfg.Styles["watercolor"]), 1; got != want || cfg.Styles["watercolor"][0] != "custom watercolor" {
		t.Fatalf("Styles[watercolor] = %#v, want %q", cfg.Styles["watercolor"], "custom watercolor")
	}
	if got, want := len(cfg.Styles["pulp"]), 1; got != want || cfg.Styles["pulp"][0] != "custom pulp" {
		t.Fatalf("Styles[pulp] = %#v, want %q", cfg.Styles["pulp"], "custom pulp")
	}
	if got, want := len(cfg.Styles["mecha"]), 1; got != want || cfg.Styles["mecha"][0] != "custom mecha" {
		t.Fatalf("Styles[mecha] = %#v, want %q", cfg.Styles["mecha"], "custom mecha")
	}
	if got, want := len(cfg.Styles["pixel_art"]), 1; got != want || cfg.Styles["pixel_art"][0] != "custom pixel art" {
		t.Fatalf("Styles[pixel_art] = %#v, want %q", cfg.Styles["pixel_art"], "custom pixel art")
	}
	if got, want := len(cfg.Styles["ink_wash"]), 1; got != want || cfg.Styles["ink_wash"][0] != "custom ink wash" {
		t.Fatalf("Styles[ink_wash] = %#v, want %q", cfg.Styles["ink_wash"], "custom ink wash")
	}
	if got, want := len(cfg.Styles["clay"]), 1; got != want || cfg.Styles["clay"][0] != "custom clay" {
		t.Fatalf("Styles[clay] = %#v, want %q", cfg.Styles["clay"], "custom clay")
	}
	if got, want := cfg.Narration.ChunkWords, 42; got != want {
		t.Fatalf("Narration.ChunkWords = %d, want %d", got, want)
	}
	if got, want := cfg.PromptsDir, "./custom-prompts"; got != want {
		t.Fatalf("PromptsDir = %q, want %q", got, want)
	}
}

func TestLoadAcceptsCustomStyleCategory(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	if err := os.WriteFile(configPath, []byte(strings.TrimSpace(`
styles:
  comic:
    - custom comic
  neon_noir:
    - neon glow noir
`)), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := Load(configPath)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if got, want := cfg.Styles["neon_noir"], []string{"neon glow noir"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Styles[neon_noir] = %#v, want %#v", got, want)
	}
	if got, want := cfg.Styles["comic"], []string{"custom comic"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Styles[comic] = %#v, want %#v", got, want)
	}
	// Built-in categories not listed in YAML should still come from defaults.
	if len(cfg.Styles["manga"]) == 0 {
		t.Fatal("Styles[manga] empty, want default merge")
	}
}

func TestDefaultConfigStylesMatchComicCatalog(t *testing.T) {
	cfg := DefaultConfig()
	want := comic.DefaultStyleLines()
	if !reflect.DeepEqual(map[string][]string(cfg.Styles), want) {
		t.Fatalf("DefaultConfig Styles drifted from comic.DefaultStyleLines()\ngot %#v\nwant %#v", cfg.Styles, want)
	}
}

func TestLoadFallsBackToGoogleAPIKeyEnv(t *testing.T) {
	t.Setenv("GOOGLE_API_KEY", "fallback-key")

	cfg, err := Load("")
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if got, want := cfg.GoogleAPIKey(), "fallback-key"; got != want {
		t.Fatalf("GoogleAPIKey() = %q, want %q", got, want)
	}
}

func TestLoadPrefersComicForgeGoogleAPIKeyEnv(t *testing.T) {
	t.Setenv("GOOGLE_API_KEY", "fallback-key")
	t.Setenv("COMICFORGE_API_GOOGLE_API_KEY", "comicforge-key")

	cfg, err := Load("")
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if got, want := cfg.GoogleAPIKey(), "comicforge-key"; got != want {
		t.Fatalf("GoogleAPIKey() = %q, want %q", got, want)
	}
}

func TestLoadOpenRouterKeyAndImageSize(t *testing.T) {
	t.Setenv("OPENROUTER_API_KEY", "fallback-key")
	t.Setenv("COMICFORGE_COMIC_IMAGE_SIZE", "4k")
	cfg, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.OpenRouterAPIKey() != "fallback-key" || cfg.ImageSize() != "4K" {
		t.Fatalf("key = %q, size = %q; want fallback key and normalized size", cfg.OpenRouterAPIKey(), cfg.ImageSize())
	}
	t.Setenv("COMICFORGE_API_OPENROUTER_API_KEY", "own-key")
	if cfg, err = Load(""); err != nil || cfg.OpenRouterAPIKey() != "own-key" {
		t.Fatalf("key = %q, %v; want the COMICFORGE_ variable to win", cfg.OpenRouterAPIKey(), err)
	}
	t.Setenv("COMICFORGE_COMIC_IMAGE_SIZE", "huge")
	if _, err = Load(""); err == nil {
		t.Fatal("expected an error for an unknown image size")
	}
}

func TestRenderPrompt(t *testing.T) {
	tmpDir := t.TempDir()
	cfg := DefaultConfig()
	cfg.PromptsDir = tmpDir

	if err := os.WriteFile(filepath.Join(tmpDir, "story.md"), []byte("{{.Word}} -> {{.Translation}}"), 0o644); err != nil {
		t.Fatalf("write prompt: %v", err)
	}

	got, err := cfg.RenderPrompt("story.md", map[string]string{
		"Word":        "ябълка",
		"Translation": "apple",
	})
	if err != nil {
		t.Fatalf("RenderPrompt() error = %v", err)
	}
	if got != "ябълка -> apple" {
		t.Fatalf("RenderPrompt() = %q, want %q", got, "ябълка -> apple")
	}
}

func TestRenderPromptFallsBackToEmbeddedTemplate(t *testing.T) {
	cfg := DefaultConfig()
	cfg.PromptsDir = t.TempDir()

	got, err := cfg.RenderPrompt("story_prompt.md", map[string]any{
		"Language":     "Bulgarian",
		"LanguageName": "български",
		"ScriptName":   "кирилица",
		"Genre":        "a mystery with a surprising twist",
		"Words":        "- ябълка\n- книга\n",
	})
	if err != nil {
		t.Fatalf("RenderPrompt() error = %v", err)
	}
	if !strings.Contains(got, "Write a story of about 250 words in български") {
		t.Fatalf("RenderPrompt() = %q, want embedded story prompt", got)
	}
}

func TestRenderPromptPrefersExternalTemplate(t *testing.T) {
	tmpDir := t.TempDir()
	cfg := DefaultConfig()
	cfg.PromptsDir = tmpDir

	if err := os.WriteFile(filepath.Join(tmpDir, "story_prompt.md"), []byte("external {{.Word}}"), 0o644); err != nil {
		t.Fatalf("write prompt: %v", err)
	}

	got, err := cfg.RenderPrompt("story_prompt.md", map[string]any{
		"Word": "override",
	})
	if err != nil {
		t.Fatalf("RenderPrompt() error = %v", err)
	}
	if got != "external override" {
		t.Fatalf("RenderPrompt() = %q, want %q", got, "external override")
	}
}

func TestRenderPromptMissingKeyReturnsError(t *testing.T) {
	tmpDir := t.TempDir()
	cfg := DefaultConfig()
	cfg.PromptsDir = tmpDir

	if err := os.WriteFile(filepath.Join(tmpDir, "story.md"), []byte("{{.Word}} -> {{.Translation}}"), 0o644); err != nil {
		t.Fatalf("write prompt: %v", err)
	}

	_, err := cfg.RenderPrompt("story.md", map[string]string{"Word": "ябълка"})
	if err == nil {
		t.Fatal("RenderPrompt() error = nil, want error")
	}
	if !strings.Contains(err.Error(), "render prompt") {
		t.Fatalf("RenderPrompt() error = %v, want wrapped render error", err)
	}
}

func TestEmbeddedPromptTemplatesRender(t *testing.T) {
	cfg := DefaultConfig()
	cfg.PromptsDir = t.TempDir()

	data := map[string]any{
		"Language":                "Bulgarian",
		"LanguageName":            "български",
		"Script":                  "Cyrillic",
		"ScriptName":              "кирилица",
		"Genre":                   "a mystery with a surprising twist",
		"Style":                   "cinematic realism",
		"PageFrame":               comic.DescribePageFrame("16:9"),
		"Theme":                   "mystery",
		"Prompt":                  "a robot reading a newspaper",
		"Words":                   "- ябълка\n- книга\n",
		"Bible":                   "Мира: млада жена, кафява коса, сини очи, червено палто.\n",
		"Title":                   "Пазителите на фара",
		"Subtitle":                "КомиксФордж Приключения",
		"StoryText":               "A short story teaser.",
		"RenderingRequirement":    "ULTRA-REALISTIC RENDERING",
		"RenderingRequirementEnd": "FINAL LOCK — PHOTOREALISM",
		"StoryBibleSeparator":     "---CHARACTER GUIDE---",
		"StoryTitleSeparator":     "---COMIC TITLE---",
		"StoryPanelSeparator":     "---PANEL SCRIPT---",
		"PageNum":                 1,
		"StoryPages":              7,
		"PanelsPerPage":           2,
		"TotalPages":              7,
		"TotalPanels":             14,
		"PanelLabelsText":         "A or B",
		"RequiredDialoguePanels":  1,
		"PanelLayout":             "MANDATORY PANEL LAYOUT — divide the image into exactly 2 distinct panels in a balanced two-panel layout.\n",
		"BlurbBox":                "правоъгълно текстово поле с кратък текст",
		"SeriesTitle":             "КомиксФордж Приключения",
		"Pose":                    "extreme close-up portrait",
		"GalleryNum":              1,
		"TotalGalleryPages":       5,
		"DINA4PDF":                false,
		"SourceText":              "Мира намира фара.",
		"Issues":                  []struct{ Seen, Expected string }{{"фра", "фар"}, {"ъгкл", ""}},
	}

	for _, name := range []string{
		"story_system.md",
		"story_prompt.md",
		"story_full_prompt.md",
		"bible_system.md",
		"blurb_system.md",
		"cover_prompt.md",
		"story_page_prompt.md",
		"gallery_page_prompt.md",
		"back_cover_prompt.md",
		"panel_script_prompt.md",
		"narrator_cinematic.md",
		"narrator_intro_system.md",
		"narrator_conclusion_system.md",
		"rendering_requirement.md",
		"rendering_requirement_end.md",
		"manual_prompt.md",
		"manual_title_prompt.md",
		"character_sheet_prompt.md",
		"lettering_check_prompt.md",
		"lettering_fix_prompt.md",
	} {
		t.Run(name, func(t *testing.T) {
			got, err := cfg.RenderPrompt(name, data)
			if err != nil {
				t.Fatalf("RenderPrompt() error = %v", err)
			}
			if strings.TrimSpace(got) == "" {
				t.Fatal("RenderPrompt() = empty string, want rendered prompt")
			}
		})
	}
}

func TestRenderPromptMissingTemplateReturnsError(t *testing.T) {
	cfg := DefaultConfig()
	cfg.PromptsDir = t.TempDir()

	_, err := cfg.RenderPrompt("missing_prompt.md", map[string]any{})
	if err == nil {
		t.Fatal("RenderPrompt() error = nil, want error")
	}
	if !strings.Contains(err.Error(), "read embedded prompt") {
		t.Fatalf("RenderPrompt() error = %v, want embedded read error", err)
	}
}

func TestLoadRejectsUnknownProvider(t *testing.T) {
	known := func(name string) bool {
		return name == provider.Gemini || name == provider.OpenAI
	}
	checks := WithProviderNameChecks(known, known, known)

	tests := []struct {
		name    string
		yaml    string
		wantErr string
	}{
		{
			name: "unknown text",
			yaml: `
provider:
  text: mystery
`,
			wantErr: "unknown text provider",
		},
		{
			name: "unknown image",
			yaml: `
provider:
  image: mystery
`,
			wantErr: "unknown image provider",
		},
		{
			name: "unknown tts",
			yaml: `
provider:
  tts: mystery
`,
			wantErr: "unknown TTS provider",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tmpDir := t.TempDir()
			configPath := filepath.Join(tmpDir, "config.yaml")
			if err := os.WriteFile(configPath, []byte(strings.TrimSpace(tc.yaml)), 0o644); err != nil {
				t.Fatalf("write config: %v", err)
			}

			_, err := Load(configPath, checks)
			if err == nil {
				t.Fatal("Load() error = nil, want error")
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("Load() error = %v, want %q", err, tc.wantErr)
			}
		})
	}
}

func TestLoadAcceptsKnownProvidersWhenChecksInjected(t *testing.T) {
	known := func(name string) bool {
		return name == provider.Gemini || name == provider.OpenAI
	}

	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	if err := os.WriteFile(configPath, []byte(strings.TrimSpace(`
provider:
  text: openai
  image: gemini
  tts: openai
`)), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := Load(configPath, WithProviderNameChecks(known, known, known))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if got, want := cfg.Provider.Text, provider.OpenAI; got != want {
		t.Fatalf("Provider.Text = %q, want %q", got, want)
	}
	if got, want := cfg.Provider.Image, provider.Gemini; got != want {
		t.Fatalf("Provider.Image = %q, want %q", got, want)
	}
	if got, want := cfg.Provider.TTS, provider.OpenAI; got != want {
		t.Fatalf("Provider.TTS = %q, want %q", got, want)
	}
}

func TestLoadSkipsProviderChecksWhenNotInjected(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	if err := os.WriteFile(configPath, []byte(strings.TrimSpace(`
provider:
  text: mystery
`)), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := Load(configPath)
	if err != nil {
		t.Fatalf("Load() error = %v, want nil when checks are not injected", err)
	}
	if got, want := cfg.Provider.Text, "mystery"; got != want {
		t.Fatalf("Provider.Text = %q, want %q", got, want)
	}
}

func TestHomeDirReturnsFallbackWhenResolutionFails(t *testing.T) {
	homeDir, err := resolveHomeDir(func() (string, error) {
		return "", errors.New("boom")
	})
	if err == nil {
		t.Fatal("resolveHomeDir() error = nil, want error")
	}
	if homeDir != "." {
		t.Fatalf("resolveHomeDir() homeDir = %q, want %q", homeDir, ".")
	}
}

func TestLoadChecksAspectRatio(t *testing.T) {
	for ratio, valid := range map[string]bool{
		"2:3": true, " 16:9 ": true, "": true,
		"banana": false, "16x9": false, "0:3": false, "-2:3": false, "2:3:4": false, "2 : 3": false,
	} {
		path := filepath.Join(t.TempDir(), "config.yaml")
		if err := os.WriteFile(path, []byte("comic:\n  aspect_ratio: \""+ratio+"\"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		cfg, err := Load(path)
		if (err == nil) != valid {
			t.Errorf("Load() with ratio %q error = %v, want valid = %t", ratio, err, valid)
		}
		if err == nil && cfg.Comic.AspectRatio != strings.TrimSpace(ratio) {
			t.Errorf("ratio = %q, want %q trimmed", cfg.Comic.AspectRatio, ratio)
		}
	}
}
