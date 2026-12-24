package main

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"git.buetow.org/comicforge/internal/comic"
	"git.buetow.org/comicforge/internal/config"
	"git.buetow.org/comicforge/internal/provider"
)

// maxSlugLength leaves room for suffixes such as "_comic_vocabulary.txt" within the
// usual file name limit of 255 bytes.
const maxSlugLength = 200

type cliFlags struct {
	vocab            string
	prompt           string
	resume           bool
	configPath       string
	promptsDir       string
	outputDir        string
	style            string
	theme            string
	slug             string
	narratorVoice    string
	textModel        string
	imageModel       string
	imageTextModel   string
	ttsModel         string
	textProvider     string
	imageProvider    string
	ttsProvider      string
	narrateEnabled   bool
	ultraRealistic   bool
	noUltraRealistic bool
	noCharacterSheet bool
	noLetteringCheck bool
	version          bool
	pageFormat       string
	aspectRatio      string
	imageSize        string
	pdfJPEGQuality   int
	pdfPresentation  string
}

func registerFlags(cmd *cobra.Command, flags *cliFlags) {
	registerStoryFlags(cmd, flags)
	registerProviderFlags(cmd, flags)
	registerOutputFlags(cmd, flags)
}

func registerStoryFlags(cmd *cobra.Command, flags *cliFlags) {
	f := cmd.Flags()
	f.BoolVarP(&flags.version, "version", "v", false, "print version information")
	f.StringVar(&flags.vocab, "vocab", "", "path to the vocabulary input file")
	f.StringVar(&flags.prompt, "prompt", "", "manual prompt for generating a single image")
	f.BoolVar(&flags.resume, "resume", false, "finish the interrupted comic named by --slug, drawing only its missing pages")
	f.StringVar(&flags.configPath, "config", "", "config file (default: search ~/.config/comicforge, $HOME, and .)")
	f.StringVar(&flags.promptsDir, "prompts-dir", "", "directory containing prompt templates")
	f.StringVar(&flags.style, "style", "", "comic art style override for story and prompt mode")
	f.StringVar(&flags.theme, "theme", "", "story theme override; used as prompt context in manual prompt mode")
	f.BoolVar(&flags.ultraRealistic, "ultra-realistic", false, "force photorealistic rendering")
	f.BoolVar(&flags.noUltraRealistic, "no-ultra-realistic", false, "disable photorealistic rendering")
	f.BoolVar(&flags.noCharacterSheet, "no-character-sheet", false, "skip the character model sheet that keeps characters consistent")
	f.BoolVar(&flags.noLetteringCheck, "no-lettering-check", false, "skip proofreading and repairing the lettering of finished pages")
	f.BoolVar(&flags.narrateEnabled, "narrate", false, "generate narration after the comic")
	f.StringVar(&flags.narratorVoice, "narrator-voice", "", "Gemini voice for narration")
}

func registerProviderFlags(cmd *cobra.Command, flags *cliFlags) {
	f := cmd.Flags()
	f.StringVar(&flags.textProvider, "text-provider", provider.Gemini, "text provider to use")
	f.StringVar(&flags.imageProvider, "image-provider", provider.Gemini, "image provider to use: gemini or openrouter")
	f.StringVar(&flags.ttsProvider, "tts-provider", provider.Gemini, "text-to-speech provider to use")
	f.StringVar(&flags.textModel, "text-model", "", "text model override")
	f.StringVar(&flags.imageModel, "image-model", "", "image model override, e.g. bytedance-seed/seedream-5-5 with openrouter")
	f.StringVar(&flags.imageTextModel, "image-text-model", "", "override of the model that proofreads lettering")
	f.StringVar(&flags.ttsModel, "tts-model", "", "text-to-speech model override")
}

