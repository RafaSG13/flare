package charts

import (
	"image/color"
	"strings"

	"github.com/RafaSG13/flare/internal/compare"
	"github.com/RafaSG13/flare/internal/tui/theme"
)

// VerdictLabel is the text every view uses for a verdict, so the table, the
// charts and the history all speak the same words.
func VerdictLabel(v compare.Verdict) string {
	switch v {
	case compare.Regression:
		return "✗ worse"
	case compare.Improvement:
		return "✓ better"
	case compare.Noise:
		return "· same"
	case compare.OnlyInBase:
		return "only in base"
	default:
		return "only in head"
	}
}

// TrendLabel is the text every view uses for the trend of a series of the
// given number of points. Fewer than 3 points cannot show a direction.
func TrendLabel(t compare.Trend, points int) string {
	switch {
	case points < 3:
		return "? few runs"
	case t == compare.TrendRegressing:
		return "✗ worsening"
	case t == compare.TrendImproving:
		return "✓ improving"
	default:
		return "· stable"
	}
}

// TrendColor is the color of a trend: Bad when worsening, Good when
// improving, Muted otherwise (and always Muted below 3 points).
func TrendColor(t theme.Theme, tr compare.Trend, points int) color.Color {
	switch {
	case points < 3:
		return t.Muted
	case tr == compare.TrendRegressing:
		return t.Bad
	case tr == compare.TrendImproving:
		return t.Good
	default:
		return t.Muted
	}
}

// DisplayName shortens a benchmark name for display by dropping the
// "Benchmark" prefix. A name that is nothing but the prefix is returned
// unchanged. Filtering and lookups must keep using the full name.
func DisplayName(name string) string {
	short := strings.TrimPrefix(name, "Benchmark")
	if short == "" {
		return name
	}
	return short
}

// PointLabel is how a point of a series is named on screen: the run label,
// else the commit (7 characters), else the date as MM-DD.
func PointLabel(p compare.Point) string {
	switch {
	case p.Label != "":
		return p.Label
	case p.Commit != "":
		return p.Commit[:min(len(p.Commit), 7)]
	default:
		return p.Date.Format("01-02")
	}
}
