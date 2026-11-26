package charts

import (
	"fmt"
	"slices"
	"strings"

	"github.com/RafaSG13/flare/internal/compare"
	"github.com/RafaSG13/flare/internal/tui/theme"
)

// deltaChart draws the percentage change of each benchmark as bars growing
// left (better) or right (worse) from a central axis.
type deltaChart struct{}

// Name implements Chart.
func (deltaChart) Name() string { return "delta" }

// Applicable implements Chart: at least one benchmark has a valid delta.
func (deltaChart) Applicable(d Data) bool { return hasValidMetric(d, metricOf(d)) }

// deltaRow is the data of one benchmark in the delta chart.
type deltaRow struct {
	Name string
	Pct  float64 // positive = head is worse
}

// deltaRows returns one row per benchmark with a valid delta, sorted by
// percentage, worst (largest) first; ties keep name order.
func deltaRows(d Data) []deltaRow {
	var rows []deltaRow
	for _, b := range d.Report.Benchmarks {
		if m, ok := metricDelta(b, metricOf(d)); ok {
			rows = append(rows, deltaRow{Name: b.Name, Pct: m.DeltaPct})
		}
	}
	slices.SortStableFunc(rows, func(a, b deltaRow) int {
		switch {
		case a.Pct > b.Pct:
			return -1
		case a.Pct < b.Pct:
			return 1
		}
		return 0
	})
	return rows
}

// Hint implements Chart.
func (deltaChart) Hint(d Data) string {
	return fmt.Sprintf("vs base · right = worse · ┆ ±%g%%", thresholdOf(d))
}

// Render implements Chart. Bars of changes inside the threshold are muted;
// the dotted marks show where ±threshold falls on the scale.
func (deltaChart) Render(d Data, w, h int, t theme.Theme) string {
	rows := deltaRows(d)
	if len(rows) == 0 {
		return message("no benchmarks to compare", w, h, t)
	}
	if w < 24 || h < 1 {
		return message("delta: too small", w, h, t)
	}

	thr := thresholdOf(d)
	names := make([]string, len(rows))
	maxAbs := 0.0
	for i, r := range rows {
		names[i] = DisplayName(r.Name)
		maxAbs = max(maxAbs, abs(r.Pct))
	}
	lw := labelWidth(names, w)
	const valueW = 9 // " +123.4%"
	half := (w - lw - 1 - valueW - 1) / 2
	if half < 1 {
		return message("delta: too small", w, h, t)
	}
	scale := max(maxAbs, 2*thr)
	tc := int(thr/scale*float64(half) + 0.5)
	mark := style(t.Border).Render("┆")

	var lines []string
	for i, r := range rows {
		if len(lines) >= h {
			break
		}
		col := style(verdictColor(t, compare.Classify(r.Pct, thr)))
		cells := int(abs(r.Pct)/scale*float64(half) + 0.5)
		left, right := make([]string, half), make([]string, half)
		for j := range left {
			left[j], right[j] = " ", " "
		}
		if tc >= 1 && tc <= half {
			right[tc-1], left[half-tc] = mark, mark
		}
		for dist := 1; dist <= min(cells, half); dist++ {
			switch {
			case r.Pct > 0:
				right[dist-1] = col.Render("█")
			case r.Pct < 0:
				left[half-dist] = col.Render("█")
			}
		}
		lines = append(lines, padRight(names[i], lw)+" "+strings.Join(left, "")+style(t.Border).Render("│")+
			strings.Join(right, "")+col.Render(fmt.Sprintf(" %+.1f%%", r.Pct)))
	}
	return finish(strings.Join(lines, "\n"), w, h)
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}