func registerOutputFlags(cmd *cobra.Command, flags *cliFlags) {
	f := cmd.Flags()
	f.StringVar(&flags.outputDir, "output", ".", "root output directory for generated comic data")
	f.StringVar(&flags.slug, "slug", "", "force the output slug for generated assets")
	f.StringVar(&flags.pageFormat, "page-format", "", "page shape preset: screen (16:9) or comic (2:3); ignored if --aspect-ratio is set")
	f.StringVar(&flags.aspectRatio, "aspect-ratio", "", "override the image aspect ratio (e.g. 16:9, 2:3, 3:4); wins over --page-format and config")
	f.StringVar(&flags.imageSize, "image-size", "", "override the image size: 1K, 2K, or 4K")
	f.IntVar(&flags.pdfJPEGQuality, "pdf-jpeg-quality", 0, "if 1–100, JPEG-compress the assembled PDF for smaller files; 0 keeps default encoding")
	f.StringVar(&flags.pdfPresentation, "pdf-presentation", "", "PDF framing: none, print (matte + ISO A4 pages), or book (aged, tilt, shadow, thick edge + ISO A4 pages)")
}

// validateFlags rejects contradictory flags before anything is loaded or paid for.
func validateFlags(cmd *cobra.Command, flags cliFlags) error {
	for _, check := range []func() error{
		func() error { return validateUltraRealisticFlags(flags) },
		func() error { return validatePageFormatFlag(cmd, flags) },
		func() error { return validatePDFCLIOnlyFlags(cmd, flags) },
		func() error { return config.ValidateImageSize(normalizeImageSize(flags.imageSize)) },
		func() error { return validateModeFlags(cmd, flags) },
		func() error { return validateSlugFlag(flags.slug) },
		func() error {
			if err := config.ValidateAspectRatio(flags.aspectRatio); err != nil {
				return fmt.Errorf("--aspect-ratio: %w", err)
			}
			return nil
		},
	} {
		if err := check(); err != nil {
			return err
		}
	}
	return nil
}

// validateModeFlags makes sure that exactly one of the three modes is selected.
func validateModeFlags(cmd *cobra.Command, flags cliFlags) error {
	hasPrompt := strings.TrimSpace(flags.prompt) != ""
	hasVocab := strings.TrimSpace(flags.vocab) != ""
	switch {
	case cmd.Flags().Changed("prompt") && !hasPrompt:
		return fmt.Errorf("--prompt is required when set")
	case hasPrompt && hasVocab:
		return fmt.Errorf("only one of --prompt and --vocab may be set")
	case flags.resume && (hasPrompt || hasVocab):
		return fmt.Errorf("--resume uses the saved story and cannot be combined with --prompt or --vocab")
	case flags.resume && strings.TrimSpace(flags.slug) == "":
		return fmt.Errorf("--resume needs --slug to find the interrupted comic")
	case !hasPrompt && !hasVocab && !flags.resume:
		return fmt.Errorf("--vocab is required unless --prompt or --resume is set")
	default:
		return nil
	}
}

// validateSlugFlag makes sure that the slug works as one directory and file name.
// Otherwise the run would fail, or write elsewhere, after the story is paid for.
func validateSlugFlag(slug string) error {
	slug = strings.TrimSpace(slug)
	switch {
	case slug == "." || slug == ".." || strings.ContainsAny(slug, "/\\\x00"):
		return fmt.Errorf("--slug %q must be a plain name without path separators", slug)
	case len(slug) > maxSlugLength:
		return fmt.Errorf("--slug is %d bytes long, at most %d fit into the file names", len(slug), maxSlugLength)
	default:
		return nil
	}
}

func normalizeImageSize(size string) string {
	return strings.ToUpper(strings.TrimSpace(size))
}

func validateUltraRealisticFlags(flags cliFlags) error {
	if flags.noUltraRealistic && flags.ultraRealistic {
		return fmt.Errorf("only one of --ultra-realistic and --no-ultra-realistic may be set")
	}
	return nil
}

