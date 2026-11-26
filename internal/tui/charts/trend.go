package charts

import (
	"fmt"
	"math"
	"slices"

	"charm.land/lipgloss/v2"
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

// Hint implements Chart.
func (trendChart) Hint(Data) string {
	return "oldest → newest · ● = compared"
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

	tr := compare.DetectTrend(points, thresholdOf(d))
	label := TrendLabel(tr, len(points))
	col := TrendColor(t, tr, len(points))
	title := style(t.Text).Render(truncate(fmt.Sprintf("%s · %s  ", DisplayName(name), metricOf(d)), w-lipgloss.Width(label)-1)) +
		style(col).Render(label)

	lo, hi := math.Inf(1), math.Inf(-1)
	longest := 0
	for _, p := range points {
		lo, hi = math.Min(lo, p.Value), math.Max(hi, p.Value)
		longest = max(longest, lipgloss.Width(PointLabel(p)))
	}
	last := float64(len(points) - 1)
	xFmt := func(_ int, v float64) string { return PointLabel(points[int(math.Round(v))]) }
	plot := newPlot(w, h-1, 0, last, lo, hi, max(10, longest+2), xFmt, t)
	plot.DrawXYAxisAndLabel()
	for i := 1; i < len(points); i++ {
		plot.DrawBrailleLineWithStyle(
			canvas.Float64Point{X: float64(i - 1), Y: points[i-1].Value},
			canvas.Float64Point{X: float64(i), Y: points[i].Value},
			style(col),
		)
	}
	for _, m := range comparedMarks(d, points) {
		plot.DrawRuneWithStyle(canvas.Float64Point{X: float64(m), Y: points[m].Value}, '●', style(t.Accent))
	}
	return finish(title+"\n"+plot.View(), w, h)
}

// comparedMarks returns the indexes of points that belong to the base or to
// the head run (same date and commit). Nothing is marked when the runs are
// unknown.
func comparedMarks(d Data, points []compare.Point) []int {
	var marks []int
	for _, find := range []func(Data) (model.Run, bool){baseRun, headRun} {
		r, ok := find(d)
		if !ok {
			continue
		}
		for i, p := range points {
			if p.Date.Equal(r.Meta.Date) && p.Commit == r.Meta.Commit && !slices.Contains(marks, i) {
				marks = append(marks, i)
			}
		}
	}
	return marks
}
