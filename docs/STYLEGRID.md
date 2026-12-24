# Style and theme reference sheet

[Back to README](../README.md)

To compare **every** line in `styles.*` plus **every** `story.genres` entry on one montage (shared test scene, header above each cell), use the helper command. It calls the configured image provider once per cell and requires ImageMagick **`montage`** as well as **`convert`**.

```bash
go run ./cmd/stylegrid --config config.yaml --output stylegrid.png
```

Flags: `--scene` (override the shared scene), `--aspect-ratio` (default `16:9`, also shapes the cells), `--timeout` (default 45m). With default `config` this produces **24** style variants + **3** genre panels = **27** images. Regenerate after editing style or genre lists in YAML.

`mage stylegrid` writes `stylegrid.png` in the repo root via the same command.

Example preview (downscaled JPEG; full-resolution grid is much larger):

![Stylegrid preview](../assets/stylegrid-all-styles-and-themes-small.jpg)

## Comparing image models

`--models` draws one scene with several image models at the same time, each given as `provider:model`:

```bash
go run ./cmd/stylegrid --output models.png --aspect-ratio 2:3 \
  --scene 'Comic page: a cat on a lighthouse says "Здравей!"' \
  --models gemini:gemini-nano-banana-3,openrouter:openai/gpt-image-2.6-sunburst,openrouter:bytedance-seed/seedream-5-5
```

The caption of each cell shows the model and how long it took. A model that fails shows its error instead of a picture. The original images are kept in `models-images/`.

See [Style selection](CONFIGURATION.md#style-selection) for how styles are chosen during comic generation.
