package charts

import (
	"fmt"
	"slices"
	"strings"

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

// Render implements Chart.
func (deltaChart) Render(d Data, w, h int, t theme.Theme) string {
	rows := deltaRows(d)
	if len(rows) == 0 {
		return message("no benchmarks to compare", w, h, t)
	}
	if w < 24 || h < 1 {
		return message("delta: too small", w, h, t)
	}

	names := make([]string, len(rows))
	maxAbs := 0.0
	for i, r := range rows {
		names[i] = r.Name
		maxAbs = max(maxAbs, abs(r.Pct))
	}
	lw := labelWidth(names, w)
	const valueW = 9 // " +123.4%"
	half := (w - lw - 1 - valueW - 1) / 2
	if half < 1 {
		return message("delta: too small", w, h, t)
	}

	var lines []string
	for _, r := range rows {
		if len(lines) >= h {
			break
		}
		cells := 0
		if maxAbs > 0 {
			cells = int(abs(r.Pct)/maxAbs*float64(half) + 0.5)
		}
		bar := strings.Repeat("█", cells)
		left, right := strings.Repeat(" ", half), strings.Repeat(" ", half)
		color := style(t.Muted)
		switch {
		case r.Pct > 0:
			color = style(t.Bad)
			right = color.Render(bar) + strings.Repeat(" ", half-cells)
		case r.Pct < 0:
			color = style(t.Good)
			left = strings.Repeat(" ", half-cells) + color.Render(bar)
		}
		lines = append(lines, padRight(r.Name, lw)+" "+left+style(t.Border).Render("│")+right+
			color.Render(fmt.Sprintf(" %+.1f%%", r.Pct)))
	}
	return finish(strings.Join(lines, "\n"), w, h)
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}
