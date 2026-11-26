// Package charts renders the selectable graphs of the TUI. Each graph is a
// Chart that says whether it makes sense for the loaded data (Applicable)
// and draws itself as a string.
//
// It depends on model, compare and tui/theme; never on tui, cli or store, and
// it performs no I/O, so every chart is testable with synthetic data.
package charts

import (
	"github.com/RafaSG13/flare/internal/compare"
	"github.com/RafaSG13/flare/internal/model"
	"github.com/RafaSG13/flare/internal/tui/theme"
)

// Run is a stored run together with its ID.
type Run struct {
	ID  string
	Run model.Run
}

// Data is everything a chart may draw from. Fields a chart does not need
// may be empty; Applicable tells whether the ones it needs are present.
type Data struct {
	Report compare.Report // comparison of BaseID vs HeadID; zero if none
	BaseID string
	HeadID string
	Runs   []Run  // every stored run, any order
	Metric string // metric to draw, e.g. model.MetricNsPerOp
	Focus  string // benchmark selected for per-benchmark charts; "" if none
	// Threshold is the regression threshold in percent; <= 0 means
	// compare.DefaultThreshold.
	Threshold float64
}

// Chart is one way of looking at the data.
type Chart interface {
	// Name is the short title shown in the panel header.
	Name() string
	// Applicable reports whether d has enough data for this chart.
	Applicable(d Data) bool
	// Render draws the chart in at most w columns and h rows.
	Render(d Data, w, h int, t theme.Theme) string
	// Hint is one line telling how to read the chart.
	Hint(d Data) string
}

// All returns every chart, in the order they are offered to the user.
func All() []Chart {
	return registry
}

// For returns the charts of All that are applicable to d, in order.
func For(d Data) []Chart {
	var out []Chart
	for _, c := range registry {
		if c.Applicable(d) {
			out = append(out, c)
		}
	}
	return out
}

// ByName returns the chart called name.
func ByName(name string) (Chart, bool) {
	for _, c := range registry {
		if c.Name() == name {
			return c, true
		}
	}
	return nil, false
}
