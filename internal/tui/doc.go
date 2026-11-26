// Package tui is the interactive terminal explorer. It renders stored runs
// and comparison reports as a dashboard but contains no comparison logic of
// its own.
//
// It depends on store (to read runs), compare (to build reports and trends),
// model, tui/theme (colors) and tui/charts (graphs). It never imports cli:
// the cli package starts the TUI, not the other way around. All I/O happens
// in tea.Cmd functions; Update and View are pure.
package tui
