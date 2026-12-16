# Flare brand

Source of truth for the visual identity of Flare. Regenerate assets from here; do not hand-edit them.

## Identity

| | |
| --- | --- |
| Name | Flare |
| Slug | `flare` |
| Tagline | Measure a coding-agent harness, change one thing, keep it only if the data says so. |
| GitHub description | Evaluates and optimizes coding-agent harnesses (Claude Code, omp, pi): runs experiments, captures traces and API requests, scores samples with confidence intervals and says whether a change helps. CLI, or driven by the agent through a skill. |
| Topics | `golang`, `cli`, `coding-agents`, `ai-agents`, `llm-evaluation`, `agent-harness`, `claude-code`, `benchmarking`, `developer-tools`, `observability` |
| Homepage | none |

## Palette

| Role | Hex | Tailwind |
| --- | --- | --- |
| Wordmark start | `#075985` | sky-800 |
| Wordmark mid | `#0ea5e9` | sky-500 |
| Wordmark end | `#22d3ee` | cyan-400 |
| Icon light | `#7dd3fc` | sky-300 |
| Icon dark | `#0369a1` | sky-700 |
| Accent | `#22d3ee` | cyan-400 |
| Badge | `#0891b2` | cyan-600 |

Icon details: inner flame `#e0f2fe` to `#38bdf8` (sky-100 to sky-400), flame outline `#bae6fd` (sky-200), aura `#0ea5e9` (sky-500).

## Icon

A blue flame (the name) inside a circular progress gauge (measurement): the gauge arc is the accent color and ends in a node, the unfilled part of the track is faint.

Elements: aura circle with blur, outer flame (gradient), inner flame (gradient), gauge track arc, gauge progress arc, end node.

File: `assets/flare-icon.svg` (viewBox `0 0 120 120`).

## Typography

- Wordmark: ANSI Shadow (figlet), uppercase, 6 rows, `ui-monospace` stack, 16 px bold, gradient fill.
- Diagrams and social preview: system sans (`-apple-system, BlinkMacSystemFont, "Segoe UI", Helvetica, Arial, sans-serif`).
- Code and commands: `ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, "Liberation Mono", monospace`.

## Files

| Path | What it is |
| --- | --- |
| `assets/flare-logo.svg` | Header logo: flame icon plus the ANSI Shadow wordmark (generated) |
| `assets/flare-icon.svg` | Square icon, 120x120 (source of the logo and the social preview) |
| `assets/flare-icon.png` | Icon rendered at 512x512 |
| `assets/pipeline.svg` | The five pipeline steps, with the command or file each one produces |
| `assets/usage-modes.svg` | The two ways to use Flare (from the harness, by hand) ending in the same CLI |
| `assets/optimization-loop.svg` | The optimization loop of `skills/flare-optimize/SKILL.md` |
| `assets/report.png` | Capture of `flare report`; regenerate by running the two `flare run` commands and `flare report` below, then re-rendering the card |
| `assets/social-preview.png` | GitHub social preview, 1280x640 |
| `assets/brand.md` | This file |

## Regenerate

`<skills>` is the folder that holds the `repo-brand` skill: `/Users/rafael.serrano/Developer/skills/skills`. Run from the repository root.

```sh
B=<skills>/repo-brand/scripts/brandkit.py

# logo and icon PNG (assets/flare-icon.svg is the hand-drawn source)
python3 $B logo --name Flare --icon assets/flare-icon.svg --colors '#075985,#0ea5e9,#22d3ee' --prefix flare --out assets/flare-logo.svg
python3 $B render assets/flare-icon.svg --size 512x512 --out assets/flare-icon.png

# check the logo on GitHub light and dark, and the icon at 32 px
python3 $B render assets/flare-logo.svg --size 800x130 --scale 2 --bg '#ffffff' --out /tmp/logo-light.png
python3 $B render assets/flare-logo.svg --size 800x130 --scale 2 --bg '#0d1117' --scheme dark --out /tmp/logo-dark.png
python3 $B render assets/flare-icon.svg --size 32x32 --scale 2 --out /tmp/icon32.png

# report.png: real runs, then a 584x330 card with the command line, "Is the ranking real?"
# and the "What to optimize" lines copied verbatim from the output
make build
./bin/flare run -harness claude-code -model haiku -effort low -n 3 -out runs/cc  testdata/experiment/smoke.json
./bin/flare run -harness omp         -model haiku -effort low -n 3 -out runs/omp testdata/experiment/smoke.json
./bin/flare report runs/cc runs/omp
python3 $B render report.html --size 584x330 --scale 2 --out assets/report.png

# social preview
python3 $B social --name Flare --icon assets/flare-icon.svg --colors '#075985,#0ea5e9,#22d3ee' --prefix flare \
  --headline 'Change one thing. Keep it if the data agrees.' \
  --line 'Traces, scores with intervals, findings' --line 'Claude Code, omp, pi' --line 'Use it from the agent or by hand' \
  --hero assets/report.png --out assets/social-preview.png
```

The three diagrams are hand-maintained SVGs following `references/house-style.md` of the skill; render them with `python3 $B render assets/<name>.svg --size 1000x<height> --bg '#ffffff'` (and `--bg '#0d1117' --scheme dark`) to check both themes.

## Rules

- Do not recolor outside this palette.
- Never stretch the logo; keep its aspect ratio (`width="100%"` with the fixed `height` in the SVG).
- The icon must stay readable at 32 px.
- Every image in the README has alt text that describes its content.
- Repository content is English.
