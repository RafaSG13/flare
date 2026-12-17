package sampling_test

import (
	"strings"
	"testing"

	"github.com/RafaSG13/flare/internal/sampling"
)

func TestNext(t *testing.T) {
	tests := []struct {
		name   string
		scores [][]float64
		want   int
	}{
		{"unsampled case first", [][]float64{{1, 0}, {}, {0, 1}}, 1},
		{"noisy case over clean case", [][]float64{{1, 1, 1}, {1, 0, 1}}, 1},
		{"equal noise goes to the thinner case", [][]float64{{1, 0, 1, 0}, {1, 0}}, 1},
		{"ties go to the first", [][]float64{{1, 1}, {1, 1}}, 0},
	}
	for _, tt := range tests {
		if got := sampling.Next(tt.scores); got != tt.want {
			t.Errorf("%s: Next = %d, want %d", tt.name, got, tt.want)
		}
	}
}

// A case that has always scored the same must not be frozen forever: with
// enough samples elsewhere it is picked again.
func TestCleanCaseIsNotFrozen(t *testing.T) {
	clean := []float64{1, 1}
	noisy := []float64{1, 0}
	picked := false
	for range 40 {
		if sampling.Next([][]float64{clean, noisy}) == 0 {
			picked = true
			break
		}
		noisy = append(noisy, float64(len(noisy)%2)) // stays noisy
	}
	if !picked {
		t.Error("the clean case was never sampled again")
	}
}

// Allocation follows the standard deviation: a case with twice the spread ends
// up with about twice the samples.
func TestAllocationFollowsSpread(t *testing.T) {
	// case 0 alternates 0/1 (sd ~0.5); case 1 alternates 0.5/1 (sd ~0.25).
	scores := [][]float64{{0, 1}, {0.5, 1}}
	val := func(c int, n int) float64 {
		if c == 0 {
			return float64(n % 2)
		}
		return 0.5 + 0.5*float64(n%2)
	}
	for range 60 {
		c := sampling.Next(scores)
		scores[c] = append(scores[c], val(c, len(scores[c])))
	}
	ratio := float64(len(scores[0])) / float64(len(scores[1]))
	if ratio < 1.5 || ratio > 2.6 {
		t.Errorf("samples %d vs %d (ratio %.2f), want about 2:1", len(scores[0]), len(scores[1]), ratio)
	}
}

func TestStop(t *testing.T) {
	ids := []string{"a", "b"}
	clean := map[string][]float64{"a": {1, 1, 1}, "b": {1, 1, 1}}
	zero := map[string][]float64{"a": {0, 0, 0}, "b": {0, 0, 0}}
	noisy := map[string][]float64{"a": {1, 0, 1}, "b": {0, 1, 0}}
	flipped := map[string][]float64{"a": {0, 1, 0}, "b": {1, 0, 1}} // same spread as noisy, opposite per-case means

	tests := []struct {
		name string
		stop sampling.Stop
		own  map[string][]float64
		want bool
	}{
		{"no condition never stops", sampling.Stop{}, clean, false},
		{"narrow interval", sampling.Stop{TargetHalfWidth: 0.05}, clean, true},
		{"wide interval", sampling.Stop{TargetHalfWidth: 0.05}, noisy, false},
		{"reference clearly worse", sampling.Stop{Refs: []map[string][]float64{zero}, Margin: 0.03}, clean, true},
		{"reference equal", sampling.Stop{Refs: []map[string][]float64{clean}, Margin: 0.03}, clean, true},
		{"reference unresolved", sampling.Stop{Refs: []map[string][]float64{flipped}, Margin: 0.03}, noisy, false},
		{"every reference must be settled", sampling.Stop{Refs: []map[string][]float64{zero, flipped}, Margin: 0.03}, noisy, false},
		{"one sample per case is not enough", sampling.Stop{TargetHalfWidth: 0.5}, map[string][]float64{"a": {1}, "b": {1}}, false},
	}
	for _, tt := range tests {
		got, why := tt.stop.Met(ids, tt.own)
		if got != tt.want {
			t.Errorf("%s: Met = %v (%s), want %v", tt.name, got, why, tt.want)
		}
		if got && why == "" {
			t.Errorf("%s: stopped without a reason", tt.name)
		}
	}
}

func TestStopWhenTheDifferenceDependsOnTheCases(t *testing.T) {
	ids := []string{"a", "b", "c", "d", "e", "f"}
	own, ref := map[string][]float64{}, map[string][]float64{}
	for _, id := range ids {
		own[id], ref[id] = []float64{1, 1, 1}, []float64{1, 1, 1}
	}
	ref["a"] = []float64{0, 0, 0} // only one case differs
	stop := sampling.Stop{Refs: []map[string][]float64{ref}, Margin: 0.03}
	if ok, why := stop.Met(ids, own); !ok || !strings.Contains(why, "depends on the cases") {
		t.Errorf("Met = %v (%q), want a stop saying more samples cannot settle it", ok, why)
	}
	stop.FixedCases = true
	if ok, why := stop.Met(ids, own); !ok || !strings.Contains(why, "is settled") {
		t.Errorf("fixed cases: Met = %v (%q), want the difference settled", ok, why)
	}
}
