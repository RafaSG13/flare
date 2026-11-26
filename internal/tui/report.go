package tui

import (
	"fmt"
	"strings"

	"github.com/RafaSG13/flare/internal/compare"

	"charm.land/lipgloss/v2"
)

// Styles for each verdict. Colors are ANSI palette indexes so they follow
// the user's terminal theme.
var (
	titleStyle       = lipgloss.NewStyle().Bold(true)
	headerStyle      = lipgloss.NewStyle().Bold(true).Underline(true)
	regressionStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("1")) // red
	improvementStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("2")) // green
	noiseStyle       = lipgloss.NewStyle().Faint(true)
	unpairedStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("3")) // yellow
	helpStyle        = lipgloss.NewStyle().Faint(true)
)

// verdictStyle returns the style a row with verdict v is drawn with.
func verdictStyle(v compare.Verdict) lipgloss.Style {
	switch v {
	case compare.Regression:
		return regressionStyle
	case compare.Improvement:
		return improvementStyle
	case compare.Noise:
		return noiseStyle
	default:
		return unpairedStyle
	}
}

// Column widths of the report table. Cells are padded as plain text first
// and styled afterwards, because ANSI escapes would break the alignment.
const (
	colName    = 40
	colMetric  = 10
	colNumber  = 14
	colDelta   = 9
	colVerdict = 12
)

// renderReport draws rep as a table with one row per benchmark metric.
// Whole rows are colored by the benchmark verdict; the verdict text appears
// only on the first row of each benchmark, like in `flare compare`.
func renderReport(rep compare.Report, baseID, headID string) string {
	var b strings.Builder

	b.WriteString(titleStyle.Render(fmt.Sprintf("Comparing %s (base) -> %s (head)", baseID, headID)))
	b.WriteString("\n")
	if rep.HasRegression {
		b.WriteString(regressionStyle.Bold(true).Render("Regressions detected"))
	} else {
		b.WriteString(improvementStyle.Render("No regressions"))
	}
	b.WriteString("\n\n")

	header := row("BENCHMARK", "METRIC", "BASE", "HEAD", "DELTA", "VERDICT")
	b.WriteString(headerStyle.Render(header))
	b.WriteString("\n")

	for _, bench := range rep.Benchmarks {
		style := verdictStyle(bench.Verdict)

		// Benchmarks present on one side only have no metrics to show.
		if len(bench.Metrics) == 0 {
			b.WriteString(style.Render(row(bench.Name, "", "", "", "", bench.Verdict.String())))
			b.WriteString("\n")
			continue
		}

		for i, m := range bench.Metrics {
			delta := "n/a"
			if m.Valid {
				delta = fmt.Sprintf("%+.1f%%", m.DeltaPct)
			}
			verdict := ""
			if i == 0 {
				verdict = bench.Verdict.String()
			}
			line := row(bench.Name, m.Name, fmt.Sprintf("%g", m.Base), fmt.Sprintf("%g", m.Head), delta, verdict)
			b.WriteString(style.Render(line))
			b.WriteString("\n")
		}
	}

	b.WriteString("\n")
	b.WriteString(helpStyle.Render("esc back · q quit"))
	return b.String()
}

// row pads each cell to its column width and joins them.
func row(name, metric, base, head, delta, verdict string) string {
	return fmt.Sprintf("%-*s %-*s %*s %*s %*s  %-*s",
		colName, name,
		colMetric, metric,
		colNumber, base,
		colNumber, head,
		colDelta, delta,
		colVerdict, verdict)
}
