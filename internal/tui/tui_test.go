package tui

import (
	"slices"
	"testing"

	"github.com/RafaSG13/flare/internal/model"

	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
)

func runWith(ns float64) model.Run {
	return model.Run{Benchmarks: []model.Benchmark{{
		Name: "BenchmarkX",
		Samples: []model.Sample{{Iterations: 1, Metrics: []model.Metric{
			{Name: model.MetricNsPerOp, Value: ns},
		}}},
	}}}
}

func newTestModel() Model {
	l := list.New(nil, list.NewDefaultDelegate(), 80, 20)
	l.SetItems([]list.Item{
		runItem{id: "a", run: runWith(100)},
		runItem{id: "b", run: runWith(200)},
		runItem{id: "c", run: runWith(300)},
	})
	return Model{list: l}
}

func press(m Model, key string) Model {
	var msg tea.KeyPressMsg
	switch key {
	case "space":
		msg = tea.KeyPressMsg{Code: tea.KeySpace}
	case "enter":
		msg = tea.KeyPressMsg{Code: tea.KeyEnter}
	case "esc":
		msg = tea.KeyPressMsg{Code: tea.KeyEscape}
	case "down":
		msg = tea.KeyPressMsg{Code: tea.KeyDown}
	}
	next, _ := m.Update(msg)
	return next.(Model)
}

func TestMarkingKeepsOrderAndCapsAtTwo(t *testing.T) {
	m := newTestModel()
	m = press(m, "space") // a -> base
	m = press(m, "down")
	m = press(m, "space") // b -> head
	m = press(m, "down")
	m = press(m, "space") // c: ignored, already two marked

	if want := []string{"a", "b"}; !slices.Equal(m.marked, want) {
		t.Fatalf("marked = %v, want %v", m.marked, want)
	}
}

func TestEnterComparesOnlyWithTwoMarked(t *testing.T) {
	m := newTestModel()
	m = press(m, "space")
	m = press(m, "enter")
	if m.mode != viewList {
		t.Fatalf("one marked run: mode = %v, want viewList", m.mode)
	}

	m = press(m, "down")
	m = press(m, "space")
	m = press(m, "enter")
	if m.mode != viewCompare {
		t.Fatalf("two marked runs: mode = %v, want viewCompare", m.mode)
	}
	if !m.report.HasRegression {
		t.Errorf("100 -> 200 ns/op should be a regression")
	}

	m = press(m, "esc")
	if m.mode != viewList {
		t.Errorf("esc: mode = %v, want viewList", m.mode)
	}
}
