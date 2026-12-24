// Package stylegrid builds a single montage image that compares all configured art
// styles and story themes, or one scene across several image models.
package stylegrid

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"git.buetow.org/comicforge/internal/config"
	"git.buetow.org/comicforge/internal/image"
	"git.buetow.org/comicforge/internal/provider"
)

// DefaultScene is the shared composition so style differences stay comparable.
const DefaultScene = "A lone traveler with a backpack pauses on a rocky hill at golden sunset, wind moving their coat; a distant ruined stone tower on the horizon; wide scenic shot, clear silhouette, atmospheric sky."

// Job is one cell in the reference grid.
type Job struct {
	Kind   string // "style" or "theme"
	Header string // shown in the header bar above the image
	Prompt string // full image generation prompt
}

// MontageOptions tunes the output sheet.
type MontageOptions struct {
	CellW   int
	CellH   int
	HeaderH int
	TileX   int
	Gutter  int
	BG      string
}

// BuildJobs expands config style pools and story genres into generation jobs.
func BuildJobs(cfg *config.Config, scene string) []Job {
	if cfg == nil {
		return nil
	}
	scene = strings.TrimSpace(scene)
	if scene == "" {
		scene = DefaultScene
	}
	base := "Single full-frame illustration only. No text, lettering, captions, logos, or watermarks inside the artwork. No borders inside the image.\n\nScene (keep this layout consistent for comparison):\n" + scene + "\n\n"

	families := cfg.Styles.Keys()
	var jobs []Job
	for _, key := range families {
		lines := cfg.Styles[key]
		title := config.StyleCategoryTitle(key)
		for i, line := range lines {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			header := fmt.Sprintf("Style · %s (%d/%d)", title, i+1, len(lines))
			prompt := base + "Rendering — apply this visual style precisely:\n" + line
			jobs = append(jobs, Job{Kind: "style", Header: header, Prompt: prompt})
		}
	}

	for i, g := range cfg.Story.Genres {
		g = strings.TrimSpace(g)
		if g == "" {
			continue
		}
		header := fmt.Sprintf("Theme / genre (%d/%d): %s", i+1, len(cfg.Story.Genres), truncateRunes(g, 72))
		prompt := base + "Rendering — interpret the same scene with mood, palette, and staging strongly guided by this story genre (illustrated comic or graphic-novel finish, readable shapes):\n" + g
		jobs = append(jobs, Job{Kind: "theme", Header: header, Prompt: prompt})
	}
	return jobs
}

func truncateRunes(s string, limit int) string {
	r := []rune(s)
	if len(r) <= limit {
		return s
	}
	return string(r[:limit-1]) + "…"
}

func defaultMontageOptions(nCells int) MontageOptions {
	// ~5 columns for the default grid (~27 cells).
	tileX := 5
	if nCells <= 4 {
		tileX = 2
	}
	return MontageOptions{
		CellW:   640,
		CellH:   360,
		HeaderH: 56,
		TileX:   tileX,
		Gutter:  6,
		BG:      "#1a1a1a",
	}
}

// shapedMontageOptions shapes the cells like the images, so nothing is cropped away.
func shapedMontageOptions(aspectRatio string, cells int) (MontageOptions, error) {
	w, h, err := provider.ParseAspectRatio(aspectRatio)
	if err != nil {
		return MontageOptions{}, err
	}
	opts := defaultMontageOptions(cells)
	opts.CellH = max(1, opts.CellW*h/w)
	return opts, nil
}

// GenerateMontage renders each job with img, labels tiles, and runs ImageMagick montage.
func GenerateMontage(ctx context.Context, img provider.ImageProvider, aspectRatio string, jobs []Job, outPath string, opts MontageOptions) error {
	if err := validateMontageInputs(jobs); err != nil {
		return err
	}
	if err := img.IsAvailable(); err != nil {
		return err
	}

	tmpDir, err := os.MkdirTemp("", "comicforge-stylegrid-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	if err := renderMontageTiles(ctx, img, aspectRatio, jobs, tmpDir, opts); err != nil {
		return err
	}
	return runMontageCommand(ctx, tmpDir, outPath, opts)
}

func validateMontageInputs(jobs []Job) error {
	if len(jobs) == 0 {
		return fmt.Errorf("nothing to render (empty config lists?)")
	}
	for _, tool := range []string{"convert", "montage"} {
		if _, err := exec.LookPath(tool); err != nil {
			return fmt.Errorf("ImageMagick %s not found: %w", tool, err)
		}
	}
	return nil
}

