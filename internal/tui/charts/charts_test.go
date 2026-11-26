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
		{"full", full, map[string]bool{"delta": true, "distribution": true, "trend": true}},
		{"two runs only", twoRuns, map[string]bool{"delta": true, "distribution": true, "trend": false}},
		{"no runs", noRuns, map[string]bool{"delta": true, "distribution": false, "trend": false}},
		{"no report", noReport, map[string]bool{"delta": false, "distribution": true, "trend": true}},
		{"allocs metric", allocsMetric, map[string]bool{"delta": true, "distribution": true, "trend": true}},
		{"unknown head", noHead, map[string]bool{"delta": true, "distribution": false, "trend": true}},
		{"single samples", singleSample, map[string]bool{"delta": true, "distribution": false, "trend": true}},
		{"no allocs", noAllocs, map[string]bool{"delta": true, "distribution": true, "trend": true}},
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
	want := []string{"delta", "distribution", "trend"}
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

func TestBoxPairs(t *testing.T) {
	d := history()
	got := boxPairs(d)
	if len(got) != 2 || got[0].Name != "A" || got[1].Name != "B" {
		t.Fatalf("got %+v, want pairs A and B", got)
	}
	if got[0].Base.Median != 101 || got[0].Head.Median != 150 {
		t.Errorf("A medians = %v -> %v, want 101 -> 150", got[0].Base.Median, got[0].Head.Median)
	}
	if got[0].Head.N != 3 || got[0].Head.Min != 148 || got[0].Head.Max != 152 {
		t.Errorf("A head = %+v, want 3 samples from 148 to 152", got[0].Head)
	}

	// A benchmark with one sample on either side has no distribution.
	d.Runs[0].Run.Benchmarks[1].Samples = d.Runs[0].Run.Benchmarks[1].Samples[:1]
	if got := boxPairs(d); len(got) != 1 || got[0].Name != "A" {
		t.Errorf("single base sample: got %+v, want only A", got)
	}
	d.BaseID = "missing"
	if got := boxPairs(d); got != nil {
		t.Errorf("unknown base: got %+v, want nil", got)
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

func TestFormatValue(t *testing.T) {
	tests := []struct {
		in   float64
		want string
	}{{0, "0"}, {12.34, "12.3"}, {999, "999"}, {1500, "1.5k"}, {2.5e6, "2.5M"}, {3e9, "3G"}}
	for _, tt := range tests {
		if got := FormatValue(tt.in); got != tt.want {
			t.Errorf("FormatValue(%v) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestLabels(t *testing.T) {
	t.Run("verdict", func(t *testing.T) {
		tests := []struct {
			v    compare.Verdict
			want string
		}{
			{compare.Regression, "✗ worse"},
			{compare.Improvement, "✓ better"},
			{compare.Noise, "· same"},
			{compare.OnlyInBase, "only in base"},
			{compare.OnlyInHead, "only in head"},
		}
		for _, tt := range tests {
			if got := VerdictLabel(tt.v); got != tt.want {
				t.Errorf("VerdictLabel(%v) = %q, want %q", tt.v, got, tt.want)
			}
		}
	})
	t.Run("trend", func(t *testing.T) {
		th := theme.Default()
		tests := []struct {
			tr     compare.Trend
			points int
			want   string
			color  any
		}{
			{compare.TrendRegressing, 5, "✗ worsening", th.Bad},
			{compare.TrendImproving, 5, "✓ improving", th.Good},
			{compare.TrendNone, 5, "· stable", th.Muted},
			{compare.TrendRegressing, 2, "? few runs", th.Muted},
		}
		for _, tt := range tests {
			if got := TrendLabel(tt.tr, tt.points); got != tt.want {
				t.Errorf("TrendLabel(%v, %d) = %q, want %q", tt.tr, tt.points, got, tt.want)
			}
			if got := TrendColor(th, tt.tr, tt.points); got != tt.color {
				t.Errorf("TrendColor(%v, %d) = %v, want %v", tt.tr, tt.points, got, tt.color)
			}
		}
	})
	t.Run("display name", func(t *testing.T) {
		tests := map[string]string{
			"Benchmark":         "Benchmark",
			"BenchmarkScan/100": "Scan/100",
			"Put":               "Put",
		}
		for in, want := range tests {
			if got := DisplayName(in); got != want {
				t.Errorf("DisplayName(%q) = %q, want %q", in, got, want)
			}
		}
	})
	t.Run("point", func(t *testing.T) {
		date := time.Date(2026, 3, 4, 0, 0, 0, 0, time.UTC)
		tests := []struct {
			p    compare.Point
			want string
		}{
			{compare.Point{Label: "main", Commit: "abcdef0123", Date: date}, "main"},
			{compare.Point{Commit: "abcdef0123", Date: date}, "abcdef0"},
			{compare.Point{Date: date}, "03-04"},
		}
		for _, tt := range tests {
			if got := PointLabel(tt.p); got != tt.want {
				t.Errorf("PointLabel(%+v) = %q, want %q", tt.p, got, tt.want)
			}
		}
	})
}