func validatePageFormatFlag(cmd *cobra.Command, flags cliFlags) error {
	if !cmd.Flags().Changed("page-format") {
		return nil
	}
	switch strings.ToLower(strings.TrimSpace(flags.pageFormat)) {
	case "screen", "comic":
		return nil
	default:
		return fmt.Errorf("--page-format must be screen or comic")
	}
}

func validatePDFCLIOnlyFlags(cmd *cobra.Command, flags cliFlags) error {
	if cmd.Flags().Changed("pdf-presentation") && strings.TrimSpace(flags.pdfPresentation) != "" {
		switch strings.ToLower(strings.TrimSpace(flags.pdfPresentation)) {
		case "none", "print", "book":
		default:
			return fmt.Errorf("--pdf-presentation must be none, print, or book")
		}
	}
	if cmd.Flags().Changed("pdf-jpeg-quality") {
		if flags.pdfJPEGQuality < 0 || flags.pdfJPEGQuality > 100 {
			return fmt.Errorf("--pdf-jpeg-quality must be between 0 and 100")
		}
	}
	return nil
}

func applyOutputFlags(cmd *cobra.Command, cfg *config.Config, flags cliFlags) {
	if cfg == nil {
		return
	}
	if cmd.Flags().Changed("pdf-jpeg-quality") {
		cfg.PDF.JPEGQuality = flags.pdfJPEGQuality
	}
	if cmd.Flags().Changed("pdf-presentation") && strings.TrimSpace(flags.pdfPresentation) != "" {
		cfg.PDF.Presentation = strings.ToLower(strings.TrimSpace(flags.pdfPresentation))
	}

	// Print/book PDF: ISO A4 portrait pages — use 3:4 (closest ratio to 210×297 mm) unless --aspect-ratio is set.
	if cmd.Flags().Changed("aspect-ratio") && strings.TrimSpace(flags.aspectRatio) != "" {
		cfg.Comic.AspectRatio = strings.TrimSpace(flags.aspectRatio)
	} else if comic.IsDINA4ClassPDFPresentation(cfg.PDF.Presentation) {
		cfg.Comic.AspectRatio = comic.BookPageAspectRatio
	} else if cmd.Flags().Changed("page-format") {
		switch strings.ToLower(strings.TrimSpace(flags.pageFormat)) {
		case "screen":
			cfg.Comic.AspectRatio = "16:9"
		case "comic":
			cfg.Comic.AspectRatio = "2:3"
		}
	}
}

func applyConfigOverrides(cmd *cobra.Command, cfg *config.Config, flags cliFlags) {
	if cfg == nil {
		return
	}
	if cmd.Flags().Changed("text-provider") {
		cfg.Provider.Text = flags.textProvider
	}
	if cmd.Flags().Changed("image-provider") {
		// Model IDs differ per provider, so a model configured for another provider
		// gives way to the new provider's default unless --image-model is set too.
		if provider.NormalizeName(flags.imageProvider) != provider.NormalizeName(cfg.Provider.Image) {
			cfg.Models.Image = ""
		}
		cfg.Provider.Image = flags.imageProvider
	}
	if cmd.Flags().Changed("tts-provider") {
		cfg.Provider.TTS = flags.ttsProvider
	}
	if cmd.Flags().Changed("text-model") {
		cfg.Models.Text = flags.textModel
	}
	if cmd.Flags().Changed("image-model") {
		cfg.Models.Image = flags.imageModel
	}
	if cmd.Flags().Changed("image-size") {
		cfg.Comic.ImageSize = normalizeImageSize(flags.imageSize)
	}
	if flags.noCharacterSheet {
		cfg.Comic.CharacterSheet = false
	}
	if flags.noLetteringCheck {
		cfg.Comic.LetteringCheck = false
	}
	if cmd.Flags().Changed("image-text-model") {
		cfg.Models.ImageText = flags.imageTextModel
	}
	if cmd.Flags().Changed("tts-model") {
		cfg.Models.TTS = flags.ttsModel
	}
	if cmd.Flags().Changed("prompts-dir") {
		cfg.PromptsDir = flags.promptsDir
	}
}
