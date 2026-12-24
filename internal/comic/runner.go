package comic

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"git.buetow.org/comicforge/internal/provider"
	"git.buetow.org/comicforge/internal/vocab"
)

// RunnerConfig holds orchestration settings for the comic pipeline.
type RunnerConfig struct {
	TextProvider          provider.TextProvider
	ImageProvider         provider.ImageProvider
	VisionProvider        provider.VisionProvider
	MainTTSProvider       provider.TTSProvider
	ConclusionTTSProvider provider.TTSProvider
	Prompts               PromptRenderer
	PDFAssembler          PDFAssembler
	AudioMixer            AudioMixer
	AssetStore            AssetStore
	OutputDir             string
	Style                 string
	StyleMode             string
	Theme                 string
	Genres                []string
	Language              string
	Script                string
	NarratorVoice         string
	Slug                  string
	NarrateEnabled        bool
	UltraRealistic        *bool
	RealisticWeight       float64
	Styles                map[string][]string
	AspectRatio           string
	PromptMaxChars        int
	PageMaxRetries        int
	PageRetryBase         time.Duration
	ChunkWords            int
	StoryPages            int
	GalleryPages          int
	PanelsPerPage         int
	CharacterSheet        bool
	LetteringRetries      int
	PDF                   PDFAssembleOptions
}

// Runner orchestrates the full pipeline.
type Runner struct {
	config       *RunnerConfig
	generator    *Generator
	artist       *Artist
	narrator     *Narrator
	pdfAssembler PDFAssembler
	assetStore   AssetStore
}

var _ StoryRunner = (*Runner)(nil)

// NewRunner wires together the generator, artist, and narrator.
func NewRunner(cfg *RunnerConfig) *Runner {
	r := &Runner{config: cfg}
	r.pdfAssembler = NewImageMagickPDFAssembler()
	r.assetStore = NewFSAssetStore()
	if cfg == nil {
		return r
	}
	if cfg.PDFAssembler != nil {
		r.pdfAssembler = cfg.PDFAssembler
	}
	if cfg.AssetStore != nil {
		r.assetStore = cfg.AssetStore
	}

	r.generator = NewGenerator(&GeneratorConfig{
		TextProvider:  cfg.TextProvider,
		Prompts:       cfg.Prompts,
		Language:      cfg.Language,
		Script:        cfg.Script,
		Theme:         cfg.Theme,
		Genres:        append([]string(nil), cfg.Genres...),
		StoryPages:    cfg.StoryPages,
		PanelsPerPage: cfg.PanelsPerPage,
	})
	r.artist = NewArtist(cfg.artistConfig(cfg.resolveStyleMode()))
	r.narrator = NewNarrator(cfg.narratorConfig())
	return r
}

// resolveStyleMode returns the style family. An explicit style is never combined with a
// random family: photorealistic instructions would contradict, and override, a style
// such as watercolor. Only the ultra-realistic flag can ask for that combination.
func (cfg *RunnerConfig) resolveStyleMode() string {
	if mode := strings.TrimSpace(cfg.StyleMode); mode != "" {
		return mode
	}
	if cfg.UltraRealistic == nil && strings.TrimSpace(cfg.Style) != "" {
		return styleModeComic
	}
	return pickStyleMode(cfg.UltraRealistic, cfg.Styles, cfg.RealisticWeight)
}

func (cfg *RunnerConfig) artistConfig(styleMode string) *ArtistConfig {
	return &ArtistConfig{
		ImageProvider:    cfg.ImageProvider,
		TextProvider:     cfg.TextProvider,
		VisionProvider:   cfg.VisionProvider,
		CharacterSheet:   cfg.CharacterSheet,
		LetteringRetries: cfg.LetteringRetries,
		Prompts:          cfg.Prompts,
		OutputDir:        cfg.OutputDir,
		Style:            cfg.Style,
		StyleMode:        styleMode,
		Styles:           cfg.Styles,
		Theme:            cfg.Theme,
		AspectRatio:      cfg.AspectRatio,
		Language:         cfg.Language,
		Script:           cfg.Script,
		UltraRealistic:   styleMode == styleModeRealistic,
		PromptMaxChars:   cfg.PromptMaxChars,
		PageMaxRetries:   cfg.PageMaxRetries,
		PageRetryBase:    cfg.PageRetryBase,
		StoryPages:       cfg.StoryPages,
		GalleryPages:     cfg.GalleryPages,
		PanelsPerPage:    cfg.PanelsPerPage,
		DINA4PDF:         IsDINA4ClassPDFPresentation(cfg.PDF.Presentation),
	}
}

