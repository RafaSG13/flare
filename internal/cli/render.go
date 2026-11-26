package cli

import (
	"fmt"
	"io"
	"text/tabwriter"

	"github.com/RafaSG13/flare/internal/compare"
)

// writeTable renders rep as an aligned text table, one row per metric. The
// verdict belongs to the whole benchmark, so it is printed only on its first
// row. Metrics whose delta is not valid show n/a.
func writeTable(w io.Writer, rep compare.Report) {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "BENCHMARK\tMETRIC\tBASE\tHEAD\tDELTA\tVERDICT")

	for _, b := range rep.Benchmarks {
		for i, m := range b.Metrics {
			delta := "n/a"
			if m.Valid {
				delta = fmt.Sprintf("%+.1f%%", m.DeltaPct)
			}
			verdict := ""
			if i == 0 {
				verdict = b.Verdict.String()
			}
			fmt.Fprintf(tw, "%s\t%s\t%g\t%g\t%s\t%s\n", b.Name, m.Name, m.Base, m.Head, delta, verdict)
		}
	}

	tw.Flush()
}
