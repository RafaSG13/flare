package tui

import (
	"strconv"
	"strings"

	"github.com/RafaSG13/flare/internal/model"
	"github.com/RafaSG13/flare/internal/store"

	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
)

// runsLoadedMsg is delivered to Update when loadRuns finishes. Exactly one
// of items or err is meaningful.
type runsLoadedMsg struct {
	items []list.Item
	err   error
}

// loadRuns returns a command that reads every run from st. The I/O runs in
// the command's goroutine, never inside Update or View, so the UI stays
// responsive.
func loadRuns(st store.Store) tea.Cmd {
	return func() tea.Msg {
		ids, err := st.List()
		if err != nil {
			return runsLoadedMsg{err: err}
		}
		// Length 0, capacity len(ids): append fills from the start. A
		// non-zero length would leave nil items that crash the list.
		items := make([]list.Item, 0, len(ids))
		for _, id := range ids {
			run, err := st.Get(id)
			if err != nil {
				return runsLoadedMsg{err: err}
			}
			items = append(items, runItem{id: id, run: run})
		}
		return runsLoadedMsg{items: items}
	}
}

// runItem adapts a stored run to the list.DefaultItem interface so the
// list component can display and filter it.
type runItem struct {
	id   string
	run  model.Run
	mark string // "", markBase or markHead: the role this run has in the pending comparison
}

// Roles a marked run plays in a comparison.
const (
	markBase = "base"
	markHead = "head"
)

// Title is the first line of the entry: the run label (or its ID when it has
// none), prefixed with its role when the run is marked for comparison.
func (r runItem) Title() string {
	title := runTitle(r.id, r.run)
	if r.mark == "" {
		return title
	}
	return "[" + r.mark + "] " + title
}

// Description is the second line: commit, date, benchmark count and, when the
// title is a label, the ID.
func (r runItem) Description() string {
	m := r.run.Meta
	var parts []string
	if m.Commit != "" {
		parts = append(parts, m.Commit)
	}
	if !m.Date.IsZero() {
		parts = append(parts, m.Date.Format("2006-01-02 15:04"))
	}
	parts = append(parts, strconv.Itoa(len(r.run.Benchmarks))+" benchmarks")
	if m.Label != "" {
		parts = append(parts, r.id)
	}
	return strings.Join(parts, " · ")
}

// FilterValue is the text matched when the user filters with "/".
func (r runItem) FilterValue() string {
	return r.id + " " + r.run.Meta.Label + " " + r.run.Meta.Commit
}
