// Package theme holds the color palette of the TUI. Every view and chart
// takes its colors from a Theme so the look is defined in one place.
//
// It depends on nothing inside flare.
package theme

import (
	"image/color"

	"charm.land/lipgloss/v2"
)

// Theme is a named palette.
type Theme struct {
	Name string

	Primary color.Color // titles, selected items
	Accent  color.Color // highlights, secondary series
	Muted   color.Color // help text, noise rows
	Border  color.Color // panel borders
	Text    color.Color // regular text

	Good color.Color // improvements
	Bad  color.Color // regressions
	Warn color.Color // benchmarks present on one side only

	// Series are the colors of chart series, in order (base, head, ...).
	Series []color.Color
}

// Default is the dark palette taken from assets/flare-logo.svg.
func Default() Theme {
	return Theme{
		Name:    "flare",
		Primary: lipgloss.Color("#0ea5e9"),
		Accent:  lipgloss.Color("#22d3ee"),
		Muted:   lipgloss.Color("#64748b"),
		Border:  lipgloss.Color("#0891b2"),
		Text:    lipgloss.Color("#e2e8f0"),
		Good:    lipgloss.Color("#34d399"),
		Bad:     lipgloss.Color("#f87171"),
		Warn:    lipgloss.Color("#fbbf24"),
		Series: []color.Color{
			lipgloss.Color("#0ea5e9"),
			lipgloss.Color("#22d3ee"),
			lipgloss.Color("#7dd3fc"),
			lipgloss.Color("#67e8f9"),
			lipgloss.Color("#0369a1"),
			lipgloss.Color("#075985"),
		},
	}
}

// Light is a palette for light terminal backgrounds.
func Light() Theme {
	return Theme{
		Name:    "light",
		Primary: lipgloss.Color("#0369a1"),
		Accent:  lipgloss.Color("#0891b2"),
		Muted:   lipgloss.Color("#64748b"),
		Border:  lipgloss.Color("#0e7490"),
		Text:    lipgloss.Color("#0f172a"),
		Good:    lipgloss.Color("#059669"),
		Bad:     lipgloss.Color("#dc2626"),
		Warn:    lipgloss.Color("#b45309"),
		Series: []color.Color{
			lipgloss.Color("#0369a1"),
			lipgloss.Color("#0891b2"),
			lipgloss.Color("#0ea5e9"),
			lipgloss.Color("#0e7490"),
			lipgloss.Color("#075985"),
			lipgloss.Color("#155e75"),
		},
	}
}

// ByName returns the theme called name. ok is false for unknown names.
func ByName(name string) (t Theme, ok bool) {
	switch name {
	case "flare", "":
		return Default(), true
	case "light":
		return Light(), true
	}
	return Theme{}, false
}

// Names lists the available theme names.
func Names() []string { return []string{"flare", "light"} }
