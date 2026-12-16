// Package experiment defines experiments: datasets of cases together with the
// evaluators that judge each case's response (schema flare.experiment/v1).
//
// Dependencies: evaluator and trace. The package performs no file I/O; it
// reads from an io.Reader.
package experiment
