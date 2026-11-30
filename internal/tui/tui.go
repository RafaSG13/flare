package tui

import (
	"fmt"
	"slices"
	"strings"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/list"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/RafaSG13/flare/internal/compare"
	"github.com/RafaSG13/flare/internal/model"
	"github.com/RafaSG13/flare/internal/store"
	"github.com/RafaSG13/flare/internal/tui/charts"
	"github.com/RafaSG13/flare/internal/tui/theme"
)

// viewMode selects which screen the TUI shows.
type viewMode int

const (
	viewList    viewMode = iota // browse runs and mark two of them
	viewCompare                 // dashboard of the marked runs
	viewHistory                 // history of one benchmark
	viewTrends                  // every benchmark over every run
)

// maxMarked is how many runs can be marked: base and head.
const maxMarked = 2

// Options configures the TUI. The zero value works: default theme, ns/op,
// the default threshold and no way to save settings.
type Options struct {
	Theme        theme.Theme // palette; zero means theme.Default()
	DefaultChart string      // name of the chart shown first; "" means the first one
	Metric       string      // metric drawn at start; "" means ns/op
	Threshold    float64     // regression threshold in percent; 0 means compare.DefaultThreshold
	// Save persists the settings when the user presses "w". Nil disables it.
	Save func(Settings) error
}

// Settings are the user choices that "w" saves.
type Settings struct {
	Theme, Chart, Metric string
}

// Run starts the interactive explorer and blocks until the user quits.
// Runs are read from st; the store is injected so the TUI does not know
// where history lives.
func Run(st store.Store, opts Options) error {
	_, err := tea.NewProgram(newModel(st, opts)).Run()
	return err
}

// Model is the whole state of the TUI. Bubble Tea calls Init once, then
// Update for every message and View after every Update.
type Model struct {
	store store.Store
	opts  Options
	th    theme.Theme
	st    styles
	keys  keyMap
	help  help.Model
	list  list.Model
	err   error // set when loading runs failed

	mode   viewMode
	marked []string // IDs marked for comparison, sorted by run date: marked[0] is the base, marked[1] the head

	runs []charts.Run // every stored run, filled when the run list loads

	// Compare dashboard.
	report    compare.Report
	chartIdx  int // index in charts.For(data)
	metric    string
	cursor    int // selected row of visibleRows
	sort      sortMode
	filter    string          // applied benchmark name filter
	filtering bool            // true while the filter input is focused
	input     textinput.Model // filter input
	showHelp  bool            // help overlay on top of the body
	status    string          // short message in the header, e.g. "settings saved"

	// Trends and history screens.
	trendCursor int      // selected row of the Trends table
	historyOf   string   // full name of the benchmark shown in viewHistory
	historyBack viewMode // screen that esc returns to from viewHistory

	width, height int // terminal size
}

// newModel builds the initial model, filling in the defaults of opts.
func newModel(st store.Store, opts Options) Model {
	if opts.Theme.Primary == nil {
		opts.Theme = theme.Default()
	}
	if opts.Metric == "" {
		opts.Metric = model.MetricNsPerOp
	}
	if opts.Threshold <= 0 {
		opts.Threshold = compare.DefaultThreshold
	}

	in := textinput.New()
	in.Prompt = "/ "
	in.Placeholder = "benchmark name"

	m := Model{
		store:  st,
		opts:   opts,
		keys:   newKeyMap(),
		help:   help.New(),
		list:   list.New(nil, runDelegate{}, 0, 0),
		metric: opts.Metric,
		input:  in,
	}
	m.list.SetShowHelp(false)      // the shortcut bar replaces the list help
	m.list.SetShowStatusBar(false) // the panel title says what is shown
	m.list.SetStatusBarItemName("run", "runs")
	m.list.FilterInput.Prompt = "/ "
	m.applyTheme(opts.Theme)
	return m
}

// applyTheme switches every style to theme t.
func (m *Model) applyTheme(t theme.Theme) {
	m.th = t
	m.st = newStyles(t)
	m.help.Styles.ShortKey = m.st.selected
	m.help.Styles.ShortDesc = m.st.muted
	m.help.Styles.ShortSeparator = m.st.muted
	m.help.Styles.FullKey = m.st.selected
	m.help.Styles.FullDesc = m.st.muted
	m.help.Styles.FullSeparator = m.st.muted
	m.help.Styles.Ellipsis = m.st.muted
	// list.New copies the pagination dots once and never applies
	// Styles.Filter to FilterInput, so both are set directly.
	m.list.SetDelegate(runDelegate{st: m.st})
	m.list.Styles.TitleBar = lipgloss.NewStyle() // column header row only, no padding
	m.list.Styles.Title = m.st.header
	m.list.Styles.NoItems = m.st.muted
	m.list.Styles.ArabicPagination = m.st.muted
	m.list.Styles.PaginationStyle = lipgloss.NewStyle().PaddingLeft(cursorWidth)
	m.list.Paginator.ActiveDot = m.st.selected.Render("●") // same dots as chartPanel
	m.list.Paginator.InactiveDot = m.st.muted.Render("○")
	in := inputStyles(m.st, t)
	m.list.FilterInput.SetStyles(in)
	m.input.SetStyles(in) // the dashboard filter gets the same look
}

