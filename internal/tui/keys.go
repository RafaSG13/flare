package tui

import "charm.land/bubbles/v2/key"

// keyMap is every key binding of the TUI. The bindings are used both to
// match key presses and to build the shortcut bar and the help overlay.
type keyMap struct {
	Up, Down             key.Binding
	Mark, Open           key.Binding
	Trends               key.Binding
	Sort, Filter         key.Binding
	History              key.Binding
	PrevChart, NextChart key.Binding
	Charts               key.Binding // help only: both chart keys in one entry
	Metric               key.Binding
	Theme, Save          key.Binding
	Help, Back, Quit     key.Binding
}

// newKeyMap builds the default bindings.
func newKeyMap() keyMap {
	return keyMap{
		Up:        key.NewBinding(key.WithKeys("up", "k"), key.WithHelp("↑/k", "up")),
		Down:      key.NewBinding(key.WithKeys("down", "j"), key.WithHelp("↓/j", "down")),
		Mark:      key.NewBinding(key.WithKeys("space"), key.WithHelp("space", "mark run")),
		Open:      key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "compare")),
		Trends:    key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab", "trends")),
		Sort:      key.NewBinding(key.WithKeys("s"), key.WithHelp("s", "sort")),
		Filter:    key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "filter")),
		History:   key.NewBinding(key.WithKeys("enter", "h"), key.WithHelp("enter", "history")),
		PrevChart: key.NewBinding(key.WithKeys("["), key.WithHelp("[", "prev chart")),
		NextChart: key.NewBinding(key.WithKeys("]"), key.WithHelp("]", "next chart")),
		Charts:    key.NewBinding(key.WithKeys("[", "]"), key.WithHelp("[/]", "chart")),
		Metric:    key.NewBinding(key.WithKeys("m"), key.WithHelp("m", "metric")),
		Theme:     key.NewBinding(key.WithKeys("t"), key.WithHelp("t", "theme")),
		Save:      key.NewBinding(key.WithKeys("w"), key.WithHelp("w", "save settings")),
		Help:      key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "help")),
		Back:      key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "back")),
		Quit:      key.NewBinding(key.WithKeys("q", "ctrl+c"), key.WithHelp("q", "quit")),
	}
}

// shortHelp returns the bindings shown in the shortcut bar of mode.
func (k keyMap) shortHelp(mode viewMode) []key.Binding {
	switch mode {
	case viewCompare:
		// Sort lives in the help overlay: this bar must fit 80 columns.
		return []key.Binding{k.History, k.Filter, k.Charts, k.Metric, k.Help, k.Back, k.Quit}
	case viewTrends:
		return []key.Binding{k.History, k.Sort, k.Filter, k.Metric, k.Help, k.Back, k.Quit}
	case viewHistory:
		return []key.Binding{k.Metric, k.Help, k.Back, k.Quit}
	default:
		return []key.Binding{k.Mark, k.Open, k.Trends, k.Theme, k.Help, k.Quit}
	}
}

// fullHelp returns every binding, in columns, for the help overlay.
func (k keyMap) fullHelp() [][]key.Binding {
	return [][]key.Binding{
		{k.Mark, k.Open, k.Trends, k.Back, k.Quit},
		{k.Up, k.Down, k.Sort, k.Filter, k.History},
		{k.PrevChart, k.NextChart, k.Metric, k.Theme, k.Save, k.Help},
	}
}
