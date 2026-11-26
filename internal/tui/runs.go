package tui

import (
	"fmt"

	"github.com/RafaSG13/flare/internal/model"
	"github.com/RafaSG13/flare/internal/store"
	"github.com/RafaSG13/flare/internal/tui/charts"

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

// Title is the first line of the entry: the run ID, prefixed with its role
// when the run is marked for comparison.
func (r runItem) Title() string {
	if r.mark == "" {
		return r.id
	}
	return "[" + r.mark + "] " + r.id
}

// Description is the second line: label, commit and benchmark count.
func (r runItem) Description() string {
	m := r.run.Meta
	return fmt.Sprintf("%s · %s · %d benchmarks", m.Label, m.Commit, len(r.run.Benchmarks))
}

// FilterValue is the text matched when the user filters with "/".
func (r runItem) FilterValue() string {
	return r.id + " " + r.run.Meta.Label
}

// allRunsMsg is delivered when loadAllRuns finishes. Exactly one of runs or
// err is meaningful.
type allRunsMsg struct {
	runs []charts.Run
	err  error
}

// loadAllRuns returns a command that reads every stored run for the charts
// and the history view. Like loadRuns it does its I/O outside Update.
func loadAllRuns(st store.Store) tea.Cmd {
	return func() tea.Msg {
		ids, err := st.List()
		if err != nil {
			return allRunsMsg{err: fmt.Errorf("tui: listing runs: %w", err)}
		}
		runs := make([]charts.Run, 0, len(ids))
		for _, id := range ids {
			run, err := st.Get(id)
			if err != nil {
				return allRunsMsg{err: fmt.Errorf("tui: loading run %s: %w", id, err)}
			}
			runs = append(runs, charts.Run{ID: id, Run: run})
		}
		return allRunsMsg{runs: runs}
	}
}
