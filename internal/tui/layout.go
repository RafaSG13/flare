package tui

import (
	"strings"

	"charm.land/lipgloss/v2"
)

// Smallest terminal the dashboard is laid out for. Below it the screen
// shows a notice instead of a broken layout.
const (
	minWidth  = 80
	minHeight = 24
)

// chromeRows is how many rows the two header lines and the shortcut bar take.
const chromeRows = 3

// panelSize is the outer size of a panel, borders included.
type panelSize struct{ W, H int }

// tooSmall reports whether a width x height terminal is below the minimum.
func tooSmall(width, height int) bool {
	return width < minWidth || height < minHeight
}

// layout splits a width x height terminal into the left panel (about 55 %
// of the width), the right panel (the rest) and the whole body between the
// header and the shortcut bar.
func layout(width, height int) (left, right, body panelSize) {
	bodyH := max(height-chromeRows, 0)
	leftW := width * 55 / 100
	left = panelSize{W: leftW, H: bodyH}
	right = panelSize{W: width - leftW, H: bodyH}
	body = panelSize{W: width, H: bodyH}
	return left, right, body
}

// split cuts body into a top panel (about 45 % of the height) and a bottom
// panel (the rest), both of full width.
func split(body panelSize) (top, bottom panelSize) {
	top = panelSize{W: body.W, H: body.H * 45 / 100}
	bottom = panelSize{W: body.W, H: body.H - top.H}
	return top, bottom
}

// renderPanel draws a bordered panel of outer size sz. The title is the
// first inner line and content fills the rest; both are cut to fit.
func (s styles) renderPanel(title, content string, sz panelSize) string {
	innerW, innerH := max(sz.W-2, 0), max(sz.H-2, 0)
	inner := s.panelTitle.Render(title)
	if content != "" {
		inner += "\n" + content
	}
	inner = lipgloss.NewStyle().MaxWidth(innerW).MaxHeight(innerH).Render(inner)
	return s.border.Width(sz.W).Height(sz.H).Render(inner)
}

// truncate shortens s to at most w columns, ending in "…" when it was cut.
// It works on plain (unstyled) text.
func truncate(s string, w int) string {
	if w <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= w {
		return s
	}
	return string(r[:w-1]) + "…"
}

// pad truncates s to w columns and pads it on the right with spaces.
func pad(s string, w int) string {
	s = truncate(s, w)
	return s + strings.Repeat(" ", max(w-len([]rune(s)), 0))
}

// padLeft is pad with right alignment, for numbers.
func padLeft(s string, w int) string {
	s = truncate(s, w)
	return strings.Repeat(" ", max(w-len([]rune(s)), 0)) + s
}
