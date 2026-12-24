package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	version "git.buetow.org/comicforge/internal"
	"git.buetow.org/comicforge/internal/comic"
	"git.buetow.org/comicforge/internal/config"
	"git.buetow.org/comicforge/internal/image"
	"git.buetow.org/comicforge/internal/provider"
	textprovider "git.buetow.org/comicforge/internal/text"
	"git.buetow.org/comicforge/internal/tts"
)

type commandDeps struct {
	loadConfig       func(string) (*config.Config, error)
	newTextProvider  func(*config.Config) (provider.TextProvider, error)
	newImageProvider func(*config.Config) (provider.ImageProvider, error)
	// newVisionProvider may be nil, which disables the lettering check.
	newVisionProvider func(*config.Config) (provider.VisionProvider, error)
	newTTSProvider    func(*config.Config, string) (provider.TTSProvider, error)
	newRunner         func(*comic.RunnerConfig) comic.StoryRunner
}

func defaultCommandDeps() commandDeps {
	return commandDeps{
		loadConfig: loadAppConfig,
		newTextProvider: func(cfg *config.Config) (provider.TextProvider, error) {
			return buildTextProvider(cfg)
		},
		newImageProvider: func(cfg *config.Config) (provider.ImageProvider, error) {
			return buildImageProvider(cfg)
		},
		newVisionProvider: buildVisionProvider,
		newTTSProvider: func(cfg *config.Config, voice string) (provider.TTSProvider, error) {
			return buildTTSProvider(cfg, voice)
		},
		newRunner: func(cfg *comic.RunnerConfig) comic.StoryRunner {
			return comic.NewRunner(cfg)
		},
	}
}

func loadAppConfig(path string) (*config.Config, error) {
	return config.Load(path, config.WithProviderNameChecks(
		textprovider.DefaultRegistry().Has,
		image.DefaultRegistry().Has,
		tts.DefaultRegistry().Has,
	))
}

func newRootCommand() *cobra.Command {
	return newRootCommandWithDeps(defaultCommandDeps())
}

func newRootCommandWithDeps(deps commandDeps) *cobra.Command {
	flags := cliFlags{}
	cmd := &cobra.Command{
		Use:           "comicforge",
		Short:         "ComicForge generates and manages comic output",
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if flags.version {
				_, _ = fmt.Fprintln(cmd.OutOrStdout(), version.Version)
				return nil
			}
			if err := validateFlags(cmd, flags); err != nil {
				return err
			}
			if strings.TrimSpace(flags.prompt) != "" {
				return runPromptCommand(cmd.Context(), cmd, deps, flags)
			}
			return runCommand(cmd.Context(), cmd, deps, flags)
		},
	}
	registerFlags(cmd, &flags)
	return cmd
}

// runCommand generates a full comic, or finishes an interrupted one with --resume.
func runCommand(ctx context.Context, cmd *cobra.Command, deps commandDeps, flags cliFlags) error {
	cfg, runnerCfg, err := prepareRun(cmd, deps, flags)
	if err != nil {
		return err
	}
	if cfg.Comic.LetteringCheck && deps.newVisionProvider != nil {
		runnerCfg.VisionProvider, err = deps.newVisionProvider(cfg)
		if err != nil {
			return fmt.Errorf("build vision provider: %w", err)
		}
	}
	voice := resolveNarratorVoice(flags, cfg)
	runnerCfg.NarratorVoice = voice
	runnerCfg.NarrateEnabled = flags.narrateEnabled
	if flags.narrateEnabled {
		runnerCfg.MainTTSProvider, err = deps.newTTSProvider(cfg, voice)
		if err != nil {
			return fmt.Errorf("build TTS provider: %w", err)
		}
		runnerCfg.ConclusionTTSProvider = runnerCfg.MainTTSProvider
	}

	runner := deps.newRunner(runnerCfg)
	if flags.resume {
		return runner.Resume(contextOrBackground(ctx))
	}
	return runner.Run(contextOrBackground(ctx), flags.vocab)
}

func runPromptCommand(ctx context.Context, cmd *cobra.Command, deps commandDeps, flags cliFlags) error {
	_, runnerCfg, err := prepareRun(cmd, deps, flags)
	if err != nil {
		return err
	}
	return deps.newRunner(runnerCfg).RunPrompt(contextOrBackground(ctx), flags.prompt)
}

// prepareRun loads the configuration, applies the flags, and builds what every mode needs.
func prepareRun(cmd *cobra.Command, deps commandDeps, flags cliFlags) (*config.Config, *comic.RunnerConfig, error) {
	cfg, err := deps.loadConfig(flags.configPath)
	if err != nil {
		return nil, nil, err
	}
	applyConfigOverrides(cmd, cfg, flags)
	applyOutputFlags(cmd, cfg, flags)

	textProvider, err := deps.newTextProvider(cfg)
	if err != nil {
		return nil, nil, fmt.Errorf("build text provider: %w", err)
	}
	imageProvider, err := deps.newImageProvider(cfg)
	if err != nil {
		return nil, nil, fmt.Errorf("build image provider: %w", err)
	}
	return cfg, buildRunnerConfig(cfg, flags, textProvider, imageProvider), nil
}

