package charts

import (
	"github.com/NimbleMarkets/ntcharts/v2/linechart"

	"github.com/RafaSG13/flare/internal/tui/theme"
)

// newPlot creates an ntcharts line chart (axes, labels and a braille/rune
// canvas) of w x h cells for the given data ranges, using only theme colors.
// A degenerate range is widened so the axes stay meaningful. xFmt formats the
// labels of the X axis; xStep is the distance in columns between them.
func newPlot(w, h int, minX, maxX, minY, maxY float64, xStep int, xFmt linechart.LabelFormatter, t theme.Theme) linechart.Model {
	if maxX <= minX {
		maxX = minX + 1
	}
	if maxY <= minY {
		pad := max(abs(minY)*0.1, 1)
		minY, maxY = minY-pad, maxY+pad
	}
	return linechart.New(w, h, minX, maxX, minY, maxY,
		linechart.WithXYSteps(xStep, 2),
		linechart.WithXLabelFormatter(xFmt),
		linechart.WithYLabelFormatter(func(_ int, v float64) string { return FormatValue(v) }),
		linechart.WithStyles(style(t.Border), style(t.Muted), style(t.Primary)),
	)
}
