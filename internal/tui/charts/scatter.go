package charts

import (
	"math"
	"strings"

	"github.com/NimbleMarkets/ntcharts/v2/canvas"

	"github.com/RafaSG13/flare/internal/model"
	"github.com/RafaSG13/flare/internal/tui/theme"
)

// scatterChart plots ns/op against allocs/op, one dot per benchmark of the
// head run.
type scatterChart struct{}

// Name implements Chart.
func (scatterChart) Name() string { return "scatter" }

// Applicable implements Chart: at least two benchmarks of the head run have
// both metrics.
func (scatterChart) Applicable(d Data) bool { return len(scatterPoints(d)) >= 2 }

// scatterPoint is one benchmark of the scatter plot.
type scatterPoint struct {
	Name   string
	Ns     float64 // x
	Allocs float64 // y
}

// scatterPoints returns the head run benchmarks that report both ns/op and
// allocs/op, in run order.
func scatterPoints(d Data) []scatterPoint {
	run, ok := headRun(d)
	if !ok {
		return nil
	}
	var pts []scatterPoint
	for _, b := range run.Benchmarks {
		ns, okNs := benchMedian(b, model.MetricNsPerOp)
		al, okAl := benchMedian(b, model.MetricAllocsPerOp)
		if okNs && okAl {
			pts = append(pts, scatterPoint{Name: b.Name, Ns: ns, Allocs: al})
		}
	}
	return pts
}

// marker is the letter that identifies the i-th point in the legend.
func marker(i int) rune {
	if i < 26 {
		return rune('a' + i)
	}
	return '●'
}

// Render implements Chart.
func (scatterChart) Render(d Data, w, h int, t theme.Theme) string {
	pts := scatterPoints(d)
	if len(pts) < 2 {
		return message("scatter: needs 2 benchmarks with ns/op and allocs/op", w, h, t)
	}
	if w < 20 || h < 6 {
		return message("scatter: too small", w, h, t)
	}

	minX, maxX := math.Inf(1), math.Inf(-1)
	minY, maxY := math.Inf(1), math.Inf(-1)
	for _, p := range pts {
		minX, maxX = math.Min(minX, p.Ns), math.Max(maxX, p.Ns)
		minY, maxY = math.Min(minY, p.Allocs), math.Max(maxY, p.Allocs)
	}
	if maxX == minX {
		minX, maxX = minX-1, maxX+1
	}
	xFmt := func(_ int, v float64) string { return formatValue(v) }
	// The last row is the legend; the title row says what the axes are.
	plot := newPlot(w, h-2, minX, maxX, minY, maxY, 12, xFmt, t)
	plot.DrawXYAxisAndLabel()
	var legend []string
	for i, p := range pts {
		plot.DrawRuneWithStyle(canvas.Float64Point{X: p.Ns, Y: p.Allocs}, marker(i), style(seriesColor(t, i)))
		legend = append(legend, style(seriesColor(t, i)).Render(string(marker(i)))+" "+p.Name)
	}
	title := style(t.Text).Render("allocs/op (y) vs ns/op (x)")
	return finish(title+"\n"+plot.View()+"\n"+strings.Join(legend, "  "), w, h)
}
