package tui

import (
	"fmt"
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/RafaSG13/flare/internal/compare"
	"github.com/RafaSG13/flare/internal/model"
	"github.com/RafaSG13/flare/internal/tui/charts"
)

// trendRow is one benchmark of the Trends table: its series of the selected
// metric over every run and a summary of it.
type trendRow struct {
	Name   string
	Points []compare.Point
	Values []float64
	Sum    compare.Summary
}

// Columns of the Trends table; the name and the step column take what is
// left. trendFixed is every fixed column plus its separator and the cursor.
const (
	colHistory = 12
	colLatest  = 7
	colTotal   = 8
	colLast    = 8
	colTrend   = 13
	trendFixed = cursorWidth + (colHistory + 1) + (colLatest + 1) + (colTotal + 1) + (colLast + 1) + (colTrend + 1)

	minStepAvail = 34 // room left for name + step needed to show the step column
	maxStepCol   = 30
	minNameStep  = 14 // room kept for the name when the step column is shown
)

// sparkLen is how many of the newest values the HISTORY column draws.
const sparkLen = colHistory

// trendRows returns the benchmarks of the runs that match the filter.
func (m Model) trendRows() []trendRow { return m.buildTrendRows(m.filter) }

// buildTrendRows returns, for every benchmark present in any run whose name
// contains filter (case-insensitive), the series of the selected metric over
// all runs and its summary. Benchmarks without a value of the metric are
// left out. sortByDelta puts the biggest total increase first and rows with
// no valid total last; sortByName sorts alphabetically.
func (m Model) buildTrendRows(filter string) []trendRow {
	filter = strings.ToLower(filter)
	runs := make([]model.Run, len(m.runs))
	var names []string
	for i, r := range m.runs {
		runs[i] = r.Run
		for _, b := range r.Run.Benchmarks {
			if strings.Contains(strings.ToLower(b.Name), filter) && !slices.Contains(names, b.Name) {
				names = append(names, b.Name)
			}
		}
	}

	var rows []trendRow
	for _, name := range names {
		points := compare.Series(runs, name, m.metric)
		if len(points) == 0 {
			continue
		}
		values := make([]float64, len(points))
		for i, p := range points {
			values[i] = p.Value
		}
		rows = append(rows, trendRow{
			Name: name, Points: points, Values: values,
			Sum: compare.Summarize(points, m.opts.Threshold),
		})
	}

	slices.SortStableFunc(rows, func(a, b trendRow) int {
		if m.sort == sortByDelta {
			switch {
			case a.Sum.TotalValid && b.Sum.TotalValid:
				if c := compareFloat(b.Sum.TotalPct, a.Sum.TotalPct); c != 0 {
					return c
				}
			case a.Sum.TotalValid:
				return -1
			case b.Sum.TotalValid:
				return 1
			}
		}
		return strings.Compare(a.Name, b.Name)
	})
	return rows
}

