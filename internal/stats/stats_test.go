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
		e, err := stats.MeanCI(tt.g)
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
	a, _ := stats.MeanCI(few)
	b, _ := stats.MeanCI(many)
	if b.HalfWidth() >= a.HalfWidth() {
		t.Errorf("half-width with 12 samples %v, want below %v with 3", b.HalfWidth(), a.HalfWidth())
	}
}

func TestDeterministic(t *testing.T) {
	g := stats.Groups{{1, 0, 1, 0}, {1, 1, 0, 1}}
	a, _ := stats.MeanCI(g)
	b, _ := stats.MeanCI(g)
	if a != b {
		t.Errorf("same data gave %+v then %+v", a, b)
	}
}

func TestDiffCIPairedByCase(t *testing.T) {
	// Case 1 is easy and case 2 is hard for both configurations; b is always
	// 0.2 worse. A pairing-aware interval must see the constant gap.
	a := stats.Groups{{1, 1, 1}, {0.5, 0.5, 0.5}}
	b := stats.Groups{{0.8, 0.8, 0.8}, {0.3, 0.3, 0.3}}
	d, err := stats.DiffCI(a, b)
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
		{"one sample per case", stats.Groups{{1}}, stats.Groups{{1, 1}}, "at least 2"},
		{"no cases", nil, nil, "no cases"},
		{"different cases", stats.Groups{{1, 1}}, stats.Groups{{1, 1}, {1, 1}}, "1 cases against 2"},
	}
	for _, tt := range tests {
		_, err := stats.DiffCI(tt.a, tt.b)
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
	if got := stats.MoreSamples(stats.Estimate{Value: 0.1, Lo: 0.05, Hi: 0.15}, m, 3); got != 0 {
		t.Errorf("resolved difference needs %d more, want 0", got)
	}
	// half-width 0.1 around 0.05: separating needs (0.1/0.05)^2 = 4x the samples.
	if got := stats.MoreSamples(stats.Estimate{Value: 0.05, Lo: -0.05, Hi: 0.15}, m, 3); got != 9 {
		t.Errorf("got %d more per case, want 9 (4x of 3 samples)", got)
	}
	if got := stats.MoreSamples(stats.Estimate{Value: 0.04, Lo: -0.5, Hi: 0.58}, m, 10); got != stats.MaxMore {
		t.Errorf("got %d, want the cap %d", got, stats.MaxMore)
	}
}
