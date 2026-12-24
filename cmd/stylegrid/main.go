// Command stylegrid renders one comparison image for every style line and story genre
// in config, or with --models for the same scene drawn by several image models.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"git.buetow.org/comicforge/internal/stylegrid"
)

func main() {
	configPath := flag.String("config", "", "config file (default: same search paths as comicforge)")
	outPath := flag.String("output", "stylegrid.png", "output PNG path")
	scene := flag.String("scene", stylegrid.DefaultScene, "shared scene description for all cells")
	aspect := flag.String("aspect-ratio", "16:9", "image aspect ratio for each cell")
	models := flag.String("models", "", "compare these comma-separated provider:model entries instead of the styles")
	timeout := flag.Duration("timeout", 45*time.Minute, "overall timeout for all generations + montage")
	flag.Parse()

	// Cancel instead of dying on Ctrl-C, so the temporary tiles are removed.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, *timeout)
	defer cancel()

	run := func() error { return stylegrid.Run(ctx, *configPath, *outPath, *scene, *aspect) }
	if *models != "" {
		run = func() error {
			return stylegrid.RunModels(ctx, stylegrid.ModelGridOptions{
				ConfigPath: *configPath, OutPath: *outPath, Scene: *scene, AspectRatio: *aspect,
				Models: strings.Split(*models, ","),
			})
		}
	}
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Printf("Wrote %s\n", *outPath)
}
