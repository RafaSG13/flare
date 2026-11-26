package charts

import (
	"fmt"
	"math"

	"github.com/NimbleMarkets/ntcharts/v2/canvas"

	"github.com/RafaSG13/flare/internal/compare"
	"github.com/RafaSG13/flare/internal/model"
	"github.com/RafaSG13/flare/internal/tui/theme"
)

// trendChart draws the history of one benchmark across runs as a line.
type trendChart struct{}

// Name implements Chart.
func (trendChart) Name() string { return "trend" }

// Applicable implements Chart: the focused benchmark appears in at least
// three runs, the minimum DetectTrend needs.
func (trendChart) Applicable(d Data) bool {
	_, points := trendPoints(d)
	return len(points) >= 3
}

// focusName returns the benchmark per-benchmark charts should draw: d.Focus,
// else the first benchmark of the report, else the first one of the head run
// (or of the first run when the head is unknown).
func focusName(d Data) string {
	if d.Focus != "" {
		return d.Focus
	}
	if len(d.Report.Benchmarks) > 0 {
		return d.Report.Benchmarks[0].Name
	}
	if r, ok := headRun(d); ok && len(r.Benchmarks) > 0 {
		return r.Benchmarks[0].Name
	}
	if len(d.Runs) > 0 && len(d.Runs[0].Run.Benchmarks) > 0 {
		return d.Runs[0].Run.Benchmarks[0].Name
	}
	return ""
}

// trendPoints returns the focused benchmark and its chronological series of
// the selected metric.
func trendPoints(d Data) (string, []compare.Point) {
	name := focusName(d)
	if name == "" {
		return "", nil
	}
	runs := make([]model.Run, len(d.Runs))
	for i, r := range d.Runs {
		runs[i] = r.Run
	}
	return name, compare.Series(runs, name, metricOf(d))
}

// Render implements Chart.
func (trendChart) Render(d Data, w, h int, t theme.Theme) string {
	name, points := trendPoints(d)
	if len(points) < 3 {
		return message("trend: needs at least 3 runs of the benchmark", w, h, t)
	}
	if w < 20 || h < 6 {
		return message("trend: too small", w, h, t)
	}

	// Title with the detected trend.
	mark, color := "→ stable", t.Muted
	switch compare.DetectTrend(points, 0) {
	case compare.TrendImproving:
		mark, color = "↓ improving", t.Good
	case compare.TrendRegressing:
		mark, color = "↑ regressing", t.Bad
	}
	title := style(t.Text).Render(truncate(fmt.Sprintf("%s (%s) ", name, metricOf(d)), w-len(mark)-1)) +
		style(color).Render(mark)

	lo, hi := math.Inf(1), math.Inf(-1)
	for _, p := range points {
		lo, hi = math.Min(lo, p.Value), math.Max(hi, p.Value)
	}
	last := float64(len(points) - 1)
	xFmt := func(_ int, v float64) string { return pointLabel(points[int(math.Round(v))]) }
	plot := newPlot(w, h-1, 0, last, lo, hi, 10, xFmt, t)
	plot.DrawXYAxisAndLabel()
	for i := 1; i < len(points); i++ {
		plot.DrawBrailleLineWithStyle(
			canvas.Float64Point{X: float64(i - 1), Y: points[i-1].Value},
			canvas.Float64Point{X: float64(i), Y: points[i].Value},
			style(color),
		)
	}
	return finish(title+"\n"+plot.View(), w, h)
}

// pointLabel is the X axis label of a point: its commit, or its date.
func pointLabel(p compare.Point) string {
	if p.Commit != "" {
		return truncate(p.Commit, 7)
	}
	return p.Date.Format("01-02")
}
