package charts

import (
	"fmt"
	"reflect"
	"testing"
	"time"

	"charm.land/lipgloss/v2"

	"github.com/RafaSG13/flare/internal/compare"
	"github.com/RafaSG13/flare/internal/model"
	"github.com/RafaSG13/flare/internal/tui/theme"
)

// bench builds a benchmark with one sample per ns/op value; allocs, when
// positive, is added to every sample.
func bench(name string, allocs float64, ns ...float64) model.Benchmark {
	b := model.Benchmark{Name: name}
	for _, v := range ns {
		ms := []model.Metric{{Name: model.MetricNsPerOp, Value: v}}
		if allocs > 0 {
			ms = append(ms, model.Metric{Name: model.MetricAllocsPerOp, Value: allocs})
		}
		b.Samples = append(b.Samples, model.Sample{Iterations: 1, Metrics: ms})
	}
	return b
}

// run builds a stored run dated day days after a fixed origin.
func run(id string, day int, bs ...model.Benchmark) Run {
	return Run{ID: id, Run: model.Run{
		Schema:     model.SchemaV1,
		Meta:       model.Meta{Date: time.Date(2026, 1, 1+day, 0, 0, 0, 0, time.UTC), Commit: fmt.Sprintf("c%d", day)},
		Benchmarks: bs,
	}}
}

// history returns three runs with two benchmarks that get slower (A) and
// faster (B), and a Data comparing the first with the last.
func history() Data {
	runs := []Run{
		run("r1", 0, bench("A", 2, 100, 102), bench("B", 4, 200, 210)),
		run("r2", 1, bench("A", 2, 120, 118), bench("B", 4, 180, 190)),
		run("r3", 2, bench("A", 2, 150, 148, 152), bench("B", 4, 100, 104, 96)),
	}
	return Data{
		Report: compare.Compare(runs[0].Run, runs[2].Run, compare.Options{}),
		BaseID: "r1", HeadID: "r3", Runs: runs, Metric: model.MetricNsPerOp,
	}
}

func TestApplicable(t *testing.T) {
	full := history()
	twoRuns := history()
	twoRuns.Runs = twoRuns.Runs[:2]
	twoRuns.HeadID = "r2"
	noRuns := history()
	noRuns.Runs = nil
	noReport := history()
	noReport.Report = compare.Report{}
	allocsMetric := history()
	allocsMetric.Metric = model.MetricAllocsPerOp
	noHead := history()
	noHead.HeadID = "missing"
	singleSample := history()
	for i := range singleSample.Runs {
		for j := range singleSample.Runs[i].Run.Benchmarks {
			b := &singleSample.Runs[i].Run.Benchmarks[j]
			b.Samples = b.Samples[:1]
		}
	}
	noAllocs := history()
	for i := range noAllocs.Runs {
		noAllocs.Runs[i] = run(noAllocs.Runs[i].ID, i, bench("A", 0, 1, 2), bench("B", 0, 1, 2))
	}

	tests := []struct {
		name string
		data Data
		want map[string]bool
	}{
		{"full", full, map[string]bool{"bars": true, "delta": true, "trend": true, "heatmap": true, "distribution": true, "scatter": true, "sparklines": true}},
		{"two runs only", twoRuns, map[string]bool{"bars": true, "delta": true, "trend": false, "heatmap": false, "distribution": true, "scatter": true, "sparklines": true}},
		{"no runs", noRuns, map[string]bool{"bars": true, "delta": true, "trend": false, "heatmap": false, "distribution": false, "scatter": false, "sparklines": false}},
		{"no report", noReport, map[string]bool{"bars": false, "delta": false, "trend": true, "heatmap": true, "distribution": true, "scatter": true, "sparklines": true}},
		{"allocs metric", allocsMetric, map[string]bool{"bars": true, "delta": true, "trend": true, "heatmap": true, "distribution": true, "scatter": true, "sparklines": true}},
		{"unknown head", noHead, map[string]bool{"bars": true, "delta": true, "trend": true, "heatmap": true, "distribution": false, "scatter": false, "sparklines": true}},
		{"single samples", singleSample, map[string]bool{"bars": true, "delta": true, "trend": true, "heatmap": true, "distribution": false, "scatter": true, "sparklines": true}},
		{"no allocs", noAllocs, map[string]bool{"bars": true, "delta": true, "trend": true, "heatmap": true, "distribution": true, "scatter": false, "sparklines": true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, c := range All() {
				want, ok := tt.want[c.Name()]
				if !ok {
					t.Fatalf("no expectation for chart %q", c.Name())
				}
				if got := c.Applicable(tt.data); got != want {
					t.Errorf("%s.Applicable = %v, want %v", c.Name(), got, want)
				}
			}
		})
	}
}