// Init is called once at startup. It returns the command that loads the
// stored runs in the background; the result arrives in Update as a
// runsLoadedMsg.
func (m Model) Init() tea.Cmd {
	return loadRuns(m.store, m.opts.Threshold)
}

// savedMsg reports the outcome of saving the settings.
type savedMsg struct{ err error }

// Update is the only place where state changes. It reacts to one message
// and returns the new model plus an optional command to run next. It never
// does I/O: that is what the returned commands are for.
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
		// m.runs feeds the charts, oldest first; the list shows newest first.
		m.runs = make([]charts.Run, 0, len(msg.items))
		for i := len(msg.items) - 1; i >= 0; i-- {
			ri := msg.items[i].(runItem)
			m.runs = append(m.runs, charts.Run{ID: ri.id, Run: ri.run})
		}
		return m, m.list.SetItems(msg.items)
	case savedMsg:
		if msg.err != nil {
			m.status = "save failed: " + msg.err.Error()
		} else {
			m.status = "settings saved"
		}
		return m, nil
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		_, _, body := layout(msg.Width, msg.Height)
		m.list.SetSize(max(body.W-2, 0), max(body.H-3, 0)) // panel borders (2) and panel title (1)
		m.list.Title = runColumnsHeader(m.list.Width())
		m.help.SetWidth(msg.Width)
		return m, nil
	}

	// The filter input needs every message (cursor blink, paste).
	if m.filtering {
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		return m, cmd
	}
	if m.mode != viewList {
		return m, nil
	}
	// Everything else (arrows, scrolling, "/" filter) is handled by the list.
	var cmd tea.Cmd
	m.list, cmd = m.list.Update(msg)
	return m, cmd
}

// handleKey processes key presses. handled is false when the key should be
// passed on to the list.
func (m Model) handleKey(msg tea.KeyPressMsg) (next Model, cmd tea.Cmd, handled bool) {
	if msg.String() == "ctrl+c" {
		return m, tea.Quit, true
	}
	if m.filtering {
		next, cmd = m.handleFilterKey(msg)
		return next, cmd, true
	}

	// While the list's own filter is focused every key is text for it.
	if m.mode == viewList && m.list.FilterState() == list.Filtering {
		return m, nil, false
	}

	if m.showHelp {
		switch {
		case key.Matches(msg, m.keys.Quit):
			return m, tea.Quit, true
		case key.Matches(msg, m.keys.Help, m.keys.Back):
			m.showHelp = false
		}
		return m, nil, true
	}

	// Keys that work on every screen.
	m.status = ""
	switch {
	case key.Matches(msg, m.keys.Quit):
		return m, tea.Quit, true
	case key.Matches(msg, m.keys.Help):
		m.showHelp = true
		return m, nil, true
	case key.Matches(msg, m.keys.Theme):
		m.cycleTheme()
		return m, nil, true
	case key.Matches(msg, m.keys.Save):
		return m, m.saveSettings(), true
	}

	switch m.mode {
	case viewCompare:
		next, cmd = m.handleCompareKey(msg)
		return next, cmd, true
	case viewTrends:
		next, cmd = m.handleTrendsKey(msg)
		return next, cmd, true
	case viewHistory:
		next, cmd = m.handleHistoryKey(msg)
		return next, cmd, true
	}
	return m.handleListKey(msg)
}

// handleListKey handles the keys of the run list.
func (m Model) handleListKey(msg tea.KeyPressMsg) (next Model, cmd tea.Cmd, handled bool) {
	switch {
	case key.Matches(msg, m.keys.Mark):
		next, cmd := m.toggleMark()
		return next, cmd, true
	case key.Matches(msg, m.keys.Open):
		if len(m.marked) == maxMarked {
			next, cmd := m.showComparison()
			return next, cmd, true
		}
	case key.Matches(msg, m.keys.Trends):
		m.mode = viewTrends
		return m, nil, true
	}
	return m, nil, false
}