func (cfg *RunnerConfig) narratorConfig() *NarratorConfig {
	return &NarratorConfig{
		TextProvider:       cfg.TextProvider,
		MainProvider:       cfg.MainTTSProvider,
		ConclusionProvider: cfg.ConclusionTTSProvider,
		Prompts:            cfg.Prompts,
		AudioMixer:         cfg.AudioMixer,
		VoiceName:          cfg.NarratorVoice,
		Language:           cfg.Language,
		Script:             cfg.Script,
		ChunkWords:         cfg.ChunkWords,
	}
}

// Run reads the batch file, generates a story, renders comic pages, and optionally narrates it.
func (r *Runner) Run(ctx context.Context, batchFile string) error {
	if err := r.checkConfigured(); err != nil {
		return err
	}
	if ctx == nil {
		ctx = context.Background()
	}
	dir := orDefault(r.config.OutputDir, ".")
	entries, result, err := r.loadBatchAndGenerate(ctx, batchFile)
	if err != nil {
		return err
	}
	slug := resolveComicSlug(result.Title, r.config.Slug)
	if _, err := r.assetStore.PrepareOutputDirs(dir, slug); err != nil {
		return err
	}
	if r.artist.style == "" {
		r.artist.style = pickStyle(r.artist.styles, r.artist.styleMode)
	}
	if err := r.claim(dir, slug, result, entries); err != nil {
		return err
	}
	// Saved before the first paid image, so any later failure can be resumed.
	if err := r.assetStore.SaveStoryBundle(dir, slug, r.storyBundle(result, entries)); err != nil {
		return err
	}
	if err := r.produce(ctx, dir, slug, result, entries); err != nil {
		fmt.Fprintf(os.Stderr, "The story and finished pages are saved. Continue with: comicforge --resume --slug %q --output %q\n", slug, dir)
		return err
	}
	return nil
}

// Resume finishes an interrupted comic from its saved story, drawing only the pages
// that are missing.
func (r *Runner) Resume(ctx context.Context) error {
	if err := r.checkConfigured(); err != nil {
		return err
	}
	if ctx == nil {
		ctx = context.Background()
	}
	slug := strings.TrimSpace(r.config.Slug)
	if slug == "" {
		return fmt.Errorf("resuming needs the slug of the interrupted comic")
	}
	dir := orDefault(r.config.OutputDir, ".")
	bundle, err := r.assetStore.LoadStoryBundle(dir, slug)
	if err != nil {
		return err
	}
	restored := NewRunner(bundle.Settings.restore(*r.config))
	restored.artist.sleep, restored.artist.validateImage = r.artist.sleep, r.artist.validateImage
	if err := restored.claim(dir, slug, bundle.Result, bundle.Entries); err != nil {
		return err
	}
	// The PDF directory may be gone, for example when only the assets were copied.
	if _, err := r.assetStore.PrepareOutputDirs(dir, slug); err != nil {
		return err
	}
	fmt.Printf("Resuming %q (slug: %s)\n", bundle.Result.Title, slug)
	return restored.produce(ctx, dir, slug, bundle.Result, bundle.Entries)
}

func (r *Runner) checkConfigured() error {
	if r == nil || r.config == nil {
		return fmt.Errorf("runner config is required")
	}
	if r.generator == nil || r.artist == nil {
		return fmt.Errorf("runner providers are not configured")
	}
	return nil
}

// claim reserves the destination, or verifies that it already holds this very comic.
func (r *Runner) claim(dir, slug string, result GenerateResult, entries []vocab.WordEntry) error {
	identity, err := r.comicIdentity(result, entries)
	if err != nil {
		return err
	}
	return r.assetStore.ClaimComicIdentity(dir, slug, identity)
}

