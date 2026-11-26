package charts

import (
	"fmt"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/RafaSG13/flare/internal/tui/theme"
)

// distributionChart draws a boxplot of the samples of each benchmark of the
// head run.
type distributionChart struct{}

// Name implements Chart.
func (distributionChart) Name() string { return "distribution" }

// Applicable implements Chart: some head benchmark has more than one sample
// of the metric.
func (distributionChart) Applicable(d Data) bool { return len(boxRows(d)) > 0 }

// boxRow is the five-number summary of one benchmark.
type boxRow struct {
	Name                     string
	N                        int
	Min, Q1, Median, Q3, Max float64
}

// boxRows summarizes, for the head run, every benchmark with more than one
// sample of the selected metric.
func boxRows(d Data) []boxRow {
	run, ok := headRun(d)
	if !ok {
		return nil
	}
	var rows []boxRow
	for _, b := range run.Benchmarks {
		vals := sampleValues(b, metricOf(d))
		if len(vals) < 2 {
			continue
		}
		slices.Sort(vals)
		rows = append(rows, boxRow{
			Name: b.Name, N: len(vals),
			Min: vals[0], Q1: Quantile(vals, 0.25), Median: Quantile(vals, 0.5),
			Q3: Quantile(vals, 0.75), Max: vals[len(vals)-1],
		})
	}
	return rows
}

// ratio returns v relative to the row median, so every row is centered on 1.
func (r boxRow) ratio(v float64) float64 {
	if r.Median == 0 {
		return 1
	}
	return v / r.Median
}

// Render implements Chart. Every row is scaled relative to its own median
// (the median sits in the same column for all rows), which makes the noise of
// benchmarks of very different magnitude comparable.
func (distributionChart) Render(d Data, w, h int, t theme.Theme) string {
	rows := boxRows(d)
	if len(rows) == 0 {
		return message("distribution: needs benchmarks with several samples", w, h, t)
	}
	if w < 30 || h < 2 {
		return message("distribution: too small", w, h, t)
	}

	names := make([]string, len(rows))
	lo, hi := 1.0, 1.0
	for i, r := range rows {
		names[i] = r.Name
		lo, hi = min(lo, r.ratio(r.Min)), max(hi, r.ratio(r.Max))
	}
	lw := labelWidth(names, w)
	const valueW = 8 // " 1.23M"
	bw := w - lw - 1 - valueW
	if bw < 5 {
		return message("distribution: too small", w, h, t)
	}
	// col maps a ratio to a column of the box area; the range is widened a
	// little when all samples are identical.
	if hi-lo < 1e-9 {
		lo, hi = lo-0.01, hi+0.01
	}
	col := func(v float64) int {
		return int((v-lo)/(hi-lo)*float64(bw-1) + 0.5)
	}

	lines := []string{style(t.Muted).Render(truncate(fmt.Sprintf("%s: min ├─ q1 ▓ median █ q3 ▓ ─┤ max (per-row scale)", metricOf(d)), w))}
	for _, r := range rows {
		if len(lines) >= h {
			break
		}
		lines = append(lines, padRight(r.Name, lw)+" "+drawBox(r, col, bw, t)+" "+formatValue(r.Median))
	}
	return finish(strings.Join(lines, "\n"), w, h)
}

// drawBox renders one boxplot row of exactly bw cells.
func drawBox(r boxRow, col func(float64) int, bw int, t theme.Theme) string {
	cells := make([]string, bw)
	for i := range cells {
		cells[i] = " "
	}
	set := func(from, to int, glyph string, s lipgloss.Style) {
		for i := max(from, 0); i <= min(to, bw-1); i++ {
			cells[i] = s.Render(glyph)
		}
	}
	whisker := style(t.Muted)
	box := style(t.Primary)
	med := style(t.Accent)

	cMin, cQ1, cMed, cQ3, cMax := col(r.ratio(r.Min)), col(r.ratio(r.Q1)), col(r.ratio(r.Median)), col(r.ratio(r.Q3)), col(r.ratio(r.Max))
	set(cMin, cMax, "─", whisker)
	set(cQ1, cQ3, "▓", box)
	set(cMin, cMin, "├", whisker)
	set(cMax, cMax, "┤", whisker)
	set(cMed, cMed, "█", med)
	return strings.Join(cells, "")
}
