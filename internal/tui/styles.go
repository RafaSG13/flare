package tui

import (
	"charm.land/lipgloss/v2"

	"github.com/RafaSG13/flare/internal/compare"
	"github.com/RafaSG13/flare/internal/tui/theme"
)

// styles holds every lipgloss style the views use. It is built from a
// theme.Theme, so changing the theme means building a new styles value:
// the views never mention a color.
type styles struct {
	title      lipgloss.Style // "FLARE" and screen titles
	panelTitle lipgloss.Style // title line inside a panel
	text       lipgloss.Style // regular text
	muted      lipgloss.Style // help text, noise rows
	selected   lipgloss.Style // row under the cursor
	header     lipgloss.Style // table header
	good       lipgloss.Style // improvements
	bad        lipgloss.Style // regressions
	warn       lipgloss.Style // benchmarks present on one side only
	border     lipgloss.Style // panel frame
	series     lipgloss.Style // first chart series color (sparklines)
}

// newStyles builds the styles of theme t. Good and Bad are only used for
// verdicts; everything else uses the blue/teal colors of the theme.
func newStyles(t theme.Theme) styles {
	first := t.Primary
	if len(t.Series) > 0 {
		first = t.Series[0]
	}
	return styles{
		title:      lipgloss.NewStyle().Bold(true).Foreground(t.Primary),
		panelTitle: lipgloss.NewStyle().Bold(true).Foreground(t.Accent),
		text:       lipgloss.NewStyle().Foreground(t.Text),
		muted:      lipgloss.NewStyle().Foreground(t.Muted),
		selected:   lipgloss.NewStyle().Bold(true).Foreground(t.Primary),
		header:     lipgloss.NewStyle().Bold(true).Foreground(t.Accent),
		good:       lipgloss.NewStyle().Foreground(t.Good),
		bad:        lipgloss.NewStyle().Foreground(t.Bad),
		warn:       lipgloss.NewStyle().Foreground(t.Warn),
		border:     lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(t.Border),
		series:     lipgloss.NewStyle().Foreground(first),
	}
}

// verdict returns the style a result with verdict v is drawn with.
func (s styles) verdict(v compare.Verdict) lipgloss.Style {
	switch v {
	case compare.Regression:
		return s.bad
	case compare.Improvement:
		return s.good
	case compare.Noise:
		return s.muted
	default:
		return s.warn
	}
}
