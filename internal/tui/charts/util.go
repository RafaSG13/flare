package charts

import (
	"fmt"
	"image/color"
	"slices"
	"sort"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/RafaSG13/flare/internal/compare"
	"github.com/RafaSG13/flare/internal/model"
	"github.com/RafaSG13/flare/internal/tui/theme"
)

// metricOf returns the metric a chart should draw: d.Metric, or ns/op when
// none was selected.
func metricOf(d Data) string {
	if d.Metric == "" {
		return model.MetricNsPerOp
	}
	return d.Metric
}

// Metrics lists the metric names present in d (in its report and in its
// runs), with ns/op first and the others sorted alphabetically. It feeds the
// metric selector of the TUI.
func Metrics(d Data) []string {
	seen := make(map[string]bool)
	for _, b := range d.Report.Benchmarks {
		for _, m := range b.Metrics {
			seen[m.Name] = true
		}
	}
	for _, r := range d.Runs {
		for _, b := range r.Run.Benchmarks {
			for _, s := range b.Samples {
				for _, m := range s.Metrics {
					seen[m.Name] = true
				}
			}
		}
	}

	var names []string
	for name := range seen {
		if name != model.MetricNsPerOp {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	if seen[model.MetricNsPerOp] {
		names = slices.Insert(names, 0, model.MetricNsPerOp)
	}
	return names
}

// metricDelta returns the valid delta of metric in br. ok is false when the
// benchmark has no comparable value for it (one-sided or Valid=false).
func metricDelta(br compare.BenchmarkReport, metric string) (compare.MetricDelta, bool) {
	for _, m := range br.Metrics {
		if m.Name == metric && m.Valid {
			return m, true
		}
	}
	return compare.MetricDelta{}, false
}

// sampleValues returns every sample value of metric in b.
func sampleValues(b model.Benchmark, metric string) []float64 {
	var out []float64
	for _, s := range b.Samples {
		for _, m := range s.Metrics {
			if m.Name == metric {
				out = append(out, m.Value)
			}
		}
	}
	return out
}

// benchMedian returns the median of the samples of metric in b. ok is false
// when there are none.
func benchMedian(b model.Benchmark, metric string) (float64, bool) {
	vals := sampleValues(b, metric)
	if len(vals) == 0 {
		return 0, false
	}
	return Median(vals), true
}

// findBenchmark returns the benchmark called name in r.
func findBenchmark(r model.Run, name string) (model.Benchmark, bool) {
	for _, b := range r.Benchmarks {
		if b.Name == name {
			return b, true
		}
	}
	return model.Benchmark{}, false
}

// chronological returns the runs of d ordered by date, oldest first. The
// slice in d is not modified.
func chronological(d Data) []Run {
	runs := slices.Clone(d.Runs)
	slices.SortStableFunc(runs, func(a, b Run) int {
		return a.Run.Meta.Date.Compare(b.Run.Meta.Date)
	})
	return runs
}

// headRun returns the run whose ID is d.HeadID.
func headRun(d Data) (model.Run, bool) {
	for _, r := range d.Runs {
		if r.ID == d.HeadID {
			return r.Run, true
		}
	}
	return model.Run{}, false
}

// Quantile returns the q-quantile (0 <= q <= 1) of the ascending-sorted
// values, interpolating linearly between neighbours. It returns 0 for an
// empty slice.
func Quantile(sorted []float64, q float64) float64 {
	n := len(sorted)
	if n == 0 {
		return 0
	}
	pos := min(max(q, 0), 1) * float64(n-1)
	lo := int(pos)
	if lo >= n-1 {
		return sorted[n-1]
	}
	frac := pos - float64(lo)
	return sorted[lo] + (sorted[lo+1]-sorted[lo])*frac
}

// Median returns the median of values (in any order); 0 if empty. values is
// not modified.
func Median(values []float64) float64 {
	sorted := slices.Clone(values)
	slices.Sort(sorted)
	return Quantile(sorted, 0.5)
}

// formatValue renders v compactly: 1.23k, 4.5M, 12.3.
func formatValue(v float64) string {
	abs := v
	if abs < 0 {
		abs = -abs
	}
	switch {
	case abs >= 1e9:
		return fmt.Sprintf("%.3gG", v/1e9)
	case abs >= 1e6:
		return fmt.Sprintf("%.3gM", v/1e6)
	case abs >= 1e3:
		return fmt.Sprintf("%.3gk", v/1e3)
	default:
		return fmt.Sprintf("%.3g", v)
	}
}

// truncate shortens s to at most w columns, ending in "…" when cut.
func truncate(s string, w int) string {
	if w <= 0 {
		return ""
	}
	return ansi.Truncate(s, w, "…")
}

// padRight pads s with spaces to exactly w columns (truncating if longer).
func padRight(s string, w int) string {
	s = truncate(s, w)
	return s + strings.Repeat(" ", max(w-lipgloss.Width(s), 0))
}

// labelWidth is the width of the name column: the longest name, capped to a
// third of the available width.
func labelWidth(names []string, w int) int {
	longest := 0
	for _, n := range names {
		longest = max(longest, lipgloss.Width(n))
	}
	return min(longest, max(w/3, 4))
}

// style returns a foreground-only style.
func style(c color.Color) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(c)
}

// seriesColor returns the i-th series color of t (cycling), or t.Primary if
// the theme defines none.
func seriesColor(t theme.Theme, i int) color.Color {
	if len(t.Series) == 0 {
		return t.Primary
	}
	return t.Series[i%len(t.Series)]
}

// verdictColor maps a verdict to a theme color: regressions Bad, improvements
// Good, everything else Muted.
func verdictColor(t theme.Theme, v compare.Verdict) color.Color {
	switch v {
	case compare.Regression:
		return t.Bad
	case compare.Improvement:
		return t.Good
	default:
		return t.Muted
	}
}

// blocks are the partial-width bar characters, 1/8 to 8/8 of a cell.
var blocks = []rune("▏▎▍▌▋▊▉█")

// hbar returns a horizontal bar of frac (0..1) of width cells, with 1/8-cell
// resolution. A positive fraction always shows at least a sliver.
func hbar(frac float64, width int) string {
	if width <= 0 || frac <= 0 {
		return ""
	}
	eighths := int(min(frac, 1)*float64(width*8) + 0.5)
	eighths = max(eighths, 1)
	full, rest := eighths/8, eighths%8
	s := strings.Repeat("█", full)
	if rest > 0 {
		s += string(blocks[rest-1])
	}
	return s
}

// message is the one-line fallback shown when a chart cannot be drawn.
func message(text string, w, h int, t theme.Theme) string {
	if w <= 0 || h <= 0 {
		return ""
	}
	return style(t.Muted).Render(truncate(text, w))
}

// finish is the last step of every Render: it guarantees the output never
// exceeds w columns or h rows, whatever the drawing code produced.
func finish(s string, w, h int) string {
	if w <= 0 || h <= 0 {
		return ""
	}
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) > h {
		lines = lines[:h]
	}
	for i, l := range lines {
		lines[i] = ansi.Truncate(l, w, "")
	}
	return strings.Join(lines, "\n")
}

// hasValidMetric reports whether the report has at least one benchmark with
// a valid delta for metric.
func hasValidMetric(d Data, metric string) bool {
	for _, b := range d.Report.Benchmarks {
		if _, ok := metricDelta(b, metric); ok {
			return true
		}
	}
	return false
}
