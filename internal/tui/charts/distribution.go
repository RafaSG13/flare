package charts

import (
	"fmt"
	"image/color"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/RafaSG13/flare/internal/compare"
	"github.com/RafaSG13/flare/internal/model"
	"github.com/RafaSG13/flare/internal/tui/theme"
)

// distributionChart draws, for each benchmark, a boxplot of the samples of
// the base run above one of the head run, on a shared scale.
type distributionChart struct{}

// Name implements Chart.
func (distributionChart) Name() string { return "distribution" }

// Applicable implements Chart: some benchmark has several samples of the
// metric in both the base and the head run.
func (distributionChart) Applicable(d Data) bool { return len(boxPairs(d)) > 0 }

// Hint implements Chart.
func (distributionChart) Hint(Data) string {
	return "base above head · overlap = noise"
}

// boxRow is the five-number summary of the samples of one benchmark.
type boxRow struct {
	Name                     string
	N                        int
	Min, Q1, Median, Q3, Max float64
}

// boxPair is the same benchmark in the base and in the head run.
type boxPair struct {
	Name       string
	Base, Head boxRow
}

// summarize returns the five-number summary of the samples of metric in b.
// ok is false with fewer than two samples.
func summarize(b model.Benchmark, metric string) (boxRow, bool) {
	vals := sampleValues(b, metric)
	if len(vals) < 2 {
		return boxRow{}, false
	}
	slices.Sort(vals)
	return boxRow{
		Name: b.Name, N: len(vals),
		Min: vals[0], Q1: Quantile(vals, 0.25), Median: Quantile(vals, 0.5),
		Q3: Quantile(vals, 0.75), Max: vals[len(vals)-1],
	}, true
}

// boxPairs returns, sorted by name, every benchmark present in both the base
// and the head run with at least two samples of the selected metric on each
// side.
func boxPairs(d Data) []boxPair {
	base, ok := baseRun(d)
	if !ok {
		return nil
	}
	head, ok := headRun(d)
	if !ok {
		return nil
	}
	var pairs []boxPair
	for _, hb := range head.Benchmarks {
		bb, ok := findBenchmark(base, hb.Name)
		if !ok {
			continue
		}
		br, ok := summarize(bb, metricOf(d))
		if !ok {
			continue
		}
		hr, ok := summarize(hb, metricOf(d))
		if !ok {
			continue
		}
		pairs = append(pairs, boxPair{Name: hb.Name, Base: br, Head: hr})
	}
	slices.SortFunc(pairs, func(a, b boxPair) int { return strings.Compare(a.Name, b.Name) })
	return pairs
}

// Render implements Chart. Each pair takes two lines and has its own scale,
// from the smallest to the largest sample of both sides, so the overlap of
// the boxes is what the eye compares.
func (distributionChart) Render(d Data, w, h int, t theme.Theme) string {
	pairs := boxPairs(d)
	if len(pairs) == 0 {
		return message("distribution: needs base and head with several samples", w, h, t)
	}
	if w < 30 || h < 2 {
		return message("distribution: too small", w, h, t)
	}

	thr := thresholdOf(d)
	names := make([]string, len(pairs))
	for i, p := range pairs {
		names[i] = DisplayName(p.Name)
	}
	lw := labelWidth(names, w)
	const (
		tagW   = 5 // "base " / "head "
		valueW = 9 // " +123.4%"
	)
	bw := w - lw - 1 - tagW - valueW
	if bw < 5 {
		return message("distribution: too small", w, h, t)
	}

	var lines []string
	for i, p := range pairs {
		if len(lines)+2 > h {
			break
		}
		lo, hi := min(p.Base.Min, p.Head.Min), max(p.Base.Max, p.Head.Max)
		if hi-lo < 1e-9 {
			pad := 1.0
			if lo != 0 {
				pad = abs(lo) * 0.01
			}
			lo, hi = lo-pad, hi+pad
		}
		col := func(v float64) int {
			return int((v-lo)/(hi-lo)*float64(bw-1) + 0.5)
		}

		change, changeColor := "n/a", t.Muted
		if p.Base.Median != 0 {
			pct := (p.Head.Median - p.Base.Median) / p.Base.Median * 100
			change = fmt.Sprintf("%+.1f%%", pct)
			changeColor = verdictColor(t, compare.Classify(pct, thr))
		}
		lines = append(lines,
			padRight(names[i], lw)+" "+style(t.Muted).Render("base ")+drawBox(p.Base, col, bw, t.Primary, t)+" "+FormatValue(p.Base.Median),
			padRight("", lw)+" "+style(t.Muted).Render("head ")+drawBox(p.Head, col, bw, t.Accent, t)+" "+style(changeColor).Render(change),
		)
	}
	return finish(strings.Join(lines, "\n"), w, h)
}

// drawBox renders one boxplot of exactly bw cells; col maps a sample value
// to a column.
func drawBox(r boxRow, col func(float64) int, bw int, boxColor color.Color, t theme.Theme) string {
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
	box := style(boxColor)
	med := style(t.Text)

	cMin, cQ1, cMed, cQ3, cMax := col(r.Min), col(r.Q1), col(r.Median), col(r.Q3), col(r.Max)
	set(cMin, cMax, "─", whisker)
	set(cQ1, cQ3, "▓", box)
	set(cMin, cMin, "├", whisker)
	set(cMax, cMax, "┤", whisker)
	set(cMed, cMed, "█", med)
	return strings.Join(cells, "")
}