// produce writes everything that follows from a finished story. A failed PDF or
// narration only warns, because the pages are the result that matters. Cancellation is
// always an error: the user stopped the run, and it must not look finished.
func (r *Runner) produce(ctx context.Context, dir, slug string, result GenerateResult, entries []vocab.WordEntry) error {
	assetsDir := comicAssetsDir(dir, slug)
	r.artist.outputDir = assetsDir
	r.artist.title = result.Title
	if err := r.persistTextArtifacts(result.StoryText, entries, slug, assetsDir); err != nil {
		return err
	}
	if err := r.renderPagesAndPDF(ctx, dir, slug, result, entries); err != nil {
		return err
	}
	if !r.config.NarrateEnabled {
		fmt.Println("Narration skipped (enable it with --narrate).")
		return nil
	}
	return r.handleNarration(ctx, result.StoryText, slug, assetsDir)
}

func (r *Runner) loadBatchAndGenerate(ctx context.Context, batchFile string) ([]vocab.WordEntry, GenerateResult, error) {
	entries, err := vocab.ReadVocabularyFile(batchFile)
	if err != nil {
		return nil, GenerateResult{}, fmt.Errorf("failed to read batch file: %w", err)
	}
	if len(entries) == 0 {
		return nil, GenerateResult{}, fmt.Errorf("batch file %q contains no words", batchFile)
	}

	fmt.Printf("Generating story for %d words...\n", len(entries))
	result, err := r.generator.GenerateFull(ctx, entries)
	if err != nil {
		return nil, GenerateResult{}, fmt.Errorf("story generation failed: %w", err)
	}
	return entries, result, nil
}

func resolveComicSlug(title, forcedSlug string) string {
	slug := slugify(title)
	if strings.TrimSpace(forcedSlug) != "" {
		slug = forcedSlug
		fmt.Printf("  Comic title: %q (slug forced: %s)\n", title, slug)
	} else if title != "" {
		fmt.Printf("  Comic title: %q (slug: %s)\n", title, slug)
	}
	return slug
}

func (r *Runner) renderPagesAndPDF(ctx context.Context, dir, slug string, result GenerateResult, entries []vocab.WordEntry) error {
	paths, err := r.artist.DrawComicPages(ctx, result.StoryText, result.Bible, slug, entries, result.PanelScript)
	if err != nil {
		return fmt.Errorf("comic page generation failed: %w", err)
	}
	for _, path := range paths {
		fmt.Printf("Comic page saved: %s\n", path)
	}
	if err = r.assetStore.CopyGalleryPNGs(comicsRootDir(dir), r.artist.outputDir); err != nil {
		fmt.Fprintf(os.Stderr, "Warning: could not copy gallery images to comics/gallery: %v\n", err)
	}
	if len(paths) == 0 {
		return nil
	}
	pdfPath, err := r.pdfAssembler.Assemble(ctx, comicsPDFDir(dir), slug, paths, r.config.PDF)
	if ctxErr := ctx.Err(); err != nil && ctxErr != nil {
		return fmt.Errorf("PDF assembly canceled: %w", ctxErr)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "Warning: PDF assembly failed: %v\n", err)
		return nil
	}
	fmt.Printf("Comic PDF saved: %s\n", pdfPath)
	return nil
}

// RunPrompt renders a single image from a direct user prompt.
func (r *Runner) RunPrompt(ctx context.Context, prompt string) error {
	if r == nil || r.config == nil {
		return fmt.Errorf("runner config is required")
	}
	if r.artist == nil {
		return fmt.Errorf("runner providers are not configured")
	}
	if err := r.artist.ready(); err != nil {
		return err
	}
	if ctx == nil {
		ctx = context.Background()
	}
	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		return fmt.Errorf("prompt is required")
	}

	dir := orDefault(r.config.OutputDir, ".")
	slug, err := r.manualPromptSlug(ctx, prompt)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Warning: could not generate prompt title: %v\n", err)
	}

	assetsDir, err := r.assetStore.EnsureAssetsDir(dir, slug)
	if err != nil {
		return err
	}

	r.artist.outputDir = assetsDir
	outputFile := filepath.Join(assetsDir, "prompt.png")
	if err := r.artist.generatePromptImage(ctx, prompt, outputFile); err != nil {
		return fmt.Errorf("prompt image generation failed: %w", err)
	}
	fmt.Printf("Prompt image saved: %s\n", outputFile)
	return nil
}

