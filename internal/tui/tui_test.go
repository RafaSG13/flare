package tui

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/RafaSG13/flare/internal/compare"
	"github.com/RafaSG13/flare/internal/model"
	"github.com/RafaSG13/flare/internal/tui/theme"
)

// runWith builds a run with one benchmark whose ns/op is ns, made on day.
func runWith(ns float64, day int) model.Run {
	return model.Run{
		Meta: model.Meta{Commit: "abc", Date: time.Date(2026, 1, day, 0, 0, 0, 0, time.UTC)},
		Benchmarks: []model.Benchmark{{
			Name: "BenchmarkX",
			Samples: []model.Sample{{Iterations: 1, Metrics: []model.Metric{
				{Name: model.MetricNsPerOp, Value: ns},
			}}},
		}},
	}
}

func testStore() *fakeStore {
	return newFakeStore(
		[]string{"a", "b", "c"},
		map[string]model.Run{"a": runWith(100, 1), "b": runWith(200, 2), "c": runWith(300, 3)},
	)
}

// newTestModel returns a 100x30 model with the three runs of testStore
// loaded, as if Init had run.
func newTestModel(t *testing.T, opts Options) Model {
	t.Helper()
	m := newModel(testStore(), opts)
	m = update(t, m, tea.WindowSizeMsg{Width: 100, Height: 30})
	return update(t, m, runCmd(t, m.Init()))
}

// runCmd executes cmd and returns its message.
func runCmd(t *testing.T, cmd tea.Cmd) tea.Msg {
	t.Helper()
	if cmd == nil {
		t.Fatalf("got nil Cmd, want a Cmd")
	}
	return cmd()
}

// update sends msg to m and returns the new model, dropping the command.
func update(t *testing.T, m Model, msg tea.Msg) Model {
	t.Helper()
	next, _ := m.Update(msg)
	return next.(Model)
}

// keyMsg builds the key press a terminal would send for name.
func keyMsg(name string) tea.KeyPressMsg {
	switch name {
	case "space":
		return tea.KeyPressMsg{Code: tea.KeySpace}
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "tab":
		return tea.KeyPressMsg{Code: tea.KeyTab}
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case "down":
		return tea.KeyPressMsg{Code: tea.KeyDown}
	case "up":
		return tea.KeyPressMsg{Code: tea.KeyUp}
	}
	r := []rune(name)[0]
	return tea.KeyPressMsg{Code: r, Text: name}
}

// press sends the named keys one after another.
func press(t *testing.T, m Model, keys ...string) Model {
	t.Helper()
	for _, k := range keys {
		m = update(t, m, keyMsg(k))
	}
	return m
}

// compareModel returns a model in viewCompare for runs a (base) and b (head)
// with every run loaded for the charts. The list shows c, b, a: newest first.
func compareModel(t *testing.T) Model {
	t.Helper()
	m := newTestModel(t, Options{})
	m = press(t, m, "down", "space", "down", "space", "enter")
	return m
}

