package stats_test

import (
	"math"
	"strings"
	"testing"

	"github.com/RafaSG13/flare/internal/stats"
)

func TestMeanCI(t *testing.T) {
	tests := []struct {
		name         string
		g            stats.Groups
		wantMean     float64
		wantTight    bool // interval is a single point
		wantContains bool // interval lies inside [0, 1] and around the mean
	}{
		{"no variance", stats.Groups{{1, 1, 1}, {1, 1, 1}}, 1, true, true},
		{"noisy", stats.Groups{{1, 0, 1, 0}, {1, 1, 0, 1}}, 0.625, false, true},
	}
	for _, tt := range tests {
		e, err := stats.MeanCI(tt.g, stats.Interval{})
		if err != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}
		if math.Abs(e.Value-tt.wantMean) > 1e-12 {
			t.Errorf("%s: mean %v, want %v", tt.name, e.Value, tt.wantMean)
		}
		if tight := e.Lo == e.Hi; tight != tt.wantTight {
			t.Errorf("%s: interval [%v, %v], tight = %v, want %v", tt.name, e.Lo, e.Hi, tight, tt.wantTight)
		}
		if e.Lo > e.Value || e.Hi < e.Value || e.Lo < 0 || e.Hi > 1 {
			t.Errorf("%s: interval [%v, %v] does not bracket the mean %v inside [0, 1]", tt.name, e.Lo, e.Hi, e.Value)
		}
	}
}

func TestIntervalShrinksWithMoreSamples(t *testing.T) {
	few := stats.Groups{{1, 0, 1}, {0, 1, 1}}
	many := stats.Groups{{1, 0, 1, 1, 0, 1, 1, 0, 1, 1, 0, 1}, {0, 1, 1, 0, 1, 1, 0, 1, 1, 0, 1, 1}}
	a, _ := stats.MeanCI(few, stats.Interval{})
	b, _ := stats.MeanCI(many, stats.Interval{})
	if b.HalfWidth() >= a.HalfWidth() {
		t.Errorf("half-width with 12 samples %v, want below %v with 3", b.HalfWidth(), a.HalfWidth())
	}
}

func TestDeterministic(t *testing.T) {
	g := stats.Groups{{1, 0, 1, 0}, {1, 1, 0, 1}}
	a, _ := stats.MeanCI(g, stats.Interval{})
	b, _ := stats.MeanCI(g, stats.Interval{})
	if a != b {
		t.Errorf("same data gave %+v then %+v", a, b)
	}
}

func TestDiffCIPairedByCase(t *testing.T) {
	// Case 1 is easy and case 2 is hard for both configurations; b is always
	// 0.2 worse. A pairing-aware interval must see the constant gap.
	a := stats.Groups{{1, 1, 1}, {0.5, 0.5, 0.5}}
	b := stats.Groups{{0.8, 0.8, 0.8}, {0.3, 0.3, 0.3}}
	d, err := stats.DiffCI(a, b, stats.Interval{})
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(d.Value-0.2) > 1e-12 || d.Lo < 0.19 || d.Hi > 0.21 {
		t.Errorf("diff %+v, want 0.2 with a tight interval", d)
	}
	if v := stats.Judge(d, stats.DefaultMargin); v != stats.Better {
		t.Errorf("verdict %s, want better", v)
	}
}

func TestErrors(t *testing.T) {
	tests := []struct {
		name string
		a, b stats.Groups
		want string
	}{
		{"one sample per case", stats.Groups{{1, 1}}, stats.Groups{{1, 1, 1}}, "at least 3"},
		{"no cases", nil, nil, "no cases"},
		{"different cases", stats.Groups{{1, 1, 1}}, stats.Groups{{1, 1, 1}, {1, 1, 1}}, "1 cases against 2"},
	}
	for _, tt := range tests {
		_, err := stats.DiffCI(tt.a, tt.b, stats.Interval{})
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: err = %v, want %q", tt.name, err, tt.want)
		}
	}
}

func TestJudge(t *testing.T) {
	tests := []struct {
		name string
		d    stats.Estimate
		want stats.Verdict
	}{
		{"above zero", stats.Estimate{Value: 0.1, Lo: 0.05, Hi: 0.15}, stats.Better},
		{"below zero", stats.Estimate{Value: -0.1, Lo: -0.15, Hi: -0.05}, stats.Worse},
		{"straddles zero", stats.Estimate{Value: 0.05, Lo: -0.05, Hi: 0.15}, stats.Inconclusive},
		{"real but trivial", stats.Estimate{Value: 0.01, Lo: 0.002, Hi: 0.02}, stats.Equivalent},
		{"tight around zero", stats.Estimate{Value: 0, Lo: -0.01, Hi: 0.01}, stats.Equivalent},
	}
	for _, tt := range tests {
		if got := stats.Judge(tt.d, stats.DefaultMargin); got != tt.want {
			t.Errorf("%s: verdict %s, want %s", tt.name, got, tt.want)
		}
	}
}

