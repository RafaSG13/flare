package tui

import (
	"fmt"
	"strings"

	"github.com/RafaSG13/flare/internal/compare"
)

// Arrows shown next to a delta.
const (
	arrowWorse  = "↑" // regression: the value went up (worse)
	arrowBetter = "↓" // improvement
	arrowSame   = "→" // noise
	arrowNA     = "n/a"
)

// arrow returns the direction mark of a metric delta: ↑ for a regression,
// ↓ for an improvement, → for noise and n/a when the delta is undefined.
// v is the verdict of the benchmark; a metric that moved against that
// verdict (or only a little) counts as unchanged.
func arrow(v compare.Verdict, m compare.MetricDelta) string {
	if !m.Valid {
		return arrowNA
	}
	switch {
	case v == compare.Regression && m.DeltaPct > 0:
		return arrowWorse
	case v == compare.Improvement && m.DeltaPct < 0:
		return arrowBetter
	}
	return arrowSame
}

// formatValue prints a metric value compactly.
func formatValue(v float64) string {
	if v >= 1000 {
		return fmt.Sprintf("%.0f", v)
	}
	return fmt.Sprintf("%.4g", v)
}

// Fixed column widths of the table; the name column takes what is left.
const (
	colValue    = 8
	colDelta    = 9
	minNameCol  = 12
	cursorWidth = 2 // "▸ " or two spaces
)

// renderTable draws rows as a table of at most w x h cells: one line per
// benchmark with the values of metric. The row at cursor is highlighted and
// the visible window follows it when there are more rows than lines.
// Cells are padded as plain text first and styled afterwards, because ANSI
// escapes would break the alignment.
func (s styles) renderTable(rows []compare.BenchmarkReport, metric string, cursor, w, h int) string {
	if len(rows) == 0 {
		return s.muted.Render("No benchmarks match")
	}

	// Base and head are dropped on narrow panels so the name stays readable.
	full := w >= cursorWidth+minNameCol+2*(colValue+1)+colDelta+1
	nameW := w - cursorWidth - colDelta - 1
	if full {
		nameW -= 2 * (colValue + 1)
	}
	nameW = max(nameW, 1)

	var b strings.Builder
	header := pad("", cursorWidth) + pad("BENCHMARK", nameW)
	if full {
		header += " " + padLeft("BASE", colValue) + " " + padLeft("HEAD", colValue)
	}
	header += " " + padLeft("DELTA", colDelta)
	b.WriteString(s.header.Render(header))

	visible := max(h-1, 1) // minus the header line
	start := 0
	if cursor >= visible {
		start = cursor - visible + 1
	}
	end := min(start+visible, len(rows))
	for i := start; i < end; i++ {
		b.WriteString("\n")
		b.WriteString(s.renderRow(rows[i], metric, i == cursor, nameW, full))
	}
	return b.String()
}

// renderRow draws one benchmark. The name is plain or highlighted; the delta
// column carries the verdict color.
func (s styles) renderRow(bench compare.BenchmarkReport, metric string, selected bool, nameW int, full bool) string {
	marker, nameStyle := "  ", s.text
	if selected {
		marker, nameStyle = "▸ ", s.selected
	}

	base, head, delta := "", "", ""
	switch bench.Verdict {
	case compare.OnlyInBase:
		delta = "base only"
	case compare.OnlyInHead:
		delta = "head only"
	default:
		delta = arrowNA
		for _, m := range bench.Metrics {
			if m.Name != metric {
				continue
			}
			base, head = formatValue(m.Base), formatValue(m.Head)
			if m.Valid {
				delta = arrow(bench.Verdict, m) + fmt.Sprintf(" %+.1f%%", m.DeltaPct)
			}
		}
	}

	line := s.selected.Render(marker) + nameStyle.Render(pad(bench.Name, nameW))
	if full {
		line += " " + s.text.Render(padLeft(base, colValue)) + " " + s.text.Render(padLeft(head, colValue))
	}
	return line + " " + s.verdict(bench.Verdict).Render(padLeft(delta, colDelta))
}
