// Package sampling decides where the next sample of a run should go and when
// to stop sampling. Runs are expensive, so instead of a fixed number of runs
// per case it spends them where they reduce uncertainty the most, and stops as
// soon as the question being asked has an answer.
//
// It is pure: it works on sample scores already collected, grouped by case.
//
// Dependencies: stats.
package sampling
