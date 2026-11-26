package tui

import (
	"fmt"

	"flare/internal/store"

	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
)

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
		// While the filter input is focused, "q" is text, not a quit key.
		if m.list.FilterState() == list.Filtering {
			break
		}
		switch msg.String() {
		case "q", "ctrl+c":
			return m, tea.Quit
		}
	case runsLoadedMsg:
		if msg.err != nil {
			m.err = msg.err
			return m, nil
		}
		m.list.SetItems(msg.items)
		return m, nil
	case tea.WindowSizeMsg:
		m.list.SetSize(msg.Width, msg.Height)
		return m, nil
	}

	// Everything else (arrows, scrolling, "/" filter) is handled by the list.
	var cmd tea.Cmd
	m.list, cmd = m.list.Update(msg)
	return m, cmd
}

// View renders the current state. It must not change the model.
func (m Model) View() tea.View {
	if m.err != nil {
		return tea.NewView(fmt.Sprintf("Error: %v", m.err))
	}
	if len(m.list.Items()) == 0 {
		return tea.NewView("No runs available. Use `flare import`.")
	}
	return tea.NewView(m.list.View())
}
