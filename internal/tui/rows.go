package tui

import (
	"slices"
	"strings"

	"github.com/RafaSG13/flare/internal/compare"
)

// sortMode selects the order of the benchmarks in the tables.
type sortMode int

const (
	sortByDelta sortMode = iota // biggest increase of the selected metric first (worst first)
	sortByName                  // alphabetical
)

// String is the label shown in the table title.
func (m sortMode) String() string {
	if m == sortByDelta {
		return "worst first"
	}
	return "name"
}

// toggled returns the other sort mode.
func (m sortMode) toggled() sortMode {
	if m == sortByDelta {
		return sortByName
	}
	return sortByDelta
}

// visibleRows returns the benchmarks of rep whose name contains filter
// (case-insensitive; empty matches all), ordered by mode. sortByDelta puts
// the largest increase of metric first; benchmarks without a valid delta for
// it go last. rep is not modified.
func visibleRows(rep compare.Report, mode sortMode, filter, metric string) []compare.BenchmarkReport {
	filter = strings.ToLower(filter)
	var rows []compare.BenchmarkReport
	for _, b := range rep.Benchmarks {
		if strings.Contains(strings.ToLower(b.Name), filter) {
			rows = append(rows, b)
		}
	}

	slices.SortStableFunc(rows, func(a, b compare.BenchmarkReport) int {
		if mode == sortByDelta {
			da, oka := metricDeltaPct(a, metric)
			db, okb := metricDeltaPct(b, metric)
			switch {
			case oka && okb:
				// Descending: a larger delta sorts first.
				if c := compareFloat(db, da); c != 0 {
					return c
				}
			case oka:
				return -1
			case okb:
				return 1
			}
		}
		return strings.Compare(a.Name, b.Name)
	})
	return rows
}

// compareFloat orders two floats like cmp.Compare, without NaN handling.
func compareFloat(a, b float64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// metricDeltaPct returns the delta of metric in b. ok is false when b has no
// valid one.
func metricDeltaPct(b compare.BenchmarkReport, metric string) (pct float64, ok bool) {
	for _, m := range b.Metrics {
		if m.Name == metric && m.Valid {
			return m.DeltaPct, true
		}
	}
	return 0, false
}
