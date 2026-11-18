// Package compare is the comparison and regression engine: the core of Flare. It turns two or more model.Run values into a report (deltas, medians, regression verdicts).
//
// Architectural invariant: no I/O, and no imports of cli or tui. It must stay a pure domain package depending only on model.
package compare
