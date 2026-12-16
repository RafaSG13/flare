// Package task runs one experiment case through a harness: it prepares an
// isolated working directory, starts the harness command, and converts its
// output into a normalized trace.
//
// This is the only package that starts processes. Process execution is behind
// the Exec function so tests can substitute it.
//
// Dependencies: harness, proxy and trace.
package task
