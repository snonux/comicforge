package comic

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"git.buetow.org/comicforge/internal/provider"
)

type imageOutputValidator func(context.Context, string, string, string) error

// generateWithRetry renders req until it passes validation. Permanent failures, such
// as a rejected API key, stop at once: waiting out the backoff cannot fix them.
func (a *Artist) generateWithRetry(ctx context.Context, req provider.ImageRequest, label string) error {
	if ctx == nil {
		ctx = context.Background()
	}
	sleeper := a.sleep
	if sleeper == nil {
		sleeper = waitForImageRetry
	}
	for attempt := 1; ; attempt++ {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("%s canceled: %w", label, err)
		}
		err := a.attemptImage(ctx, req, label)
		if ctxErr := ctx.Err(); ctxErr != nil {
			return fmt.Errorf("%s canceled: %w", label, ctxErr)
		}
		switch {
		case err == nil:
			return nil
		case provider.IsPermanent(err):
			return fmt.Errorf("%s failed, retrying would not help: %w", label, err)
		case attempt >= a.pageMaxRetries:
			return fmt.Errorf("%s failed after %d attempts: %w", label, attempt, err)
		}
		pause := a.pageRetryBase * time.Duration(attempt)
		fmt.Printf("  Warning: %s attempt %d/%d failed (%v), retrying in %s...\n", label, attempt, a.pageMaxRetries, err, pause)
		if waitErr := sleeper(ctx, pause); waitErr != nil {
			return fmt.Errorf("%s retry wait: %w", label, waitErr)
		}
	}
}

// attemptImage makes one generation call and validates its output. Output that was
// not validated is removed, because resumed runs trust every existing file. The check
// has its own time limit, so a slow image call cannot use up the time to check it.
func (a *Artist) attemptImage(ctx context.Context, req provider.ImageRequest, label string) error {
	callCtx, cancel := withTimeout(ctx, imageTimeout)
	defer cancel()

	err := a.imageProvider.GenerateImage(callCtx, req)
	if a.validateImage == nil {
		return err
	}
	if ctx.Err() != nil {
		_ = os.Remove(req.OutputFile)
		return ctx.Err()
	}
	if err != nil {
		return err
	}
	checkCtx, cancelCheck := withTimeout(ctx, helperTimeout)
	defer cancelCheck()
	err = a.validateImage(checkCtx, req.OutputFile, label, a.script)
	if err == nil {
		// The run may have ended during the check, which then says nothing.
		err = ctx.Err()
	}
	if err != nil {
		_ = os.Remove(req.OutputFile)
	}
	return err
}

func waitForImageRetry(ctx context.Context, pause time.Duration) error {
	timer := time.NewTimer(pause)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// pageJob describes one image of the comic.
type pageJob struct {
	fileName string
	template string
	label    string
	data     map[string]any
	// aspectRatio overrides the comic's page shape when set.
	aspectRatio string
	// lettering is the text the page is based on. Pages without any are text-free
	// and are not proofread.
	lettering string
}

// renderPage draws one job, or reuses the file from an earlier run.
func (a *Artist) renderPage(ctx context.Context, job pageJob, refs [][]byte) (string, error) {
	path := filepath.Join(a.outputDir, job.fileName+".png")
	if _, err := os.Stat(path); err == nil {
		fmt.Printf("  Skipping %s (already exists)\n", filepath.Base(path))
		return path, nil
	}
	prompt, err := a.prompts.RenderPrompt(job.template, job.data)
	if err != nil {
		return "", fmt.Errorf("render %s prompt: %w", job.label, err)
	}
	req := provider.ImageRequest{
		Prompt:      prompt,
		OutputFile:  path,
		References:  refs,
		AspectRatio: orDefault(job.aspectRatio, a.aspectRatio),
	}
	fmt.Printf("  Drawing %s...\n", job.label)
	if err := a.generateWithRetry(ctx, req, job.label); err != nil {
		return "", err
	}
	if job.lettering != "" {
		a.proofreadPage(ctx, req, job)
	}
	return path, nil
}