func renderMontageTiles(ctx context.Context, img provider.ImageProvider, aspectRatio string, jobs []Job, tmpDir string, opts MontageOptions) error {
	for i, job := range jobs {
		if err := ctx.Err(); err != nil {
			return err
		}
		raw := filepath.Join(tmpDir, fmt.Sprintf("raw_%03d.png", i))
		req := provider.ImageRequest{Prompt: job.Prompt, OutputFile: raw, AspectRatio: aspectRatio}
		if err := img.GenerateImage(ctx, req); err != nil {
			return fmt.Errorf("job %d (%s): %w", i, job.Header, err)
		}
		if err := labelTile(ctx, raw, job.Header, i, tmpDir, opts); err != nil {
			return fmt.Errorf("tile %d: %w", i, err)
		}
	}
	return nil
}

// labelTile crops one picture to the cell size and puts its caption bar on top.
func labelTile(ctx context.Context, raw, header string, i int, tmpDir string, opts MontageOptions) error {
	norm := filepath.Join(tmpDir, fmt.Sprintf("norm_%03d.png", i))
	if err := normalizeCell(ctx, raw, norm, opts.CellW, opts.CellH); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	captionPath := filepath.Join(tmpDir, fmt.Sprintf("caption_%03d.txt", i))
	if err := os.WriteFile(captionPath, []byte(header), 0o644); err != nil {
		return err
	}
	labeled := filepath.Join(tmpDir, fmt.Sprintf("labeled_%03d.png", i))
	return addCaptionHeader(ctx, norm, labeled, captionPath, opts.CellW, opts.HeaderH)
}

func runMontageCommand(ctx context.Context, tmpDir, outPath string, opts MontageOptions) error {
	labeledPaths, err := filepath.Glob(filepath.Join(tmpDir, "labeled_*.png"))
	if err != nil {
		return err
	}
	sort.Strings(labeledPaths)

	args := make([]string, 0, len(labeledPaths)+6)
	args = append(args, labeledPaths...)
	args = append(args,
		"-tile", fmt.Sprintf("%dx", opts.TileX),
		"-geometry", fmt.Sprintf("+%d+%d", opts.Gutter, opts.Gutter),
		"-background", opts.BG,
		outPath,
	)
	cmd := exec.CommandContext(ctx, "montage", args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("montage: %w\n%s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func normalizeCell(ctx context.Context, src, dst string, w, h int) error {
	// Cover crop to exact WxH.
	args := []string{
		src,
		"-resize", fmt.Sprintf("%dx%d^", w, h),
		"-gravity", "center",
		"-extent", fmt.Sprintf("%dx%d", w, h),
		dst,
	}
	cmd := exec.CommandContext(ctx, "convert", args...)
	out, err := cmd.CombinedOutput()
	if ctxErr := ctx.Err(); ctxErr != nil {
		return fmt.Errorf("convert resize: %w", ctxErr)
	}
	if err != nil {
		return fmt.Errorf("convert resize: %w\n%s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func addCaptionHeader(ctx context.Context, imagePath, outPath, captionFile string, cellW, headerH int) error {
	// caption:@file wraps text; header bar above the art.
	args := []string{
		"(",
		"-background", "#252525",
		"-fill", "#f2f2f2",
		"-size", fmt.Sprintf("%dx%d", cellW-20, headerH-8),
		"caption:@" + captionFile,
		")",
		imagePath,
		"-append",
		outPath,
	}
	cmd := exec.CommandContext(ctx, "convert", args...)
	out, err := cmd.CombinedOutput()
	if ctxErr := ctx.Err(); ctxErr != nil {
		return fmt.Errorf("convert caption: %w", ctxErr)
	}
	if err != nil {
		return fmt.Errorf("convert caption: %w\n%s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// Run loads config from path, builds jobs, and writes outPath.
func Run(ctx context.Context, configPath, outPath, scene, aspectRatio string) error {
	cfg, err := config.Load(configPath, config.WithProviderNameChecks(
		nil,
		image.DefaultRegistry().Has,
		nil,
	))
	if err != nil {
		return err
	}
	img, err := image.DefaultRegistry().NewFromConfig(cfg)
	if err != nil {
		return err
	}
	if strings.TrimSpace(aspectRatio) == "" {
		aspectRatio = cfg.Comic.AspectRatio
	}
	if strings.TrimSpace(aspectRatio) == "" {
		aspectRatio = "16:9"
	}
	jobs := BuildJobs(cfg, scene)
	opts, err := shapedMontageOptions(aspectRatio, len(jobs))
	if err != nil {
		return err
	}
	return GenerateMontage(ctx, img, aspectRatio, jobs, outPath, opts)
}
