package tui

import (
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/RafaSG13/flare/internal/compare"
	"github.com/RafaSG13/flare/internal/model"
	"github.com/RafaSG13/flare/internal/store"
	"github.com/RafaSG13/flare/internal/tui/charts"

	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
)

// runsLoadedMsg is delivered to Update when loadRuns finishes. Exactly one
// of items or err is meaningful.
type runsLoadedMsg struct {
	items []list.Item // newest run first
	err   error
}

// loadRuns returns a command that reads every run from st, newest first,
// each compared with the run before it using threshold. The I/O runs in the
// command's goroutine, never inside Update or View, so the UI stays
// responsive; compare.Compare is pure and fast, so it runs there too.
func loadRuns(st store.Store, threshold float64) tea.Cmd {
	return func() tea.Msg {
		ids, err := st.List()
		if err != nil {
			return runsLoadedMsg{err: err}
		}
		runs := make([]runItem, 0, len(ids))
		for _, id := range ids {
			run, err := st.Get(id)
			if err != nil {
				return runsLoadedMsg{err: err}
			}
			runs = append(runs, runItem{id: id, run: run})
		}

		// Chronological order, ties by ID like toggleMark, so "previous"
		// means the run made just before.
		slices.SortStableFunc(runs, func(a, b runItem) int {
			if c := a.run.Meta.Date.Compare(b.run.Meta.Date); c != 0 {
				return c
			}
			return strings.Compare(a.id, b.id)
		})
		for i := 1; i < len(runs); i++ {
			rep := compare.Compare(runs[i-1].run, runs[i].run, compare.Options{Threshold: threshold})
			for _, b := range rep.Benchmarks {
				switch b.Verdict {
				case compare.Regression:
					runs[i].worse++
				case compare.Improvement:
					runs[i].better++
				}
			}
			runs[i].hasPrev = true
		}
		slices.Reverse(runs)

		// Length 0, capacity len(runs): append fills from the start. A
		// non-zero length would leave nil items that crash the list.
		items := make([]list.Item, 0, len(runs))
		for _, ri := range runs {
			items = append(items, ri)
		}
		return runsLoadedMsg{items: items}
	}
}

// runItem adapts a stored run to list.Item; runDelegate draws it.
type runItem struct {
	id      string
	run     model.Run
	mark    string // "", markBase or markHead: the role this run has in the pending comparison
	worse   int    // benchmarks that regressed vs the previous run (compare.Report verdicts)
	better  int    // benchmarks that improved vs the previous run
	hasPrev bool   // a previous run exists, so worse and better are meaningful
}

// Roles a marked run plays in a comparison.
const (
	markBase = "base"
	markHead = "head"
)

// FilterValue is the text matched when the user filters with "/".
func (r runItem) FilterValue() string {
	return r.id + " " + r.run.Meta.Label + " " + r.run.Meta.Commit
}

// Columns of the run table; RUN takes what is left. runFixed is every fixed
// column plus its separator, the cursor and the separator after RUN.
const (
	runColRole   = 6  // " BASE " pill
	runColCommit = 9  // git --short is 7+, longer in big repos; pad truncates with "…"
	runColDate   = 16 // "2006-01-02 15:04"
	runColBench  = 5
	runColVsPrev = 11 // "VS PREVIOUS"
	runFixed     = cursorWidth + (runColRole + 1) + (runColCommit + 1) + (runColDate + 1) + (runColBench + 1) + runColVsPrev + 1
)

// runNameWidth is the width of the RUN column in a table w cells wide. The
// extra cell is the one list.Model cuts from its title bar (spinner
// reserve), which would otherwise truncate the column header.
func runNameWidth(w int) int {
	return max(w-runFixed-1, 1)
}

// runColumnsHeader is the plain-text column header of a run table w cells
// wide.
func runColumnsHeader(w int) string {
	return pad("", cursorWidth) + pad("ROLE", runColRole) + " " + pad("RUN", runNameWidth(w)) + " " +
		pad("COMMIT", runColCommit) + " " + pad("DATE", runColDate) + " " + padLeft("BENCH", runColBench) + " " + "VS PREVIOUS"
}

