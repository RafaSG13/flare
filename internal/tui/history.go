package tui

import (
	"fmt"
	"strings"

	"github.com/RafaSG13/flare/internal/compare"
	"github.com/RafaSG13/flare/internal/model"
	"github.com/RafaSG13/flare/internal/tui/charts"
)

// trendMark returns the text and style of a trend: ▲ regression (bad),
// ▼ improvement (good), · stable.
func (s styles) trendMark(t compare.Trend) string {
	switch t {
	case compare.TrendRegressing:
		return s.bad.Render("▲ regression")
	case compare.TrendImproving:
		return s.good.Render("▼ improvement")
	default:
		return s.muted.Render("· stable")
	}
}

// historyPoints returns the series of benchmark/metric over every loaded run.
func (m Model) historyPoints(benchmark string) []compare.Point {
	runs := make([]model.Run, len(m.runs))
	for i, r := range m.runs {
		runs[i] = r.Run
	}
	return compare.Series(runs, benchmark, m.metric)
}

// renderHistory draws the content of the history panel for benchmark: the
// sparkline, the trend mark and the newest points that fit in h lines.
func (m Model) renderHistory(benchmark string, w, h int) string {
	points := m.historyPoints(benchmark)
	if len(points) == 0 {
		return m.st.muted.Render("No history for " + benchmark + " (" + m.metric + ")")
	}

	values := make([]float64, len(points))
	for i, p := range points {
		values[i] = p.Value
	}
	// Only the last w values fit in the panel.
	shown := values[max(len(values)-w, 0):]

	var b strings.Builder
	b.WriteString(m.st.text.Render(truncate(benchmark, w)))
	b.WriteString("\n")
	b.WriteString(m.st.series.Render(charts.Sparkline(shown)))
	b.WriteString("  " + m.st.trendMark(compare.DetectTrend(points, m.opts.Threshold)))
	b.WriteString("\n")

	// Newest points first, as many as fit below the three lines above.
	for i := len(points) - 1; i >= 0 && h-3-(len(points)-1-i) > 0; i-- {
		p := points[i]
		line := fmt.Sprintf("%s  %-8s %s", p.Date.Format("2006-01-02 15:04"), truncate(p.Commit, 8), formatValue(p.Value))
		b.WriteString("\n" + m.st.muted.Render(truncate(line, w)))
	}
	return b.String()
}