// handleCompareKey handles the keys of the dashboard.
func (m Model) handleCompareKey(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	rows := visibleRows(m.report, m.sort, m.filter, m.metric)
	switch {
	case key.Matches(msg, m.keys.Back):
		m.mode = viewList
	case key.Matches(msg, m.keys.Up):
		m.cursor = max(m.cursor-1, 0)
	case key.Matches(msg, m.keys.Down):
		m.cursor = min(m.cursor+1, max(len(rows)-1, 0))
	case key.Matches(msg, m.keys.Sort):
		m.sort = m.sort.toggled()
		m.cursor = 0
	case key.Matches(msg, m.keys.Filter):
		m.filtering = true
		m.input.SetValue(m.filter)
		return m, m.input.Focus()
	case key.Matches(msg, m.keys.History):
		if len(rows) > 0 {
			m.historyOf, m.historyBack = m.focus(), viewCompare
			m.mode = viewHistory
		}
	case key.Matches(msg, m.keys.NextChart):
		m.stepChart(1)
	case key.Matches(msg, m.keys.PrevChart):
		m.stepChart(-1)
	case key.Matches(msg, m.keys.Metric):
		m.nextMetric()
	}
	return m, nil
}

// handleHistoryKey handles the keys of the history screen.
func (m Model) handleHistoryKey(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	switch {
	case key.Matches(msg, m.keys.Back):
		m.mode = m.historyBack
	case key.Matches(msg, m.keys.Metric):
		m.nextMetric()
	}
	return m, nil
}

