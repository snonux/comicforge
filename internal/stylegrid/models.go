package stylegrid

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"git.buetow.org/comicforge/internal/config"
	"git.buetow.org/comicforge/internal/image"
	"git.buetow.org/comicforge/internal/provider"
)

// ModelGridOptions configures a comparison of one scene across image models.
type ModelGridOptions struct {
	ConfigPath  string
	OutPath     string
	Scene       string
	AspectRatio string
	// Models are "provider:model" entries, such as "gemini:gemini-nano-banana-3".
	Models []string
}

type modelSpec struct{ provider, model string }

// modelResult is the outcome of one model. A failure is shown in its cell.
type modelResult struct {
	path    string
	elapsed time.Duration
	err     error
}

func parseModelSpecs(entries []string) ([]modelSpec, error) {
	var specs []modelSpec
	for _, entry := range entries {
		// Only the first colon separates: model IDs may contain colons themselves.
		name, model, ok := strings.Cut(strings.TrimSpace(entry), ":")
		if name = provider.NormalizeName(name); !ok || name == "" || strings.TrimSpace(model) == "" {
			return nil, fmt.Errorf("invalid model %q (use provider:model)", entry)
		}
		specs = append(specs, modelSpec{provider: name, model: strings.TrimSpace(model)})
	}
	if len(specs) == 0 {
		return nil, fmt.Errorf("no models to compare")
	}
	return specs, nil
}

// RunModels renders the scene once per model and writes the labeled grid. The original
// images are kept in a directory next to it, because the cells are too small to judge
// detail and lettering.
func RunModels(ctx context.Context, opts ModelGridOptions) error {
	specs, err := parseModelSpecs(opts.Models)
	if err != nil {
		return err
	}
	cfg, err := config.Load(opts.ConfigPath)
	if err != nil {
		return err
	}
	montage, err := modelMontageOptions(opts.AspectRatio, len(specs))
	if err != nil {
		return err
	}
	if err := validateMontageInputs(make([]Job, len(specs))); err != nil {
		return err
	}
	imagesDir := strings.TrimSuffix(opts.OutPath, filepath.Ext(opts.OutPath)) + "-images"
	if err := os.MkdirAll(imagesDir, 0o755); err != nil {
		return err
	}
	results := renderModels(ctx, cfg, specs, opts, imagesDir)
	if err := ctx.Err(); err != nil {
		return err
	}
	return assembleModelGrid(ctx, specs, results, opts.OutPath, montage)
}

// renderModels asks all models at the same time. They are independent, and the slowest
// one would otherwise add up with the rest.
func renderModels(ctx context.Context, cfg *config.Config, specs []modelSpec, opts ModelGridOptions, imagesDir string) []modelResult {
	results := make([]modelResult, len(specs))
	var wg sync.WaitGroup
	for i, spec := range specs {
		wg.Go(func() {
			name := strings.NewReplacer("/", "_", ":", "_").Replace(spec.model)
			path := filepath.Join(imagesDir, fmt.Sprintf("%02d_%s.png", i+1, name))
			start := time.Now()
			err := renderModel(ctx, cfg, spec, provider.ImageRequest{
				Prompt: opts.Scene, OutputFile: path, AspectRatio: opts.AspectRatio,
			})
			results[i] = modelResult{path: path, elapsed: time.Since(start), err: err}
		})
	}
	wg.Wait()
	return results
}

func renderModel(ctx context.Context, cfg *config.Config, spec modelSpec, req provider.ImageRequest) error {
	modelCfg := *cfg
	modelCfg.Provider.Image = spec.provider
	modelCfg.Models.Image = spec.model
	img, err := image.DefaultRegistry().NewFromConfig(&modelCfg)
	if err != nil {
		return err
	}
	return img.GenerateImage(ctx, req)
}

func assembleModelGrid(ctx context.Context, specs []modelSpec, results []modelResult, outPath string, opts MontageOptions) error {
	tmpDir, err := os.MkdirTemp("", "comicforge-modelgrid-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	var failures []error
	for i, result := range results {
		header := fmt.Sprintf("%s · %s · %.0fs", specs[i].provider, specs[i].model, result.elapsed.Seconds())
		tile := result.path
		if result.err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", specs[i].model, result.err))
			tile = filepath.Join(tmpDir, fmt.Sprintf("failed_%03d.png", i))
			if err := drawFailure(ctx, tile, result.err, opts); err != nil {
				return err
			}
		}
		if err := labelTile(ctx, tile, header, i, tmpDir, opts); err != nil {
			return fmt.Errorf("tile %d: %w", i, err)
		}
	}
	if len(failures) == len(results) {
		return fmt.Errorf("every model failed: %w", errors.Join(failures...))
	}
	for _, failure := range failures {
		fmt.Fprintf(os.Stderr, "Warning: %v\n", failure)
	}
	return runMontageCommand(ctx, tmpDir, outPath, opts)
}

// drawFailure fills a cell with the error, so the grid still shows every model.
func drawFailure(ctx context.Context, outPath string, failure error, opts MontageOptions) error {
	message := outPath + ".txt"
	if err := os.WriteFile(message, []byte("FAILED\n"+truncateRunes(failure.Error(), 200)), 0o644); err != nil {
		return err
	}
	out, err := exec.CommandContext(ctx, "convert",
		"-background", "#401818", "-fill", "#f2f2f2", "-gravity", "center",
		"-size", fmt.Sprintf("%dx%d", opts.CellW, opts.CellH),
		"caption:@"+message, outPath,
	).CombinedOutput()
	if err != nil {
		return fmt.Errorf("draw failure cell: %w\n%s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// modelMontageOptions shapes the cells like the images, so nothing is cropped away.
func modelMontageOptions(aspectRatio string, cells int) (MontageOptions, error) {
	left, right, ok := strings.Cut(aspectRatio, ":")
	w, errW := strconv.Atoi(strings.TrimSpace(left))
	h, errH := strconv.Atoi(strings.TrimSpace(right))
	if !ok || errW != nil || errH != nil || w <= 0 || h <= 0 {
		return MontageOptions{}, fmt.Errorf("invalid aspect ratio %q (use W:H)", aspectRatio)
	}
	opts := defaultMontageOptions(cells)
	opts.CellH = opts.CellW * h / w
	opts.TileX = min(cells, 3)
	return opts, nil
}
