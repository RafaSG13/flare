package charts

import (
	"image/color"
	"strings"

	"github.com/RafaSG13/flare/internal/compare"
	"github.com/RafaSG13/flare/internal/tui/theme"
)

// heatmapChart is a grid benchmarks x runs showing how far each value moved
// from the first run.
type heatmapChart struct{}

// Name implements Chart.
func (heatmapChart) Name() string { return "heatmap" }

// Applicable implements Chart: at least 3 runs and one benchmark measured in
// the first run and in some later one.
func (heatmapChart) Applicable(d Data) bool {
	names, _ := heatGrid(d)
	return len(d.Runs) >= 3 && len(names) >= 1
}

// heatCell is the change of one benchmark in one run versus the first run.
type heatCell struct {
	Pct float64 // positive = worse than the first run
	OK  bool    // false: benchmark missing in this run or base is 0
}

// heatGrid returns the benchmarks that appear in the first (oldest) run and
// in at least one other run, sorted as in the first run, and for each one a
// row with one cell per run in chronological order. The first column is
// always 0 %.
func heatGrid(d Data) ([]string, [][]heatCell) {
	runs := chronological(d)
	if len(runs) < 2 {
		return nil, nil
	}
	metric := metricOf(d)

	var names []string
	var grid [][]heatCell
	for _, b := range runs[0].Run.Benchmarks {
		first, ok := benchMedian(b, metric)
		if !ok {
			continue
		}
		row := make([]heatCell, len(runs))
		others := false
		for i, r := range runs {
			rb, found := findBenchmark(r.Run, b.Name)
			if !found {
				continue
			}
			v, ok := benchMedian(rb, metric)
			if !ok || first == 0 {
				continue
			}
			row[i] = heatCell{Pct: (v - first) / first * 100, OK: true}
			others = others || i > 0
		}
		if others {
			names = append(names, b.Name)
			grid = append(grid, row)
		}
	}
	return names, grid
}

// shade picks the character and color of a cell: the glyph gets denser with
// the magnitude of the change; worse is Bad, better is Good, noise Muted.
func shade(c heatCell, t theme.Theme) (string, color.Color) {
	if !c.OK {
		return "  ", t.Border
	}
	a := abs(c.Pct)
	glyph := "██"
	switch {
	case a < compare.DefaultThreshold:
		return "░░", t.Muted
	case a < 15:
		glyph = "▒▒"
	case a < 30:
		glyph = "▓▓"
	}
	if c.Pct > 0 {
		return glyph, t.Bad
	}
	return glyph, t.Good
}

// Render implements Chart. When there are more runs than columns fit, the
// newest ones are shown.
func (heatmapChart) Render(d Data, w, h int, t theme.Theme) string {
	names, grid := heatGrid(d)
	if len(names) == 0 {
		return message("heatmap: needs 3 runs sharing a benchmark", w, h, t)
	}
	if w < 12 || h < 2 {
		return message("heatmap: too small", w, h, t)
	}

	lw := labelWidth(names, w)
	cols := min(len(grid[0]), (w-lw-1)/2)
	if cols < 1 {
		return message("heatmap: too small", w, h, t)
	}
	first := len(grid[0]) - cols

	lines := []string{style(t.Muted).Render(truncate("change vs first run, oldest → newest", w))}
	for i, name := range names {
		if len(lines) >= h {
			break
		}
		var sb strings.Builder
		sb.WriteString(padRight(name, lw) + " ")
		for _, c := range grid[i][first:] {
			glyph, col := shade(c, t)
			sb.WriteString(style(col).Render(glyph))
		}
		lines = append(lines, sb.String())
	}
	return finish(strings.Join(lines, "\n"), w, h)
}
