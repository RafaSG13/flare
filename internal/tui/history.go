package tui

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/RafaSG13/flare/internal/compare"
	"github.com/RafaSG13/flare/internal/model"
	"github.com/RafaSG13/flare/internal/tui/charts"
)

// Column widths of the runs table of the history screen.
const (
	colRun    = 16
	colCommit = 7
	colDate   = 16
	colVsPrev = 8
)

// historyPoints returns the series of the benchmark shown in the history
// screen over every loaded run.
func (m Model) historyPoints() []compare.Point {
	runs := make([]model.Run, len(m.runs))
	for i, r := range m.runs {
		runs[i] = r.Run
	}
	return compare.Series(runs, m.historyOf, m.metric)
}

// historyBody is the body of the history screen: the trend line on top and,
// below it, one row per run (newest first) with the change from the previous
// run and the biggest step marked.
func (m Model) historyBody(body panelSize) string {
	top, bottom := split(body)
	points := m.historyPoints()

	d := charts.Data{Runs: m.runs, Metric: m.metric, Focus: m.historyOf, Threshold: m.opts.Threshold}
	if m.historyBack == viewCompare && len(m.marked) == maxMarked {
		d.BaseID, d.HeadID = m.marked[0], m.marked[1]
	}
	chart := ""
	if c, ok := charts.ByName("trend"); ok {
		chart = c.Render(d, top.W-2, top.H-3, m.th)
	}

	title := "Runs · " + charts.DisplayName(m.historyOf) + " · " + m.metric
	table := m.st.muted.Render("No history for " + charts.DisplayName(m.historyOf) + " (" + m.metric + ")")
	if len(points) > 0 {
		table = m.renderHistoryRuns(points, bottom.W-2, bottom.H-3)
	}
	return lipgloss.JoinVertical(lipgloss.Left,
		m.st.renderPanel("Trend", chart, top),
		m.st.renderPanel(title, table, bottom))
}

// renderHistoryRuns draws points newest first, as many rows as fit in h lines
// (header included) and w columns.
func (m Model) renderHistoryRuns(points []compare.Point, w, h int) string {
	thr := m.opts.Threshold
	sum := compare.Summarize(points, thr)

	header := pad("RUN", colRun) + " " + pad("COMMIT", colCommit) + " " + pad("DATE", colDate) +
		" " + padLeft("VALUE", colValue) + " " + padLeft("VS PREV", colVsPrev)
	var b strings.Builder
	b.WriteString(m.st.header.Render(truncate(header, w)))

	for n, i := 0, len(points)-1; i >= 0 && n < max(h-1, 1); n, i = n+1, i-1 {
		p := points[i]
		label := p.Label
		if label == "" {
			label = "—"
		}
		line := m.st.text.Render(pad(label, colRun)) + " " + m.st.muted.Render(pad(p.Commit, colCommit)) +
			" " + m.st.muted.Render(pad(p.Date.Format("2006-01-02 15:04"), colDate)) +
			" " + m.st.text.Render(padLeft(charts.FormatValue(p.Value), colValue)) + " "

		vs := padLeft("", colVsPrev)
		if i > 0 && points[i-1].Value != 0 {
			pct := (p.Value - points[i-1].Value) / points[i-1].Value * 100
			vs = m.st.verdict(compare.Classify(pct, thr)).Render(padLeft(fmt.Sprintf("%+.1f%%", pct), colVsPrev))
		}
		line += vs
		if sum.HasBiggest && sum.Biggest.Index == i {
			line += m.st.muted.Render(" ← biggest step")
		}
		b.WriteString("\n" + lipgloss.NewStyle().MaxWidth(w).Render(line))
	}
	return b.String()
}

// historyHeader: the benchmark, then its trend, total change, and where the
// biggest step happened.
func (m Model) historyHeader() (string, string) {
	line1 := m.st.title.Render("FLARE") + m.st.text.Render(" · History · "+charts.DisplayName(m.historyOf))

	points := m.historyPoints()
	if len(points) == 0 {
		return line1, m.st.muted.Render("no data") + m.thresholdNote()
	}
	thr := m.opts.Threshold
	sum := compare.Summarize(points, thr)

	trendStyle := lipgloss.NewStyle().Foreground(charts.TrendColor(m.th, sum.Trend, sum.Points))
	line2 := trendStyle.Render(charts.TrendLabel(sum.Trend, sum.Points))
	if sum.TotalValid {
		line2 += m.st.text.Render(fmt.Sprintf(" · total %+.1f%% since %s", sum.TotalPct, charts.PointLabel(points[0])))
	} else {
		line2 += m.st.text.Render(" · total n/a")
	}
	if sum.HasBiggest {
		p := points[sum.Biggest.Index]
		step := fmt.Sprintf(" · biggest step %+.1f%% at %s", sum.Biggest.DeltaPct, charts.PointLabel(p))
		if p.Commit != "" {
			step += " (" + p.Commit + ")"
		}
		line2 += m.st.text.Render(step)
	} else {
		line2 += m.st.muted.Render(fmt.Sprintf(" · no step above ±%g%%", thr))
	}
	return line1, line2 + m.thresholdNote()
}
