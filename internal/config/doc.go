// Package config loads and saves the persistent TUI settings stored in <root>/.flare/config.json.
//
// Architectural invariant: it depends only on the standard library, never on other Flare packages (in particular not on tui, cli or theme). Names such as themes or charts are stored as plain strings and validated by their owners.
package config
