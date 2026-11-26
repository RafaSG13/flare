package charts

import (
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/RafaSG13/flare/internal/compare"
	"github.com/RafaSG13/flare/internal/tui/theme"
)

// barsChart draws base and head values of each benchmark as paired bars.
type barsChart struct{}

// Name implements Chart.
func (barsChart) Name() string { return "bars" }

// Applicable implements Chart: at least one benchmark has a valid delta.
func (barsChart) Applicable(d Data) bool { return hasValidMetric(d, metricOf(d)) }

// barRow is the data of one benchmark in the bars chart.
type barRow struct {
	Name    string
	Base    float64
	Head    float64
	Verdict compare.Verdict
}

// barRows extracts one row per benchmark with a valid value of the selected
// metric, in report order.
func barRows(d Data) []barRow {
	var rows []barRow
	for _, b := range d.Report.Benchmarks {
		m, ok := metricDelta(b, metricOf(d))
		if !ok {
			continue
		}
		rows = append(rows, barRow{Name: b.Name, Base: m.Base, Head: m.Head, Verdict: b.Verdict})
	}
	return rows
}

// Render implements Chart. Each benchmark takes two rows (base, head); when
// the height does not allow all of them, the first ones are shown.
func (barsChart) Render(d Data, w, h int, t theme.Theme) string {
	rows := barRows(d)
	if len(rows) == 0 {
		return message("no benchmarks to compare", w, h, t)
	}
	if w < 24 || h < 2 {
		return message("bars: too small", w, h, t)
	}

	names := make([]string, len(rows))
	maxV := 0.0
	for i, r := range rows {
		names[i] = r.Name
		maxV = max(maxV, r.Base, r.Head)
	}
	lw := labelWidth(names, w)
	const valueW = 7 // room for "1.23M" plus a space
	barW := w - lw - 1 - valueW
	if maxV <= 0 || barW < 1 {
		return message("bars: too small", w, h, t)
	}

	var lines []string
	for _, r := range rows {
		if len(lines)+2 > h {
			break
		}
		base := style(seriesColor(t, 0)).Render(hbar(r.Base/maxV, barW))
		head := style(verdictColor(t, r.Verdict)).Render(hbar(r.Head/maxV, barW))
		lines = append(lines,
			padRight(r.Name, lw)+" "+padBar(base, barW)+" "+formatValue(r.Base),
			strings.Repeat(" ", lw)+" "+padBar(head, barW)+" "+formatValue(r.Head),
		)
	}
	return finish(strings.Join(lines, "\n"), w, h)
}

// padBar pads an already styled bar with spaces to width columns.
func padBar(bar string, width int) string {
	return bar + strings.Repeat(" ", max(width-lipgloss.Width(bar), 0))
}
