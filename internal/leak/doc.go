// Package leak finds what a candidate change copied from the cases of an
// experiment. An optimizer that edits a harness's configuration (an AGENTS.md,
// a skill) can raise its score by writing the expected answer or the prompt
// of a case into it: that raises the score on the cases it saw and nothing
// else. The package works on text only: it takes the lines a change added and
// the strings to look for (probes), and reports where they occur.
//
// Dependencies: standard library only; it imports nothing from the project.
package leak