// sparkFor draws the newest values as a sparkline. When the whole range is
// smaller than threshold percent of the median the line is drawn flat, so
// noise does not look like a trend.
func sparkFor(values []float64, threshold float64) string {
	if len(values) == 0 {
		return ""
	}
	values = values[max(len(values)-sparkLen, 0):]
	sorted := slices.Sorted(slices.Values(values))
	lo, hi, med := sorted[0], sorted[len(sorted)-1], sorted[len(sorted)/2]
	if hi == lo || (med != 0 && (hi-lo)/abs(med)*100 < threshold) {
		return charts.Sparkline(make([]float64, len(values)))
	}
	return charts.Sparkline(values)
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

// handleTrendsKey handles the keys of the Trends screen.
func (m Model) handleTrendsKey(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	rows := m.trendRows()
	switch {
	case key.Matches(msg, m.keys.Back, m.keys.Trends):
		m.mode = viewList
	case key.Matches(msg, m.keys.Up):
		m.trendCursor = max(m.trendCursor-1, 0)
	case key.Matches(msg, m.keys.Down):
		m.trendCursor = min(m.trendCursor+1, max(len(rows)-1, 0))
	case key.Matches(msg, m.keys.Sort):
		m.sort = m.sort.toggled()
		m.trendCursor = 0
	case key.Matches(msg, m.keys.Filter):
		m.filtering = true
		m.input.SetValue(m.filter)
		return m, m.input.Focus()
	case key.Matches(msg, m.keys.Metric):
		m.nextMetric()
		m.trendCursor = 0
	case key.Matches(msg, m.keys.History):
		if m.trendCursor >= 0 && m.trendCursor < len(rows) {
			m.historyOf, m.historyBack = rows[m.trendCursor].Name, viewTrends
			m.mode = viewHistory
		}
	}
	return m, nil
}

// trendsHeader: which runs the screen covers, then how many benchmarks are
// worsening, improving or stable over all of them (ignoring the filter).
func (m Model) trendsHeader() (string, string) {
	line1 := m.st.title.Render("FLARE") + m.st.text.Render(" · Trends · ")
	switch len(m.runs) {
	case 0:
		line1 += m.st.text.Render("0 runs")
	default:
		runs := slices.Clone(m.runs)
		slices.SortStableFunc(runs, func(a, b charts.Run) int { return a.Run.Meta.Date.Compare(b.Run.Meta.Date) })
		oldest, newest := runs[0], runs[len(runs)-1]
		line1 += m.st.text.Render(fmt.Sprintf("%d runs: %s → %s", len(runs), runTitle(oldest.ID, oldest.Run), runTitle(newest.ID, newest.Run)))
	}

	var worsening, improving, stable, few int
	for _, r := range m.buildTrendRows("") {
		switch {
		case r.Sum.Points < 3:
			few++
		case r.Sum.Trend == compare.TrendRegressing:
			worsening++
		case r.Sum.Trend == compare.TrendImproving:
			improving++
		default:
			stable++
		}
	}
	line2 := m.st.bad.Render(fmt.Sprintf("✗ %d worsening", worsening)) + "  " +
		m.st.good.Render(fmt.Sprintf("✓ %d improving", improving)) + "  " +
		m.st.muted.Render(fmt.Sprintf("· %d stable  ? %d few runs", stable, few))
	return line1, line2 + m.thresholdNote()
}

// renderTrends draws rows as a table of at most w x h cells, the row at
// trendCursor highlighted and the window following it. The BIGGEST STEP
// column is dropped when the width does not leave room for it.
func (m Model) renderTrends(rows []trendRow, w, h int) string {
	if len(rows) == 0 {
		if len(m.runs) == 0 {
			return m.st.muted.Render("No runs available. Use `flare import`.")
		}
		return m.st.muted.Render("No benchmarks match")
	}

	thr := m.opts.Threshold
	avail := w - trendFixed
	nameW, stepW := max(avail, 1), 0
	if avail >= minStepAvail {
		stepW = min(maxStepCol, avail-minNameStep)
		nameW = avail - stepW - 1
	}

	header := pad("", cursorWidth) + pad("BENCHMARK", nameW) + " " + pad("HISTORY", colHistory) +
		" " + padLeft("LATEST", colLatest) + " " + padLeft("TOTAL", colTotal) + " " + padLeft("LAST RUN", colLast) +
		" " + pad("TREND", colTrend)
	if stepW > 0 {
		header += " " + pad("BIGGEST STEP", stepW)
	}
	var b strings.Builder
	b.WriteString(m.st.header.Render(header))

	visible := max(h-1, 1)
	start := 0
	if m.trendCursor >= visible {
		start = m.trendCursor - visible + 1
	}
	end := min(start+visible, len(rows))
	for i := start; i < end; i++ {
		b.WriteString("\n")
		b.WriteString(m.renderTrendRow(rows[i], thr, i == m.trendCursor, nameW, stepW))
	}
	return b.String()
}

// renderTrendRow draws one row of the Trends table; stepW == 0 omits the
// BIGGEST STEP column.
func (m Model) renderTrendRow(r trendRow, thr float64, selected bool, nameW, stepW int) string {
	s := m.st
	marker, nameStyle := "  ", s.text
	if selected {
		marker, nameStyle = "▸ ", s.selected
	}
	trendStyle := lipgloss.NewStyle().Foreground(charts.TrendColor(m.th, r.Sum.Trend, r.Sum.Points))

	pct := func(v float64, ok bool, w int) string {
		if !ok {
			return s.muted.Render(padLeft("n/a", w))
		}
		return s.verdict(compare.Classify(v, thr)).Render(padLeft(fmt.Sprintf("%+.1f%%", v), w))
	}

	line := s.selected.Render(marker) + nameStyle.Render(pad(charts.DisplayName(r.Name), nameW)) +
		" " + trendStyle.Render(pad(sparkFor(r.Values, thr), colHistory)) +
		" " + s.text.Render(padLeft(charts.FormatValue(r.Sum.Last), colLatest)) +
		" " + pct(r.Sum.TotalPct, r.Sum.TotalValid, colTotal) +
		" " + pct(r.Sum.LastStep.DeltaPct, r.Sum.HasLastStep, colLast) +
		" " + trendStyle.Render(pad(charts.TrendLabel(r.Sum.Trend, r.Sum.Points), colTrend))
	if stepW > 0 {
		step := s.muted.Render(pad("—", stepW))
		if r.Sum.HasBiggest {
			text := fmt.Sprintf("%+.1f%% at %s", r.Sum.Biggest.DeltaPct, charts.PointLabel(r.Points[r.Sum.Biggest.Index]))
			step = s.verdict(compare.Classify(r.Sum.Biggest.DeltaPct, thr)).Render(pad(text, stepW))
		}
		line += " " + step
	}
	return line
}
