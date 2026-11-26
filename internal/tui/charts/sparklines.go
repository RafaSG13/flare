package charts

import (
	"math"
	"strings"
)

// sparkChars are the eight levels of a sparkline, lowest first.
var sparkChars = []rune("▁▂▃▄▅▆▇█")

// Sparkline draws values as a row of block characters scaled between their
// minimum and maximum: index = round((v-min)/(max-min)*7). Constant input
// gives all "▄" and empty input gives "".
func Sparkline(values []float64) string {
	if len(values) == 0 {
		return ""
	}
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, v := range values {
		lo, hi = math.Min(lo, v), math.Max(hi, v)
	}
	var sb strings.Builder
	for _, v := range values {
		idx := 3 // middle level when there is no range
		if hi > lo {
			idx = int(math.Round((v - lo) / (hi - lo) * 7))
		}
		sb.WriteRune(sparkChars[idx])
	}
	return sb.String()
}
