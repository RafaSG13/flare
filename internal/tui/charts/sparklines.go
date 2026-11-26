package charts

import (
	"math"
	"slices"
	"strings"

	"github.com/RafaSG13/flare/internal/compare"
	"github.com/RafaSG13/flare/internal/tui/theme"
)

// sparkChars are the eight levels of a sparkline, lowest first.
var sparkChars = []rune("▁▂▃▄▅▆▇█")

// Sparkline draws values as a row of block characters scaled between their
// minimum and maximum: index = round((v-min)/(max-min)*7). Constant input
// gives all "▄" and empty input gives "".
func Sparkline(values []float64) string {
	if len(values) == 0 {
		return ""
	}
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, v := range values {
		lo, hi = math.Min(lo, v), math.Max(hi, v)
	}
	var sb strings.Builder
	for _, v := range values {
		idx := 3 // middle level when there is no range
		if hi > lo {
			idx = int(math.Round((v - lo) / (hi - lo) * 7))
		}
		sb.WriteRune(sparkChars[idx])
	}
	return sb.String()
}

// sparklinesChart draws one sparkline per benchmark across runs.
type sparklinesChart struct{}

// Name implements Chart.
func (sparklinesChart) Name() string { return "sparklines" }

// Applicable implements Chart: at least two runs.
func (sparklinesChart) Applicable(d Data) bool { return len(d.Runs) >= 2 }

// sparkRow is the history of one benchmark.
type sparkRow struct {
	Name   string
	Values []float64 // chronological, runs without the benchmark skipped
}

// sparkRows returns, for every benchmark seen in any run (sorted by name),
// its chronological median values of the selected metric. Benchmarks with
// fewer than two values are left out: they have no history to draw.
func sparkRows(d Data) []sparkRow {
	runs := chronological(d)
	seen := make(map[string]bool)
	var names []string
	for _, r := range runs {
		for _, b := range r.Run.Benchmarks {
			if !seen[b.Name] {
				seen[b.Name] = true
				names = append(names, b.Name)
			}
		}
	}
	// Sorting keeps the rows stable when runs are added.
	slices.Sort(names)

	var rows []sparkRow
	for _, name := range names {
		var vals []float64
		for _, r := range runs {
			if b, ok := findBenchmark(r.Run, name); ok {
				if v, ok := benchMedian(b, metricOf(d)); ok {
					vals = append(vals, v)
				}
			}
		}
		if len(vals) >= 2 {
			rows = append(rows, sparkRow{Name: name, Values: vals})
		}
	}
	return rows
}

// Render implements Chart. The line is green when the benchmark is improving,
// red when regressing and muted otherwise; if there are more runs than
// columns, the newest are shown.
func (sparklinesChart) Render(d Data, w, h int, t theme.Theme) string {
	rows := sparkRows(d)
	if len(rows) == 0 {
		return message("sparklines: needs a benchmark in 2 runs", w, h, t)
	}
	if w < 16 || h < 1 {
		return message("sparklines: too small", w, h, t)
	}

	names := make([]string, len(rows))
	for i, r := range rows {
		names[i] = r.Name
	}
	lw := labelWidth(names, w)
	const valueW = 8
	sw := w - lw - 1 - valueW
	if sw < 2 {
		return message("sparklines: too small", w, h, t)
	}

	var lines []string
	for _, r := range rows {
		if len(lines) >= h {
			break
		}
		vals := r.Values
		if len(vals) > sw {
			vals = vals[len(vals)-sw:]
		}
		col := t.Muted
		points := make([]compare.Point, len(vals))
		for i, v := range vals {
			points[i] = compare.Point{Value: v}
		}
		switch compare.DetectTrend(points, 0) {
		case compare.TrendImproving:
			col = t.Good
		case compare.TrendRegressing:
			col = t.Bad
		}
		lines = append(lines, padRight(r.Name, lw)+" "+style(col).Render(padRight(Sparkline(vals), sw))+" "+formatValue(vals[len(vals)-1]))
	}
	return finish(strings.Join(lines, "\n"), w, h)
}