func (r *Runner) manualPromptSlug(ctx context.Context, prompt string) (string, error) {
	if forced := strings.TrimSpace(r.config.Slug); forced != "" {
		return forced, nil
	}
	fallback := shortPromptSlugFromText(prompt)
	if r.config.TextProvider == nil || r.config.Prompts == nil {
		return fallback, nil
	}
	title, err := r.generateManualPromptTitle(ctx, prompt)
	if err != nil {
		return fallback, err
	}
	if titleSlug := shortPromptSlugFromText(title); titleSlug != "manual-prompt" {
		fmt.Printf("  Prompt title: %q (slug: %s)\n", title, titleSlug)
		return titleSlug, nil
	}
	return fallback, nil
}

func (r *Runner) generateManualPromptTitle(ctx context.Context, prompt string) (string, error) {
	renderedPrompt, err := r.config.Prompts.RenderPrompt(manualTitlePromptTemplate, map[string]any{
		"Prompt": prompt,
	})
	if err != nil {
		return "", fmt.Errorf("render manual title prompt: %w", err)
	}
	callCtx, cancel := withTimeout(ctx, helperTimeout)
	defer cancel()
	text, err := r.config.TextProvider.GenerateText(callCtx, renderedPrompt)
	if err != nil {
		return "", fmt.Errorf("generate manual title: %w", err)
	}
	title := cleanManualPromptTitle(text)
	if title == "" {
		return "", fmt.Errorf("manual title was empty")
	}
	if err := validateNoPromptLeakage("manual prompt title", title); err != nil {
		return "", err
	}
	return title, nil
}

func cleanManualPromptTitle(text string) string {
	text = strings.TrimSpace(text)
	if idx := strings.IndexByte(text, '\n'); idx >= 0 {
		text = text[:idx]
	}
	text = strings.TrimSpace(text)
	text = strings.Trim(text, `"'“”‘’.:;`)
	return strings.Join(strings.Fields(text), " ")
}

func comicsRootDir(outputRoot string) string {
	root := orDefault(outputRoot, ".")
	if filepath.Base(filepath.Clean(root)) == "comics" {
		return root
	}
	return filepath.Join(root, "comics")
}

func comicAssetsDir(outputRoot, slug string) string {
	return filepath.Join(comicsRootDir(outputRoot), "assets", slug)
}

func comicsPDFDir(outputRoot string) string {
	return filepath.Join(comicsRootDir(outputRoot), "PDF")
}

// persistTextArtifacts writes story/vocab/theme via AssetStore. Story failure is fatal;
// vocabulary and theme failures are warnings.
func (r *Runner) persistTextArtifacts(storyText string, entries []vocab.WordEntry, slug, assetsDir string) error {
	if err := r.assetStore.SaveStoryText(storyText, slug, assetsDir); err != nil {
		return err
	}
	if err := r.assetStore.SaveVocabularyFile(storyText, entries, slug, assetsDir); err != nil {
		fmt.Fprintf(os.Stderr, "Warning: could not write vocabulary file: %v\n", err)
	}
	if err := r.assetStore.SaveThemeFile(r.config.Theme, slug, assetsDir); err != nil {
		fmt.Fprintf(os.Stderr, "Warning: could not write theme file: %v\n", err)
	}
	return nil
}

func (r *Runner) handleNarration(ctx context.Context, storyText, titleSlug, dir string) error {
	if r.narrator == nil || r.narrator.mainProvider == nil || r.narrator.initErr != nil {
		return r.assetStore.SaveTTSPlaceholder(titleSlug, dir)
	}
	mp3Path := filepath.Join(dir, titleSlug+"_narration.mp3")
	fmt.Printf("Generating cinematic narration (voice: %s)...\n", r.narrator.voiceName)
	if err := r.narrator.Narrate(ctx, storyText, mp3Path); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return fmt.Errorf("narration canceled: %w", ctxErr)
		}
		fmt.Fprintf(os.Stderr, "Warning: narration failed: %v\n", err)
		return r.assetStore.SaveTTSPlaceholder(titleSlug, dir)
	}
	// An earlier run may have left the note that narration is still to be done.
	if err := os.Remove(ttsPlaceholderPath(titleSlug, dir)); err != nil && !os.IsNotExist(err) {
		fmt.Fprintf(os.Stderr, "Warning: could not remove the outdated narration note: %v\n", err)
	}
	fmt.Printf("Narration saved: %s\n", mp3Path)
	return nil
}
