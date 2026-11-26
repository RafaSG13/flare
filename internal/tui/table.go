package tui

import (
	"fmt"
	"strings"

	"github.com/RafaSG13/flare/internal/compare"
	"github.com/RafaSG13/flare/internal/tui/charts"
)

// Fixed column widths of the table; the name column takes what is left.
const (
	colValue    = 8
	colChange   = 8
	colVerdict  = 12
	minNameCol  = 12
	cursorWidth = 2 // "▸ " or two spaces
)

// renderTable draws rows as a table of at most w x h cells: one line per
// benchmark with the values of metric, the change from base to head and its
// verdict under threshold. The row at cursor is highlighted and the visible
// window follows it when there are more rows than lines.
// Cells are padded as plain text first and styled afterwards, because ANSI
// escapes would break the alignment.
func (s styles) renderTable(rows []compare.BenchmarkReport, metric string, threshold float64, cursor, w, h int) string {
	if len(rows) == 0 {
		return s.muted.Render("No benchmarks match")
	}

	// Base and head are dropped on narrow panels so the name stays readable.
	full := w >= cursorWidth+minNameCol+2*(colValue+1)+(colChange+1)+(colVerdict+1)
	nameW := w - cursorWidth - (colChange + 1) - (colVerdict + 1)
	if full {
		nameW -= 2 * (colValue + 1)
	}
	nameW = max(nameW, 1)

	var b strings.Builder
	header := pad("", cursorWidth) + pad("BENCHMARK", nameW)
	if full {
		header += " " + padLeft("BASE", colValue) + " " + padLeft("HEAD", colValue)
	}
	header += " " + padLeft("CHANGE", colChange) + " " + pad("VERDICT", colVerdict)
	b.WriteString(s.header.Render(header))

	visible := max(h-1, 1) // minus the header line
	start := 0
	if cursor >= visible {
		start = cursor - visible + 1
	}
	end := min(start+visible, len(rows))
	for i := start; i < end; i++ {
		b.WriteString("\n")
		b.WriteString(s.renderRow(rows[i], metric, threshold, i == cursor, nameW, full))
	}
	return b.String()
}

// renderRow draws one benchmark. The name is plain or highlighted; the change
// and verdict columns carry the verdict color. The verdict of a two-sided
// benchmark is the one of the selected metric, not the overall one.
func (s styles) renderRow(bench compare.BenchmarkReport, metric string, threshold float64, selected bool, nameW int, full bool) string {
	marker, nameStyle := "  ", s.text
	if selected {
		marker, nameStyle = "▸ ", s.selected
	}

	base, head, change, verdict := "", "", "", "n/a"
	cell := s.muted
	switch bench.Verdict {
	case compare.OnlyInBase, compare.OnlyInHead:
		verdict, cell = charts.VerdictLabel(bench.Verdict), s.verdict(bench.Verdict)
	default:
		change = "n/a"
		for _, m := range bench.Metrics {
			if m.Name != metric {
				continue
			}
			base, head = charts.FormatValue(m.Base), charts.FormatValue(m.Head)
			if m.Valid {
				v := compare.Classify(m.DeltaPct, threshold)
				change, verdict, cell = fmt.Sprintf("%+.1f%%", m.DeltaPct), charts.VerdictLabel(v), s.verdict(v)
			}
		}
	}

	line := s.selected.Render(marker) + nameStyle.Render(pad(charts.DisplayName(bench.Name), nameW))
	if full {
		line += " " + s.text.Render(padLeft(base, colValue)) + " " + s.text.Render(padLeft(head, colValue))
	}
	return line + " " + cell.Render(padLeft(change, colChange)) + " " + cell.Render(pad(verdict, colVerdict))
}
