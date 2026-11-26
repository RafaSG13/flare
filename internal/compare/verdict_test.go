package compare

import "testing"

func TestClassify(t *testing.T) {
	tests := []struct {
		name  string
		delta float64
		want  Verdict
	}{
		{"clear regression", 10, Regression},
		{"small increase is noise", 2, Noise},
		{"clear improvement", -10, Improvement},
		{"exactly +threshold is noise", 5, Noise},
		{"exactly -threshold is noise", -5, Noise},
		{"just over threshold", 5.01, Regression},
		{"just under -threshold", -5.01, Improvement},
		{"no change", 0, Noise},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := Classify(tc.delta, 5); got != tc.want {
				t.Errorf("Classify(%v, 5) = %v, want %v", tc.delta, got, tc.want)
			}
		})
	}
}

func TestClassifyUsesGivenThreshold(t *testing.T) {
	if got := Classify(8, 10); got != Noise {
		t.Errorf("Classify(8, 10) = %v, want Noise", got)
	}
	if got := Classify(8, 2); got != Regression {
		t.Errorf("Classify(8, 2) = %v, want Regression", got)
	}
}

func TestOptionsThreshold(t *testing.T) {
	tests := []struct {
		name string
		in   float64
		want float64
	}{
		{"unset uses the default", 0, DefaultThreshold},
		{"negative uses the default", -3, DefaultThreshold},
		{"explicit value is kept", 12.5, 12.5},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := (Options{Threshold: tc.in}).threshold(); got != tc.want {
				t.Errorf("threshold() = %v, want %v", got, tc.want)
			}
		})
	}
}
