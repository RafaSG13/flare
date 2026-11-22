package compare

import "flare/internal/model"

// Options tunes a comparison.
type Options struct {
	// Threshold is the percentage change above which a difference counts as
	// a regression or improvement instead of noise.
	Threshold float64
}

// Report is the outcome of comparing two runs. Its contents are defined as
// the engine is built.
type Report struct{}

// Compare compares head against base and reports the differences.
//
// It is a pure function: it performs no I/O and keeps no state, so the same
// inputs always produce the same Report. It does not modify base or head.
func Compare(base, head model.Run, opts Options) Report {
	return Report{}
}