// handleFilterKey handles a key while the filter input is focused: enter
// applies the text, esc clears the filter, anything else edits the text.
func (m Model) handleFilterKey(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	switch msg.String() {
	case "enter":
		m.filter = m.input.Value()
		m.filtering = false
		m.input.Blur()
		m.cursor, m.trendCursor = 0, 0
		return m, nil
	case "esc":
		m.filter = ""
		m.filtering = false
		m.input.Blur()
		m.input.Reset()
		m.cursor, m.trendCursor = 0, 0
		return m, nil
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return m, cmd
}

// cycleTheme switches to the next theme of theme.Names().
func (m *Model) cycleTheme() {
	names := theme.Names()
	next := (slices.Index(names, m.th.Name) + 1) % len(names)
	if t, ok := theme.ByName(names[next]); ok {
		m.applyTheme(t)
	}
}

// saveSettings returns the command that saves the current settings, or
// sets a status message when saving is disabled.
func (m *Model) saveSettings() tea.Cmd {
	if m.opts.Save == nil {
		m.status = "saving is disabled"
		return nil
	}
	save, s := m.opts.Save, m.settings()
	return func() tea.Msg { return savedMsg{err: save(s)} }
}

// settings returns the choices that "w" saves.
func (m Model) settings() Settings {
	chart := m.opts.DefaultChart
	if cs := charts.For(m.chartData()); len(cs) > 0 {
		chart = cs[m.chartIndex(len(cs))].Name()
	}
	return Settings{Theme: m.th.Name, Chart: chart, Metric: m.metric}
}

// toggleMark marks or unmarks the selected run. A third mark is ignored.
// Marks are kept sorted by run date, so the older of the two runs is always
// the base whatever order the user marked them in.
func (m Model) toggleMark() (Model, tea.Cmd) {
	item, ok := m.list.SelectedItem().(runItem)
	if !ok {
		return m, nil
	}

	if i := slices.Index(m.marked, item.id); i >= 0 {
		m.marked = slices.Delete(slices.Clone(m.marked), i, i+1)
	} else if len(m.marked) < maxMarked {
		marked := append(slices.Clone(m.marked), item.id)
		slices.SortFunc(marked, func(a, b string) int {
			if c := m.runByID(a).run.Meta.Date.Compare(m.runByID(b).run.Meta.Date); c != 0 {
				return c
			}
			return strings.Compare(a, b)
		})
		m.marked = marked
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

// showComparison compares the two marked runs and switches to the dashboard.
// compare.Compare is pure and fast, so calling it here is safe.
func (m Model) showComparison() (Model, tea.Cmd) {
	base, head := m.runByID(m.marked[0]), m.runByID(m.marked[1])
	m.report = compare.Compare(base.run, head.run, compare.Options{Threshold: m.opts.Threshold})
	m.mode = viewCompare
	m.cursor, m.trendCursor, m.chartIdx = 0, 0, 0
	m.filter, m.filtering = "", false
	if !slices.Contains(charts.Metrics(charts.Data{Report: m.report}), m.metric) {
		m.metric = model.MetricNsPerOp
	}
	m.selectDefaultChart()
	return m, nil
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

// focus returns the benchmark under the table cursor, or "".
func (m Model) focus() string {
	rows := visibleRows(m.report, m.sort, m.filter, m.metric)
	if m.cursor < 0 || m.cursor >= len(rows) {
		return ""
	}
	return rows[m.cursor].Name
}

// chartData builds what the charts draw from.
func (m Model) chartData() charts.Data {
	d := charts.Data{
		Report:    m.report,
		Runs:      m.runs,
		Metric:    m.metric,
		Focus:     m.focus(),
		Threshold: m.opts.Threshold,
	}
	if len(m.marked) == maxMarked {
		d.BaseID, d.HeadID = m.marked[0], m.marked[1]
	}
	return d
}

// chartIndex returns the active chart index, falling back to the first
// chart when chartIdx no longer exists (n charts are applicable).
func (m Model) chartIndex(n int) int {
	if m.chartIdx < 0 || m.chartIdx >= n {
		return 0
	}
	return m.chartIdx
}

// stepChart moves the active chart by delta, wrapping around.
func (m *Model) stepChart(delta int) {
	n := len(charts.For(m.chartData()))
	if n == 0 {
		return
	}
	m.chartIdx = (m.chartIndex(n) + delta + n) % n
}

// selectDefaultChart activates opts.DefaultChart once the runs are loaded,
// as long as the user has not switched charts yet.
func (m *Model) selectDefaultChart() {
	if m.opts.DefaultChart == "" || m.chartIdx != 0 {
		return
	}
	for i, c := range charts.For(m.chartData()) {
		if c.Name() == m.opts.DefaultChart {
			m.chartIdx = i
			return
		}
	}
}

// nextMetric selects the next metric present in the data.
func (m *Model) nextMetric() {
	names := charts.Metrics(m.chartData())
	if len(names) == 0 {
		return
	}
	m.metric = names[(slices.Index(names, m.metric)+1)%len(names)]
}

// View renders the current state. It must not change the model.
func (m Model) View() tea.View {
	var v tea.View
	switch {
	case m.err != nil:
		v = tea.NewView(fmt.Sprintf("Error: %v", m.err))
	case m.mode == viewList && len(m.list.Items()) == 0:
		v = tea.NewView(m.st.muted.Render("No runs available. Use `flare import`."))
	default:
		v = tea.NewView(m.viewDashboard())
	}
	v.AltScreen = true
	return v
}

// footer is the shortcut bar, or the filter input while it is focused.
func (m Model) footer() string {
	if m.filtering {
		return m.input.View()
	}
	return m.help.ShortHelpView(m.keys.shortHelp(m.mode))
}

// helpPanel is the help overlay: every key binding in a panel of size sz.
func (m Model) helpPanel(sz panelSize) string {
	return m.st.renderPanel("Help", m.help.FullHelpView(m.keys.fullHelp()), sz)
}

// viewDashboard renders every screen with runs: header, body and shortcut
// bar, or a notice when the terminal is too small.
func (m Model) viewDashboard() string {
	if tooSmall(m.width, m.height) {
		return m.st.warn.Render(fmt.Sprintf(
			"Terminal too small (%dx%d). Resize to at least %dx%d.",
			m.width, m.height, minWidth, minHeight))
	}
	left, right, body := layout(m.width, m.height)

	var main string
	switch {
	case m.showHelp:
		main = m.helpPanel(body)
	case m.mode == viewList:
		main = m.runsPanel(body)
	case m.mode == viewHistory:
		main = m.historyBody(body)
	case m.mode == viewTrends:
		title := "Trends · " + m.metric + " · " + m.sort.String()
		if m.filter != "" {
			title += " · /" + m.filter
		}
		main = m.st.renderPanel(title, m.renderTrends(m.trendRows(), body.W-2, body.H-3), body)
	default:
		main = lipgloss.JoinHorizontal(lipgloss.Top, m.metricsPanel(left), m.chartPanel(right))
	}
	line1, line2 := m.headerLines()
	return lipgloss.JoinVertical(lipgloss.Left, line1, line2, main, m.footer())
}

// headerLines are the two header rows of the dashboard screens: what is
// shown on the first, how it fares on the second, then the status message.
// Each is cut to the terminal width.
func (m Model) headerLines() (string, string) {
	var line1, line2 string
	switch m.mode {
	case viewList:
		line1, line2 = m.listHeader()
	case viewTrends:
		line1, line2 = m.trendsHeader()
	case viewHistory:
		line1, line2 = m.historyHeader()
	default:
		line1, line2 = m.compareHeader()
	}
	if m.status != "" {
		line2 += "  " + m.st.muted.Render(m.status)
	}
	clip := lipgloss.NewStyle().MaxWidth(m.width)
	return clip.Render(line1), clip.Render(line2)
}

// runTitle is the name a run goes by on screen: its label, else its ID.
func runTitle(id string, run model.Run) string {
	if run.Meta.Label != "" {
		return run.Meta.Label
	}
	return id
}

// runDesc describes a run in the header: title, commit and date.
func runDesc(ri runItem) string {
	parts := []string{runTitle(ri.id, ri.run)}
	if ri.run.Meta.Commit != "" {
		parts = append(parts, ri.run.Meta.Commit)
	}
	return strings.Join(append(parts, ri.run.Meta.Date.Format("01-02 15:04")), " · ")
}

// thresholdNote is the muted "metric · threshold" tail of the second header
// line.
func (m Model) thresholdNote() string {
	return m.st.muted.Render(fmt.Sprintf("    %s · threshold ±%g%%", m.metric, m.opts.Threshold))
}

// compareHeader: base → head, then how many benchmarks got worse, better or
// stayed the same for the selected metric.
func (m Model) compareHeader() (string, string) {
	line1 := m.st.title.Render("FLARE")
	if len(m.marked) == maxMarked {
		line1 += "  " + m.st.text.Render(runDesc(m.runByID(m.marked[0]))) +
			m.st.muted.Render("  →  ") + m.st.text.Render(runDesc(m.runByID(m.marked[1])))
	}

	var worse, better, same, oneSided, regressions int
	for _, b := range m.report.Benchmarks {
		if b.Verdict == compare.Regression {
			regressions++
		}
		if b.Verdict == compare.OnlyInBase || b.Verdict == compare.OnlyInHead {
			oneSided++
			continue
		}
		pct, ok := metricDeltaPct(b, m.metric)
		if !ok {
			continue
		}
		switch compare.Classify(pct, m.opts.Threshold) {
		case compare.Regression:
			worse++
		case compare.Improvement:
			better++
		default:
			same++
		}
	}
	line2 := m.st.bad.Render(fmt.Sprintf("✗ %d worse", worse)) + "  " +
		m.st.good.Render(fmt.Sprintf("✓ %d better", better)) + "  " +
		m.st.muted.Render(fmt.Sprintf("· %d same", same))
	if oneSided > 0 {
		line2 += "  " + m.st.warn.Render(fmt.Sprintf("! %d only in one run", oneSided))
	}
	if regressions > worse {
		line2 += m.st.muted.Render(fmt.Sprintf("  (%d worse in other metrics)", regressions-worse))
	}
	return line1, line2 + m.thresholdNote()
}

// chartPanel is the right panel: the active chart with its title, the
// pagination dots and a hint on how to read it, or a notice when no chart
// applies.
func (m Model) chartPanel(sz panelSize) string {
	d := m.chartData()
	cs := charts.For(d)
	if len(cs) == 0 {
		return m.st.renderPanel("Charts", m.st.muted.Render("No chart applies to this data"), sz)
	}
	idx := m.chartIndex(len(cs))
	dots := make([]string, len(cs))
	for i := range cs {
		dots[i] = "○"
		if i == idx {
			dots[i] = "●"
		}
	}
	title := cs[idx].Name() + "  " + strings.Join(dots, " ")
	content := m.st.muted.Render(truncate(cs[idx].Hint(d), sz.W-2)) + "\n" +
		cs[idx].Render(d, sz.W-2, sz.H-4, m.th)
	return m.st.renderPanel(title, content, sz)
}

// metricsPanel is the left panel: the benchmarks table.
func (m Model) metricsPanel(sz panelSize) string {
	title := "Benchmarks · " + m.metric + " · " + m.sort.String()
	if m.filter != "" {
		title += " · /" + m.filter
	}
	rows := visibleRows(m.report, m.sort, m.filter, m.metric)
	return m.st.renderPanel(title, m.st.renderTable(rows, m.metric, m.opts.Threshold, m.cursor, sz.W-2, sz.H-3), sz)
}

// runsPanel is the run list in a panel of size sz; its title shows the
// applied "/" filter.
func (m Model) runsPanel(sz panelSize) string {
	title := fmt.Sprintf("Runs · newest first · threshold ±%g%%", m.opts.Threshold)
	if m.list.FilterState() == list.FilterApplied {
		title += fmt.Sprintf(" · /%s · %d of %d", m.list.FilterValue(), len(m.list.VisibleItems()), len(m.list.Items()))
	}
	return m.st.renderPanel(title, m.list.View(), sz)
}