// role is the 6-cell ROLE pill of a run marked as mark, or blanks.
func (s styles) role(mark string) string {
	switch mark {
	case markBase:
		return s.base.Render(" BASE ")
	case markHead:
		return s.head.Render(" HEAD ")
	default:
		return pad("", runColRole)
	}
}

// renderRunRow draws ri as one row of a run table w cells wide. Cells are
// padded as plain text first, then styled.
func (s styles) renderRunRow(ri runItem, selected bool, w int) string {
	marker, name := "  ", s.text
	if selected {
		marker, name = "▸ ", s.selected
	}
	meta := ri.run.Meta
	date := ""
	if !meta.Date.IsZero() {
		date = meta.Date.Format("2006-01-02 15:04")
	}

	var vs string
	switch {
	case !ri.hasPrev:
		vs = s.muted.Render("first run")
	case ri.worse == 0 && ri.better == 0:
		vs = s.muted.Render("· same")
	default:
		var parts []string
		if ri.worse > 0 {
			parts = append(parts, s.bad.Render(fmt.Sprintf("✗ %d", ri.worse)))
		}
		if ri.better > 0 {
			parts = append(parts, s.good.Render(fmt.Sprintf("✓ %d", ri.better)))
		}
		vs = strings.Join(parts, "  ")
	}

	return s.selected.Render(marker) + s.role(ri.mark) + " " +
		name.Render(pad(runTitle(ri.id, ri.run), runNameWidth(w))) + " " +
		s.muted.Render(pad(meta.Commit, runColCommit)) + " " +
		s.text.Render(pad(date, runColDate)) + " " +
		s.text.Render(padLeft(strconv.Itoa(len(ri.run.Benchmarks)), runColBench)) + " " + vs
}

// runDelegate draws each runItem as one row of the run table.
type runDelegate struct{ st styles }

func (d runDelegate) Height() int                         { return 1 }
func (d runDelegate) Spacing() int                        { return 0 }
func (d runDelegate) Update(tea.Msg, *list.Model) tea.Cmd { return nil }
func (d runDelegate) Render(w io.Writer, lm list.Model, index int, item list.Item) {
	ri, ok := item.(runItem)
	if !ok {
		return
	}
	// No highlight while typing a filter, like bubbles' default delegate.
	selected := index == lm.Index() && lm.FilterState() != list.Filtering
	fmt.Fprint(w, d.st.renderRunRow(ri, selected, lm.Width()))
}

// listHeader: the runs the list holds, then the pending comparison (base →
// head) and what the next step is.
func (m Model) listHeader() (string, string) {
	line1 := m.st.title.Render("FLARE") + m.st.text.Render(" · Runs · "+m.runSpan())

	slots := make([]string, 0, maxMarked)
	for i, mark := range []string{markBase, markHead} {
		desc := m.st.muted.Render("—")
		if i < len(m.marked) {
			desc = m.st.text.Render(runDesc(m.runByID(m.marked[i])))
		}
		slots = append(slots, m.st.role(mark)+" "+desc)
	}
	hint := [...]string{"space marks a run", "space marks one more run", "enter compares them"}[len(m.marked)]
	line2 := strings.Join(slots, m.st.muted.Render("  →  ")) + m.st.muted.Render("    "+hint)
	return line1, line2
}

// runSpan is how many runs are loaded and the oldest and newest of them.
func (m Model) runSpan() string {
	if len(m.runs) == 0 {
		return "0 runs"
	}
	runs := slices.Clone(m.runs)
	slices.SortStableFunc(runs, func(a, b charts.Run) int { return a.Run.Meta.Date.Compare(b.Run.Meta.Date) })
	oldest, newest := runs[0], runs[len(runs)-1]
	return fmt.Sprintf("%d runs: %s → %s", len(runs), runTitle(oldest.ID, oldest.Run), runTitle(newest.ID, newest.Run))
}
