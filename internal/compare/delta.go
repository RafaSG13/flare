package compare

import "github.com/RafaSG13/flare/internal/model"

// MetricDelta is the change of one metric between base and head. Base and
// Head are the medians of the samples of each side.
//
// DeltaPct is positive when head is worse (higher): for ns/op, B/op and
// allocs/op, less is better. Valid is false when the change cannot be
// expressed as a percentage (base is 0 and head is not); DeltaPct is then 0
// and must not be used.
type MetricDelta struct {
	Name     string  `json:"name"`
	Base     float64 `json:"base"`
	Head     float64 `json:"head"`
	DeltaPct float64 `json:"delta_pct"`
	Valid    bool    `json:"valid"`
}

// deltaPct returns (head-base)/base*100. ok is false when base is 0, where
// the percentage is undefined.
func deltaPct(base, head float64) (pct float64, ok bool) {
	if base == 0 {
		return 0, false
	}
	return (head - base) / base * 100, true
}

// metricDeltas compares every metric that base and head both report, in the
// order the metrics first appear in base. A metric with no samples on either
// side is left out.
//
// Percentages are never Inf or NaN (they would not serialize to JSON): when
// base is 0, head 0 is a valid 0 % change and any other head is Valid=false.
func metricDeltas(base, head model.Benchmark) []MetricDelta {
	var out []MetricDelta
	for _, name := range metricNames(base) {
		b, okBase := median(values(base, name))
		h, okHead := median(values(head, name))
		if !okBase || !okHead {
			continue
		}

		d := MetricDelta{Name: name, Base: b, Head: h}
		switch pct, ok := deltaPct(b, h); {
		case ok:
			d.DeltaPct, d.Valid = pct, true
		case h == 0: // 0 -> 0: no change
			d.Valid = true
		}
		out = append(out, d)
	}
	return out
}

// metricNames lists the distinct metric names of b in order of first appearance.
func metricNames(b model.Benchmark) []string {
	var names []string
	seen := make(map[string]bool)
	for _, s := range b.Samples {
		for _, m := range s.Metrics {
			if !seen[m.Name] {
				seen[m.Name] = true
				names = append(names, m.Name)
			}
		}
	}
	return names
}
