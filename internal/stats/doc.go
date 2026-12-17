// Package stats quantifies how much to trust a score. Runs are noisy and
// expensive, so a score is reported with a 95% bootstrap confidence interval,
// and two configurations are compared on the same cases (a paired design: the
// difficulty of each case cancels out of the difference).
//
// A sample is one run of one case. Scores are grouped by case. By default the
// bootstrap is hierarchical: it resamples the cases and then the samples inside
// each, so the interval says how the configurations compare on new cases like
// these, and a gain that comes from one case out of many is not significant.
// Interval.FixedCases resamples only the samples inside each case, for a
// change aimed at named cases. Every interval needs MinPerCase samples per
// case. Levels above 95% serve repeated looks at the same data (Bonferroni,
// and the strict InterimLevel of intermediate stops). Resampling uses a fixed
// seed: the same data always gives the same interval.
//
// Dependencies: standard library only.
package stats
