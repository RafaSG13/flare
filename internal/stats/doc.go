// Package stats quantifies how much to trust a score. Runs are noisy and
// expensive, so a score is reported with a 95% bootstrap confidence interval,
// and two configurations are compared on the same cases (a paired design: the
// difficulty of each case cancels out of the difference).
//
// A sample is one run of one case. Scores are grouped by case; the inference
// is about those cases, so only the samples inside each case are resampled.
// Resampling uses a fixed seed: the same data always gives the same interval.
//
// Dependencies: standard library only.
package stats