func TestRegistryNames(t *testing.T) {
	var got []string
	for _, c := range All() {
		got = append(got, c.Name())
	}
	want := []string{"bars", "delta", "trend", "heatmap", "distribution", "scatter", "sparklines"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestRender(t *testing.T) {
	// Every chart, at several sizes, must stay within w x h and say
	// something. Tiny sizes exercise the "too small" fallback.
	sizes := [][2]int{{80, 24}, {40, 10}, {24, 6}, {12, 2}, {5, 1}, {1, 1}}
	for _, c := range All() {
		for _, sz := range sizes {
			w, h := sz[0], sz[1]
			t.Run(fmt.Sprintf("%s/%dx%d", c.Name(), w, h), func(t *testing.T) {
				out := c.Render(history(), w, h, theme.Default())
				if out == "" {
					t.Fatalf("Render returned empty output")
				}
				if got := lipgloss.Width(out); got > w {
					t.Errorf("width = %d, want <= %d\n%s", got, w, out)
				}
				if got := lipgloss.Height(out); got > h {
					t.Errorf("height = %d, want <= %d\n%s", got, h, out)
				}
			})
		}
	}
}

func TestRenderNotApplicableData(t *testing.T) {
	// Rendering data a chart cannot draw must degrade to a message, not panic.
	for _, c := range All() {
		out := c.Render(Data{}, 40, 10, theme.Light())
		if out == "" || lipgloss.Height(out) != 1 {
			t.Errorf("%s: got %q, want a one-line message", c.Name(), out)
		}
	}
}

func TestFor(t *testing.T) {
	if got := len(For(Data{})); got != 0 {
		t.Errorf("For(empty) returned %d charts, want 0", got)
	}
	if got := len(For(history())); got != len(All()) {
		t.Errorf("For(history) returned %d charts, want %d", got, len(All()))
	}
}

func TestMetrics(t *testing.T) {
	d := history()
	got := Metrics(d)
	want := []string{model.MetricNsPerOp, model.MetricAllocsPerOp}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}

	// Extra metrics are sorted after ns/op, wherever they come from.
	d = Data{Runs: []Run{run("x", 0, model.Benchmark{Name: "A", Samples: []model.Sample{{Metrics: []model.Metric{
		{Name: "zeta", Value: 1}, {Name: model.MetricBytesPerOp, Value: 1}, {Name: model.MetricNsPerOp, Value: 1},
	}}}})}}
	got = Metrics(d)
	want = []string{model.MetricNsPerOp, model.MetricBytesPerOp, "zeta"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if got := Metrics(Data{}); len(got) != 0 {
		t.Errorf("Metrics(empty) = %v, want none", got)
	}
}

func TestBarRows(t *testing.T) {
	got := barRows(history())
	if len(got) != 2 {
		t.Fatalf("got %d rows, want 2", len(got))
	}
	a := got[0]
	if a.Name != "A" || a.Base != 101 || a.Head != 150 || a.Verdict != compare.Regression {
		t.Errorf("got %+v, want A 101 -> 150 regression", a)
	}
	if got[1].Verdict != compare.Improvement {
		t.Errorf("B verdict = %v, want improvement", got[1].Verdict)
	}
}

func TestDeltaRows(t *testing.T) {
	got := deltaRows(history())
	if len(got) != 2 || got[0].Name != "A" || got[1].Name != "B" {
		t.Fatalf("got %+v, want A (worst) then B", got)
	}
	if got[0].Pct <= 0 || got[1].Pct >= 0 {
		t.Errorf("got %.1f and %.1f, want positive then negative", got[0].Pct, got[1].Pct)
	}
}

func TestTrendPoints(t *testing.T) {
	tests := []struct {
		name      string
		focus     string
		wantName  string
		wantCount int
	}{
		{"explicit focus", "B", "B", 3},
		{"first of report", "", "A", 3},
		{"unknown focus", "Z", "Z", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := history()
			d.Focus = tt.focus
			name, pts := trendPoints(d)
			if name != tt.wantName || len(pts) != tt.wantCount {
				t.Errorf("got %q with %d points, want %q with %d", name, len(pts), tt.wantName, tt.wantCount)
			}
		})
	}
	d := history()
	d.Report = compare.Report{}
	if name, _ := trendPoints(d); name != "A" {
		t.Errorf("without report got focus %q, want A (first of head run)", name)
	}
	if name, pts := trendPoints(Data{}); name != "" || pts != nil {
		t.Errorf("empty data got %q, %v, want nothing", name, pts)
	}
}

func TestHeatGrid(t *testing.T) {
	names, grid := heatGrid(history())
	if !reflect.DeepEqual(names, []string{"A", "B"}) {
		t.Fatalf("got names %v, want [A B]", names)
	}
	if len(grid[0]) != 3 {
		t.Fatalf("got %d columns, want 3", len(grid[0]))
	}
	if c := grid[0][0]; !c.OK || c.Pct != 0 {
		t.Errorf("first column = %+v, want 0%%", c)
	}
	if c := grid[0][2]; !c.OK || c.Pct < 40 {
		t.Errorf("A last = %+v, want about +48%%", c)
	}
	if c := grid[1][2]; !c.OK || c.Pct > -40 {
		t.Errorf("B last = %+v, want about -51%%", c)
	}

	// A benchmark missing from a run leaves a hole; one missing from the
	// first run is ignored.
	d := history()
	d.Runs[1].Run.Benchmarks = d.Runs[1].Run.Benchmarks[:1] // drop B in r2
	d.Runs[2].Run.Benchmarks = append(d.Runs[2].Run.Benchmarks, bench("New", 0, 5))
	names, grid = heatGrid(d)
	if !reflect.DeepEqual(names, []string{"A", "B"}) {
		t.Fatalf("got names %v, want [A B]", names)
	}
	if grid[1][1].OK {
		t.Errorf("B in r2 = %+v, want a hole", grid[1][1])
	}
}

func TestShade(t *testing.T) {
	th := theme.Default()
	tests := []struct {
		name  string
		cell  heatCell
		glyph string
		color any
	}{
		{"missing", heatCell{}, "  ", th.Border},
		{"noise", heatCell{Pct: 2, OK: true}, "░░", th.Muted},
		{"small worse", heatCell{Pct: 10, OK: true}, "▒▒", th.Bad},
		{"medium better", heatCell{Pct: -20, OK: true}, "▓▓", th.Good},
		{"large worse", heatCell{Pct: 80, OK: true}, "██", th.Bad},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g, c := shade(tt.cell, th)
			if g != tt.glyph || c != tt.color {
				t.Errorf("got %q %v, want %q %v", g, c, tt.glyph, tt.color)
			}
		})
	}
}

