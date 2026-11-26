package tui

import (
	"slices"
	"strings"

	"github.com/RafaSG13/flare/internal/compare"
	"github.com/RafaSG13/flare/internal/model"
)

// sortMode selects the order of the benchmarks in the metrics table.
type sortMode int

const (
	sortByName  sortMode = iota // alphabetical
	sortByDelta                 // biggest ns/op increase first (worst first)
)

// String is the label shown in the table title.
func (m sortMode) String() string {
	if m == sortByDelta {
		return "delta"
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
// the largest ns/op increase first; benchmarks without a valid ns/op delta
// go last. rep is not modified.
func visibleRows(rep compare.Report, mode sortMode, filter string) []compare.BenchmarkReport {
	filter = strings.ToLower(filter)
	var rows []compare.BenchmarkReport
	for _, b := range rep.Benchmarks {
		if strings.Contains(strings.ToLower(b.Name), filter) {
			rows = append(rows, b)
		}
	}

	slices.SortStableFunc(rows, func(a, b compare.BenchmarkReport) int {
		if mode == sortByDelta {
			da, oka := nsDelta(a)
			db, okb := nsDelta(b)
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

// nsDelta returns the ns/op delta of b. ok is false when b has no valid one.
func nsDelta(b compare.BenchmarkReport) (pct float64, ok bool) {
	for _, m := range b.Metrics {
		if m.Name == model.MetricNsPerOp && m.Valid {
			return m.DeltaPct, true
		}
	}
	return 0, false
}