func TestQuitKeys(t *testing.T) {
	for _, key := range []string{"q"} {
		m := newTestModel(t, Options{})
		_, cmd := m.Update(keyMsg(key))
		if msg := runCmd(t, cmd); msg != (tea.QuitMsg{}) {
			t.Errorf("%q: got %T, want tea.QuitMsg", key, msg)
		}
	}
	m := newTestModel(t, Options{})
	_, cmd := m.Update(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	if msg := runCmd(t, cmd); msg != (tea.QuitMsg{}) {
		t.Errorf("ctrl+c: got %T, want tea.QuitMsg", msg)
	}
}

func TestRunsLoadedPopulatesList(t *testing.T) {
	m := newTestModel(t, Options{})
	if got := len(m.list.Items()); got != 3 {
		t.Errorf("got %d items, want 3", got)
	}

	m = update(t, newModel(testStore(), Options{}), runsLoadedMsg{err: errors.New("boom")})
	if m.err == nil {
		t.Errorf("got nil error, want the load error")
	}
}

func TestMarkingKeepsOrderAndCapsAtTwo(t *testing.T) {
	m := newTestModel(t, Options{})
	m = press(t, m, "space", "down", "space", "down", "space") // marks c, b; a is ignored

	if want := []string{"b", "c"}; !slices.Equal(m.marked, want) {
		t.Fatalf("got marked %v, want %v", m.marked, want)
	}

	m = press(t, m, "up", "space") // unmark b
	if want := []string{"c"}; !slices.Equal(m.marked, want) {
		t.Errorf("after unmark: got marked %v, want %v", m.marked, want)
	}
}

func TestMarksAreChronological(t *testing.T) {
	m := newTestModel(t, Options{})
	m = press(t, m, "space", "down", "down", "space") // mark c (day 3) first, then a (day 1)
	if want := []string{"a", "c"}; !slices.Equal(m.marked, want) {
		t.Fatalf("got marked %v, want %v", m.marked, want)
	}

	m = press(t, m, "enter")
	if m.mode != viewCompare {
		t.Fatalf("got mode %v, want viewCompare", m.mode)
	}
	if len(m.report.Benchmarks) != 1 || len(m.report.Benchmarks[0].Metrics) == 0 {
		t.Fatalf("got report %+v, want one benchmark with metrics", m.report)
	}
	d := m.report.Benchmarks[0].Metrics[0]
	if d.Base != 100 || d.Head != 300 || !m.report.HasRegression {
		t.Errorf("got %v -> %v regression=%v, want 100 -> 300 as a regression", d.Base, d.Head, m.report.HasRegression)
	}
}

func TestRunListNewestFirstWithVsPrevious(t *testing.T) {
	m := newTestModel(t, Options{})
	var ids []string
	byID := map[string]runItem{}
	for _, it := range m.list.Items() {
		ri := it.(runItem)
		ids = append(ids, ri.id)
		byID[ri.id] = ri
	}
	if want := []string{"c", "b", "a"}; !slices.Equal(ids, want) {
		t.Fatalf("got list order %v, want %v", ids, want)
	}
	for _, tc := range []struct {
		id            string
		worse, better int
		hasPrev       bool
	}{
		{"c", 1, 0, true}, // 200 -> 300
		{"b", 1, 0, true}, // 100 -> 200
		{"a", 0, 0, false},
	} {
		ri := byID[tc.id]
		if ri.worse != tc.worse || ri.better != tc.better || ri.hasPrev != tc.hasPrev {
			t.Errorf("%s: got worse=%d better=%d hasPrev=%v, want %d %d %v",
				tc.id, ri.worse, ri.better, ri.hasPrev, tc.worse, tc.better, tc.hasPrev)
		}
	}

	got := ansi.Strip(m.View().Content) // header words are styled separately
	for _, want := range []string{"FLARE · Runs · 3 runs", "VS PREVIOUS", "✗ 1", "first run", "space marks a run"} {
		if !strings.Contains(got, want) {
			t.Errorf("got %q, want it to contain %q", got, want)
		}
	}

	got = ansi.Strip(press(t, m, "space", "down", "space").View().Content)
	for _, want := range []string{" BASE ", " HEAD ", "enter compares them"} {
		if !strings.Contains(got, want) {
			t.Errorf("two marked: got %q, want it to contain %q", got, want)
		}
	}
}

func TestRunListImprovementAndSame(t *testing.T) {
	st := newFakeStore(
		[]string{"a", "b", "c"},
		map[string]model.Run{"a": runWith(300, 1), "b": runWith(150, 2), "c": runWith(150, 3)},
	)
	m := newModel(st, Options{})
	m = update(t, m, tea.WindowSizeMsg{Width: 100, Height: 30})
	m = update(t, m, runCmd(t, m.Init()))

	for _, it := range m.list.Items() {
		ri := it.(runItem)
		switch ri.id {
		case "b":
			if ri.better != 1 || ri.worse != 0 {
				t.Errorf("b: got better=%d worse=%d, want 1 0", ri.better, ri.worse)
			}
		case "c":
			if ri.better != 0 || ri.worse != 0 {
				t.Errorf("c: got better=%d worse=%d, want 0 0", ri.better, ri.worse)
			}
		}
	}
	got := m.View().Content
	for _, want := range []string{"✓ 1", "· same"} {
		if !strings.Contains(got, want) {
			t.Errorf("got %q, want it to contain %q", got, want)
		}
	}
}

func TestEnterComparesOnlyWithTwoMarked(t *testing.T) {
	m := newTestModel(t, Options{})
	m = press(t, m, "space", "enter")
	if m.mode != viewList {
		t.Fatalf("one marked run: got mode %v, want viewList", m.mode)
	}

	m = compareModel(t)
	if m.mode != viewCompare {
		t.Fatalf("two marked runs: got mode %v, want viewCompare", m.mode)
	}
	if !m.report.HasRegression {
		t.Errorf("100 -> 200 ns/op: got no regression, want one")
	}
	if got := len(m.runs); got != 3 {
		t.Errorf("got %d runs loaded for charts, want 3", got)
	}
	if got := m.focus(); got != "BenchmarkX" {
		t.Errorf("got focus %q, want BenchmarkX", got)
	}
}

func TestEscBehaviors(t *testing.T) {
	m := compareModel(t)

	// Help overlay: esc closes it and stays in compare.
	m = press(t, m, "?")
	if !m.showHelp {
		t.Fatalf("?: got showHelp false, want true")
	}
	m = press(t, m, "esc")
	if m.showHelp || m.mode != viewCompare {
		t.Errorf("esc on help: got showHelp=%v mode=%v, want false viewCompare", m.showHelp, m.mode)
	}

	// History: esc goes back to compare.
	m = press(t, m, "h")
	if m.mode != viewHistory {
		t.Fatalf("h: got mode %v, want viewHistory", m.mode)
	}
	m = press(t, m, "esc")
	if m.mode != viewCompare {
		t.Errorf("esc on history: got mode %v, want viewCompare", m.mode)
	}

	// Filter: esc clears it.
	m = press(t, m, "/", "z", "enter")
	if m.filter != "z" {
		t.Fatalf("got filter %q, want z", m.filter)
	}
	m = press(t, m, "/", "esc")
	if m.filter != "" || m.filtering {
		t.Errorf("esc on filter: got filter=%q filtering=%v, want empty false", m.filter, m.filtering)
	}

	// Compare: esc goes back to the list.
	m = press(t, m, "esc")
	if m.mode != viewList {
		t.Errorf("esc on compare: got mode %v, want viewList", m.mode)
	}
}

func TestSortToggle(t *testing.T) {
	m := compareModel(t)
	if m.sort != sortByDelta {
		t.Fatalf("got initial sort %v, want sortByDelta", m.sort)
	}
	m = press(t, m, "s")
	if m.sort != sortByName {
		t.Errorf("s: got sort %v, want sortByName", m.sort)
	}
	m = press(t, m, "s")
	if m.sort != sortByDelta {
		t.Errorf("s twice: got sort %v, want sortByDelta", m.sort)
	}
}

func TestFilterMode(t *testing.T) {
	m := compareModel(t)
	m = press(t, m, "/")
	if !m.filtering {
		t.Fatalf("/: got filtering false, want true")
	}
	// While filtering, "s" is text, not the sort key.
	m = press(t, m, "s")
	if m.sort != sortByDelta || m.input.Value() != "s" {
		t.Errorf("typing: got sort=%v input=%q, want sortByDelta and %q", m.sort, m.input.Value(), "s")
	}
	m = press(t, m, "enter")
	if m.filtering || m.filter != "s" {
		t.Errorf("enter: got filtering=%v filter=%q, want false %q", m.filtering, m.filter, "s")
	}
	if rows := visibleRows(m.report, m.sort, m.filter, model.MetricNsPerOp); len(rows) != 0 {
		t.Errorf("filter %q: got %d rows, want 0", m.filter, len(rows))
	}
}

func TestChartAndMetricKeysWithoutCharts(t *testing.T) {
	// With an empty registry "[" and "]" must not panic; "m" keeps ns/op
	// because the report only has that metric.
	m := compareModel(t)
	m = press(t, m, "]", "[", "m")
	if m.metric != model.MetricNsPerOp {
		t.Errorf("got metric %q, want %q", m.metric, model.MetricNsPerOp)
	}
}

func TestThemeAndSave(t *testing.T) {
	var saved []Settings
	m := newTestModel(t, Options{Save: func(s Settings) error {
		saved = append(saved, s)
		return nil
	}})

	m = press(t, m, "t")
	if want := theme.Names()[1]; m.th.Name != want {
		t.Errorf("t: got theme %q, want %q", m.th.Name, want)
	}

	next, cmd := m.Update(keyMsg("w"))
	m = update(t, next.(Model), runCmd(t, cmd))
	if len(saved) != 1 || saved[0].Theme != m.th.Name || saved[0].Metric != model.MetricNsPerOp {
		t.Errorf("got saved %+v, want one Settings with theme %q and ns/op", saved, m.th.Name)
	}
	if m.status != "settings saved" {
		t.Errorf("got status %q, want %q", m.status, "settings saved")
	}

	// Save disabled: no command, a message instead.
	m = newTestModel(t, Options{})
	_, cmd = m.Update(keyMsg("w"))
	if cmd != nil {
		t.Errorf("save disabled: got a Cmd, want nil")
	}
}

func TestSaveError(t *testing.T) {
	m := newTestModel(t, Options{Save: func(Settings) error { return errors.New("disk full") }})
	next, cmd := m.Update(keyMsg("w"))
	m = update(t, next.(Model), runCmd(t, cmd))
	if !strings.Contains(m.status, "disk full") {
		t.Errorf("got status %q, want it to mention the error", m.status)
	}
}

func TestHistoryView(t *testing.T) {
	m := compareModel(t)
	m = press(t, m, "enter")
	if m.mode != viewHistory || m.historyBack != viewCompare {
		t.Fatalf("enter: got mode=%v back=%v, want viewHistory and viewCompare", m.mode, m.historyBack)
	}
	got := m.View().Content
	for _, want := range []string{"History · X", "✗ worsening", "biggest step"} {
		if !strings.Contains(got, want) {
			t.Errorf("history view: got %q, want it to contain %q", got, want)
		}
	}
	m = press(t, m, "esc")
	if m.mode != viewCompare {
		t.Errorf("esc: got mode %v, want viewCompare", m.mode)
	}
}

func TestTrendsView(t *testing.T) {
	m := newTestModel(t, Options{})
	m = press(t, m, "tab")
	if m.mode != viewTrends {
		t.Fatalf("tab: got mode %v, want viewTrends", m.mode)
	}
	got := m.View().Content
	for _, want := range []string{"Trends", "X", "+200.0%", "✗ worsening"} {
		if !strings.Contains(got, want) {
			t.Errorf("trends view: got %q, want it to contain %q", got, want)
		}
	}

	m = press(t, m, "enter")
	if m.mode != viewHistory || m.historyBack != viewTrends || m.historyOf != "BenchmarkX" {
		t.Fatalf("enter: got mode=%v back=%v of=%q, want history of BenchmarkX from trends", m.mode, m.historyBack, m.historyOf)
	}
	m = press(t, m, "esc")
	if m.mode != viewTrends {
		t.Fatalf("esc on history: got mode %v, want viewTrends", m.mode)
	}
	m = press(t, m, "esc")
	if m.mode != viewList {
		t.Errorf("esc on trends: got mode %v, want viewList", m.mode)
	}
}

func TestCompareHeaderCounts(t *testing.T) {
	got := compareModel(t).View().Content
	for _, want := range []string{"✗ 1 worse", "threshold ±5%"} {
		if !strings.Contains(got, want) {
			t.Errorf("compare header: got %q, want it to contain %q", got, want)
		}
	}
}

func TestSparkFor(t *testing.T) {
	flat := []rune(sparkFor([]float64{100, 101, 100}, 5))
	if len(flat) != 3 || flat[0] != flat[1] || flat[1] != flat[2] {
		t.Errorf("noise below the threshold: got %q, want a flat line", string(flat))
	}
	if got := sparkFor([]float64{100, 200}, 5); got != "▁█" {
		t.Errorf("real change: got %q, want %q", got, "▁█")
	}
}

func TestViewsRender(t *testing.T) {
	m := compareModel(t)
	for _, tc := range []struct {
		name string
		m    Model
		want string
	}{
		{"compare", m, "FLARE"},
		{"help", press(t, m, "?"), "Help"},
		{"too small", update(t, m, tea.WindowSizeMsg{Width: 60, Height: 10}), "Terminal too small"},
	} {
		if got := tc.m.View().Content; !strings.Contains(got, tc.want) {
			t.Errorf("%s: got %q, want it to contain %q", tc.name, got, tc.want)
		}
	}
}

func TestVisibleRows(t *testing.T) {
	ns := func(name string, pct float64, valid bool) compare.BenchmarkReport {
		return compare.BenchmarkReport{Name: name, Metrics: []compare.MetricDelta{
			{Name: model.MetricNsPerOp, DeltaPct: pct, Valid: valid},
		}}
	}
	rep := compare.Report{Benchmarks: []compare.BenchmarkReport{
		ns("BenchmarkB", -10, true),
		ns("BenchmarkA", 5, true),
		ns("BenchmarkC", 40, true),
		ns("BenchmarkD", 0, false),
		{Name: "BenchmarkE", Verdict: compare.OnlyInBase},
	}}

	tests := []struct {
		name   string
		mode   sortMode
		filter string
		want   []string
	}{
		{"by name", sortByName, "", []string{"BenchmarkA", "BenchmarkB", "BenchmarkC", "BenchmarkD", "BenchmarkE"}},
		{"by delta worst first", sortByDelta, "", []string{"BenchmarkC", "BenchmarkA", "BenchmarkB", "BenchmarkD", "BenchmarkE"}},
		{"filter case-insensitive", sortByName, "benchmarkb", []string{"BenchmarkB"}},
		{"filter and delta", sortByDelta, "k", []string{"BenchmarkC", "BenchmarkA", "BenchmarkB", "BenchmarkD", "BenchmarkE"}},
		{"no match", sortByName, "zzz", nil},
	}
	for _, tc := range tests {
		var got []string
		for _, b := range visibleRows(rep, tc.mode, tc.filter, model.MetricNsPerOp) {
			got = append(got, b.Name)
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
	if rep.Benchmarks[0].Name != "BenchmarkB" {
		t.Errorf("visibleRows modified its input")
	}
}

func TestLayout(t *testing.T) {
	tests := []struct {
		name          string
		w, h          int
		small         bool
		wantBodyH     int
		wantLeftWidth int
	}{
		{"minimum", 80, 24, false, 21, 44},
		{"normal", 120, 40, false, 37, 66},
		{"large", 240, 60, false, 57, 132},
		{"narrow", 79, 24, true, 21, 43},
		{"short", 80, 23, true, 20, 44},
		{"tiny", 10, 1, true, 0, 5},
	}
	for _, tc := range tests {
		left, right, body := layout(tc.w, tc.h)
		if got := tooSmall(tc.w, tc.h); got != tc.small {
			t.Errorf("%s: got tooSmall %v, want %v", tc.name, got, tc.small)
		}
		if left.W+right.W != tc.w {
			t.Errorf("%s: got panel widths %d+%d, want sum %d", tc.name, left.W, right.W, tc.w)
		}
		if left.H != tc.wantBodyH || right.H != tc.wantBodyH || body.H != tc.wantBodyH {
			t.Errorf("%s: got heights %d/%d/%d, want %d", tc.name, left.H, right.H, body.H, tc.wantBodyH)
		}
		if left.W != tc.wantLeftWidth {
			t.Errorf("%s: got left width %d, want %d", tc.name, left.W, tc.wantLeftWidth)
		}
	}
}

func TestRenderPanelSize(t *testing.T) {
	s := newStyles(theme.Default())
	sz := panelSize{W: 30, H: 8}
	out := s.renderPanel("A very long panel title that does not fit", "line\nline\nline\nline\nline\nline\nline\nline", sz)
	if got := lipgloss.Width(out); got != sz.W {
		t.Errorf("got width %d, want %d", got, sz.W)
	}
	if got := lipgloss.Height(out); got != sz.H {
		t.Errorf("got height %d, want %d", got, sz.H)
	}
}

func TestTruncate(t *testing.T) {
	tests := []struct {
		s    string
		w    int
		want string
	}{
		{"short", 10, "short"},
		{"exactly10!", 10, "exactly10!"},
		{"BenchmarkVeryLongName", 10, "Benchmark…"},
		{"abc", 0, ""},
		{"abc", 1, "…"},
	}
	for _, tc := range tests {
		if got := truncate(tc.s, tc.w); got != tc.want {
			t.Errorf("truncate(%q, %d): got %q, want %q", tc.s, tc.w, got, tc.want)
		}
	}
}

func TestRenderTableWidths(t *testing.T) {
	s := newStyles(theme.Default())
	rows := []compare.BenchmarkReport{{
		Name:    "BenchmarkAnExtremelyLongNameThatMustBeTruncated",
		Verdict: compare.Regression,
		Metrics: []compare.MetricDelta{{Name: model.MetricNsPerOp, Base: 100, Head: 150, DeltaPct: 50, Valid: true}},
	}}
	for _, w := range []int{30, 38, 60} {
		for i, line := range strings.Split(s.renderTable(rows, model.MetricNsPerOp, 5, 0, w, 5), "\n") {
			if got := lipgloss.Width(line); got > w {
				t.Errorf("w=%d line %d: got width %d, want <= %d", w, i, got, w)
			}
		}
	}
	got := s.renderTable(rows, model.MetricNsPerOp, 5, 0, 60, 5)
	for _, want := range []string{"+50.0%", "✗ worse", "…"} {
		if !strings.Contains(got, want) {
			t.Errorf("got %q, want it to contain %q", got, want)
		}
	}
}