func TestMoreSamples(t *testing.T) {
	m := stats.DefaultMargin
	iv := stats.Interval{FixedCases: true}
	a := stats.Groups{{1, 0, 1}, {1, 1, 0}}
	b := stats.Groups{{0, 0, 1}, {1, 0, 0}}
	if more, limited := stats.MoreSamples(stats.Estimate{Value: 0.1, Lo: 0.05, Hi: 0.15}, a, b, m, iv); more != 0 || limited {
		t.Errorf("resolved difference: %d more, limited %v, want 0, false", more, limited)
	}
	d, err := stats.DiffCI(a, b, iv)
	if err != nil {
		t.Fatal(err)
	}
	if v := stats.Judge(d, m); v != stats.Inconclusive {
		t.Fatalf("setup: verdict %s, want inconclusive", v)
	}
	more, limited := stats.MoreSamples(d, a, b, m, iv)
	if more < 1 || more > stats.MaxMore || limited {
		t.Errorf("noisy fixed-case difference: %d more, limited %v, want a positive estimate", more, limited)
	}
	// Doubling the samples of the same pattern must need fewer extra ones.
	a2 := stats.Groups{{1, 0, 1, 1, 0, 1}, {1, 1, 0, 1, 1, 0}}
	b2 := stats.Groups{{0, 0, 1, 0, 0, 1}, {1, 0, 0, 1, 0, 0}}
	d2, _ := stats.DiffCI(a2, b2, iv)
	if more2, _ := stats.MoreSamples(d2, a2, b2, m, iv); stats.Judge(d2, m) == stats.Inconclusive && more2 >= more {
		t.Errorf("with 6 samples %d more are estimated, want fewer than the %d estimated with 3", more2, more)
	}
}

// oneCaseFixed has a single case out of six improving, a hack-shaped change.
func oneCaseFixed(improved int) (cand, base stats.Groups) {
	for i := range 6 {
		base = append(base, []float64{1, 1, 1})
		if i < improved {
			base[i] = []float64{0, 0, 0}
		}
		cand = append(cand, []float64{1, 1, 1})
	}
	return cand, base
}

func TestHierarchicalBootstrap(t *testing.T) {
	m := stats.DefaultMargin
	cand, base := oneCaseFixed(1)
	d, err := stats.DiffCI(cand, base, stats.Interval{})
	if err != nil {
		t.Fatal(err)
	}
	if v := stats.Judge(d, m); v != stats.Inconclusive {
		t.Errorf("1 of 6 cases improved: verdict %s (%+v), want inconclusive", v, d)
	}
	if more, limited := stats.MoreSamples(d, cand, base, m, stats.Interval{}); more != 0 || !limited {
		t.Errorf("MoreSamples = %d, %v, want 0, true: more samples cannot settle it", more, limited)
	}
	fixed, err := stats.DiffCI(cand, base, stats.Interval{FixedCases: true})
	if err != nil {
		t.Fatal(err)
	}
	if v := stats.Judge(fixed, m); v != stats.Better {
		t.Errorf("fixed cases: verdict %s (%+v), want better", v, fixed)
	}
	cand, base = oneCaseFixed(4)
	d, _ = stats.DiffCI(cand, base, stats.Interval{})
	if v := stats.Judge(d, m); v != stats.Better {
		t.Errorf("4 of 6 cases improved: verdict %s (%+v), want better", v, d)
	}
}

func TestLevels(t *testing.T) {
	if got := stats.Bonferroni(1); math.Abs(got-0.95) > 1e-12 {
		t.Errorf("Bonferroni(1) = %v, want 0.95", got)
	}
	if got := stats.Bonferroni(5); math.Abs(got-0.99) > 1e-12 {
		t.Errorf("Bonferroni(5) = %v, want 0.99", got)
	}
	g := stats.Groups{{1, 0, 1, 0}, {1, 1, 0, 1}, {0, 0, 1, 0}}
	narrow, _ := stats.MeanCI(g, stats.Interval{})
	wide, _ := stats.MeanCI(g, stats.Interval{Level: 0.99})
	if wide.HalfWidth() <= narrow.HalfWidth() {
		t.Errorf("99%% half-width %v, want above the 95%% one %v", wide.HalfWidth(), narrow.HalfWidth())
	}
	if _, err := stats.MeanCI(g, stats.Interval{Level: 1}); err == nil || !strings.Contains(err.Error(), "outside (0, 1)") {
		t.Errorf("level 1: err = %v, want outside (0, 1)", err)
	}
	if _, err := stats.MeanCI(stats.Groups{{1, 0}}, stats.Interval{}); err == nil {
		t.Error("a case with 2 samples gave an interval, want an error")
	}
}
