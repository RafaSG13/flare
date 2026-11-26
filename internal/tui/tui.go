package tui

import (
	"fmt"
	"slices"

	"github.com/RafaSG13/flare/internal/compare"
	"github.com/RafaSG13/flare/internal/store"

	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
)

// viewMode selects which screen the TUI shows.
type viewMode int

const (
	viewList    viewMode = iota // browse runs and mark two of them
	viewCompare                 // show the report of the marked runs
)

// maxMarked is how many runs can be marked: base and head.
const maxMarked = 2

// Run starts the interactive explorer and blocks until the user quits.
// Runs are read from st; the store is injected so the TUI does not know
// where history lives.
func Run(st store.Store) error {
	l := list.New(nil, list.NewDefaultDelegate(), 0, 0)
	l.Title = "Runs"
	_, err := tea.NewProgram(Model{store: st, list: l}).Run()
	return err
}

// Model is the whole state of the TUI screen. Bubble Tea calls Init once,
// then Update for every message and View after every Update.
type Model struct {
	store store.Store
	list  list.Model
	err   error // set when loading runs failed

	mode   viewMode
	marked []string       // IDs marked for comparison, in marking order: base first, then head
	report compare.Report // result of the last comparison, shown in viewCompare
	width  int            // terminal width, used to lay out the report
}

// Init is called once at startup. It returns the command that loads the
// stored runs in the background; the result arrives in Update as a
// runsLoadedMsg.
func (m Model) Init() tea.Cmd {
	return loadRuns(m.store)
}

// Update is the only place where state changes. It reacts to one message
// and returns the new model plus an optional command to run next.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		if next, cmd, handled := m.handleKey(msg); handled {
			return next, cmd
		}
	case runsLoadedMsg:
		if msg.err != nil {
			m.err = msg.err
			return m, nil
		}
		return m, m.list.SetItems(msg.items)
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.list.SetSize(msg.Width, msg.Height)
		return m, nil
	}

	// Everything else (arrows, scrolling, "/" filter) is handled by the list.
	var cmd tea.Cmd
	m.list, cmd = m.list.Update(msg)
	return m, cmd
}

// handleKey processes the app-level keys. handled is false when the key
// should be passed on to the list.
func (m Model) handleKey(msg tea.KeyPressMsg) (next Model, cmd tea.Cmd, handled bool) {
	key := msg.String()
	if key == "ctrl+c" {
		return m, tea.Quit, true
	}

	if m.mode == viewCompare {
		switch key {
		case "esc":
			m.mode = viewList
			return m, nil, true
		case "q":
			return m, tea.Quit, true
		}
		return m, nil, true
	}

	// While the filter input is focused every key is text for the filter.
	if m.list.FilterState() == list.Filtering {
		return m, nil, false
	}

	switch key {
	case "q":
		return m, tea.Quit, true
	case "space":
		next, cmd := m.toggleMark()
		return next, cmd, true
	case "enter":
		if len(m.marked) == maxMarked {
			return m.showComparison(), nil, true
		}
	}
	return m, nil, false
}

// toggleMark marks or unmarks the selected run. The first marked run is the
// base and the second the head; a third mark is ignored.
func (m Model) toggleMark() (Model, tea.Cmd) {
	item, ok := m.list.SelectedItem().(runItem)
	if !ok {
		return m, nil
	}

	if i := slices.Index(m.marked, item.id); i >= 0 {
		m.marked = slices.Delete(slices.Clone(m.marked), i, i+1)
	} else if len(m.marked) < maxMarked {
		m.marked = append(slices.Clone(m.marked), item.id)
	}
	return m, m.applyMarks()
}

// applyMarks rewrites every list item so its title reflects m.marked.
func (m Model) applyMarks() tea.Cmd {
	var cmds []tea.Cmd
	for i, it := range m.list.Items() {
		ri := it.(runItem)
		ri.mark = ""
		switch slices.Index(m.marked, ri.id) {
		case 0:
			ri.mark = markBase
		case 1:
			ri.mark = markHead
		}
		cmds = append(cmds, m.list.SetItem(i, ri))
	}
	return tea.Batch(cmds...)
}

// showComparison compares the two marked runs and switches to the report.
// compare.Compare is pure and fast, so calling it here is safe.
func (m Model) showComparison() Model {
	base, head := m.runByID(m.marked[0]), m.runByID(m.marked[1])
	m.report = compare.Compare(base.run, head.run, compare.Options{})
	m.mode = viewCompare
	return m
}

// runByID finds a loaded run in the list. The IDs come from m.marked, which
// only ever holds IDs of listed items.
func (m Model) runByID(id string) runItem {
	for _, it := range m.list.Items() {
		if ri := it.(runItem); ri.id == id {
			return ri
		}
	}
	return runItem{}
}

// View renders the current state. It must not change the model.
func (m Model) View() tea.View {
	if m.err != nil {
		return tea.NewView(fmt.Sprintf("Error: %v", m.err))
	}
	if m.mode == viewCompare {
		return tea.NewView(renderReport(m.report, m.marked[0], m.marked[1]))
	}
	if len(m.list.Items()) == 0 {
		return tea.NewView("No runs available. Use `flare import`.")
	}
	return tea.NewView(m.list.View())
}