func contextOrBackground(ctx context.Context) context.Context {
	if ctx == nil {
		return context.Background()
	}
	return ctx
}

// buildRunnerConfig maps shared config and CLI flags into a RunnerConfig.
// Callers set command-specific fields (e.g. narration/TTS) after the base is built.
func buildRunnerConfig(cfg *config.Config, flags cliFlags, textProvider provider.TextProvider, imageProvider provider.ImageProvider) *comic.RunnerConfig {
	if cfg == nil {
		cfg = &config.Config{}
	}
	return &comic.RunnerConfig{
		TextProvider:  textProvider,
		ImageProvider: imageProvider,
		Prompts:       cfg,
		OutputDir:     flags.outputDir,
		Style:         flags.style,
		Styles:        cfg.Styles,
		Theme:         flags.theme,
		Genres:        append([]string(nil), cfg.Story.Genres...),
		Language:      cfg.Language.Story,
		Script:        cfg.Language.Script,
		// Trimmed here once, so that a run and its resume use the same directory.
		Slug:             strings.TrimSpace(flags.slug),
		UltraRealistic:   resolveUltraRealistic(flags),
		RealisticWeight:  cfg.Story.RealisticWeight,
		AspectRatio:      cfg.Comic.AspectRatio,
		PromptMaxChars:   cfg.Comic.PromptMaxChars,
		PageMaxRetries:   cfg.Comic.PageMaxRetries,
		PageRetryBase:    time.Duration(cfg.Comic.PageRetryBaseSeconds) * time.Second,
		ChunkWords:       cfg.Narration.ChunkWords,
		StoryPages:       cfg.Comic.StoryPages,
		GalleryPages:     cfg.Comic.GalleryPages,
		PanelsPerPage:    cfg.Comic.PanelsPerPage,
		CharacterSheet:   cfg.Comic.CharacterSheet,
		LetteringRetries: cfg.Comic.LetteringRetries,
		PDF: comic.PDFAssembleOptions{
			Density:      cfg.PDF.Density,
			JPEGQuality:  cfg.PDF.JPEGQuality,
			Presentation: cfg.PDF.Presentation,
		},
	}
}

func buildTextProvider(cfg *config.Config) (provider.TextProvider, error) {
	if cfg == nil {
		return nil, fmt.Errorf("config is required")
	}
	p, err := textprovider.DefaultRegistry().NewFromConfig(cfg)
	if err != nil {
		if errors.Is(err, provider.ErrUnknownProvider) {
			return nil, fmt.Errorf("text provider %q is not implemented", cfg.Provider.Text)
		}
		return nil, err
	}
	return p, nil
}

func buildImageProvider(cfg *config.Config) (provider.ImageProvider, error) {
	if cfg == nil {
		return nil, fmt.Errorf("config is required")
	}
	p, err := image.DefaultRegistry().NewFromConfig(cfg)
	if err != nil {
		if errors.Is(err, image.ErrUnknownProvider) {
			return nil, fmt.Errorf("image provider %q is not implemented", cfg.Provider.Image)
		}
		return nil, err
	}
	return p, nil
}

// buildVisionProvider returns the model that proofreads page lettering. Reading images
// is only implemented for Gemini, which the text pipeline needs anyway.
func buildVisionProvider(cfg *config.Config) (provider.VisionProvider, error) {
	p := textprovider.NewGeminiProvider(&textprovider.GeminiConfig{
		APIKey: cfg.GoogleAPIKey(),
		Model:  cfg.ImageTextModel(),
	})
	if err := p.IsAvailable(); err != nil {
		return nil, err
	}
	return p, nil
}

func buildTTSProvider(cfg *config.Config, voice string) (provider.TTSProvider, error) {
	if cfg == nil {
		return nil, fmt.Errorf("config is required")
	}
	p, err := tts.DefaultRegistry().NewFromConfig(cfg, voice)
	if err != nil {
		if errors.Is(err, provider.ErrUnknownProvider) {
			return nil, fmt.Errorf("tts provider %q is not implemented", cfg.Provider.TTS)
		}
		return nil, err
	}
	return p, nil
}

func resolveUltraRealistic(flags cliFlags) *bool {
	switch {
	case flags.ultraRealistic:
		v := true
		return &v
	case flags.noUltraRealistic:
		v := false
		return &v
	default:
		return nil
	}
}

func resolveNarratorVoice(flags cliFlags, cfg *config.Config) string {
	if strings.TrimSpace(flags.narratorVoice) != "" {
		return strings.TrimSpace(flags.narratorVoice)
	}
	if cfg == nil {
		return ""
	}
	if len(cfg.Narration.Voices) == 0 {
		return ""
	}
	return strings.TrimSpace(cfg.Narration.Voices[0])
}