func TestBoxRows(t *testing.T) {
	d := Data{HeadID: "h", Metric: model.MetricNsPerOp, Runs: []Run{
		run("h", 0, bench("S", 0, 5, 1, 4, 2, 3), bench("One", 0, 7)),
	}}
	got := boxRows(d)
	want := []boxRow{{Name: "S", N: 5, Min: 1, Q1: 2, Median: 3, Q3: 4, Max: 5}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	d.HeadID = "other"
	if got := boxRows(d); got != nil {
		t.Errorf("unknown head: got %+v, want nil", got)
	}
}

func TestQuantile(t *testing.T) {
	tests := []struct {
		name   string
		sorted []float64
		q      float64
		want   float64
	}{
		{"empty", nil, 0.5, 0},
		{"single", []float64{7}, 0.9, 7},
		{"min", []float64{1, 2, 3, 4}, 0, 1},
		{"max", []float64{1, 2, 3, 4}, 1, 4},
		{"median even", []float64{1, 2, 3, 4}, 0.5, 2.5},
		{"q1", []float64{1, 2, 3, 4, 5}, 0.25, 2},
		{"clamped", []float64{1, 2}, 3, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Quantile(tt.sorted, tt.q); got != tt.want {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
	in := []float64{3, 1, 2}
	if got := Median(in); got != 2 || in[0] != 3 {
		t.Errorf("Median = %v (input %v), want 2 and input untouched", got, in)
	}
}

func TestScatterPoints(t *testing.T) {
	d := history()
	d.Runs[2].Run.Benchmarks = append(d.Runs[2].Run.Benchmarks, bench("NoAllocs", 0, 9))
	got := scatterPoints(d)
	want := []scatterPoint{{"A", 150, 2}, {"B", 100, 4}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestSparkline(t *testing.T) {
	tests := []struct {
		name string
		in   []float64
		want string
	}{
		{"empty", nil, ""},
		{"ramp", []float64{1, 2, 3, 4, 5, 6, 7, 8}, "▁▂▃▄▅▆▇█"},
		{"constant", []float64{5, 5, 5}, "▄▄▄"},
		{"single", []float64{9}, "▄"},
		{"descending", []float64{3, 2, 1}, "█▅▁"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Sparkline(tt.in); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSparkRows(t *testing.T) {
	d := history()
	d.Runs = append(d.Runs, run("r4", 3, bench("Only", 0, 1)))
	got := sparkRows(d)
	if len(got) != 2 || got[0].Name != "A" || len(got[0].Values) != 3 {
		t.Fatalf("got %+v, want rows A and B with 3 values (Only skipped)", got)
	}
	if got[0].Values[0] != 101 || got[0].Values[2] != 150 {
		t.Errorf("A values = %v, want chronological medians 101..150", got[0].Values)
	}
}

func TestFormatValue(t *testing.T) {
	tests := []struct {
		in   float64
		want string
	}{{0, "0"}, {12.34, "12.3"}, {999, "999"}, {1500, "1.5k"}, {2.5e6, "2.5M"}, {3e9, "3G"}}
	for _, tt := range tests {
		if got := formatValue(tt.in); got != tt.want {
			t.Errorf("formatValue(%v) = %q, want %q", tt.in, got, tt.want)
		}
	}
}
