package report

import (
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
	"time"
)

// WriteText renders r as aligned plain text.
func (r Report) WriteText(w io.Writer) error {
	var sb strings.Builder
	fmt.Fprintf(&sb, "Experiment %s: %d %s, %d %s\n", r.Experiment, len(r.Configs), plural(len(r.Configs), "configuration", "configurations"), len(r.Cases), plural(len(r.Cases), "case", "cases"))
	for _, wn := range r.Warnings {
		fmt.Fprintf(&sb, "warning: %s\n", wn)
	}

	sb.WriteString("\nRanking (best first: score, then pass rate, fewer errors, tokens, time)\n")
	tw := tabwriter.NewWriter(&sb, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "  #\tconfiguration\tscore\tpassed\terrors\ttool calls\ttool fail\ttokens\tout tokens\ttime\tAPI p95\tAPI share")
	for _, s := range r.Configs {
		fmt.Fprintf(tw, "  %d\t%s\t%.2f\t%d/%d\t%d\t%.1f\t%.0f%%\t%s\t%s\t%s\t%s\t%s\n", s.Rank, s.Label, s.Score, s.Passed, s.Samples, s.Errors,
			s.ToolCalls, s.ToolErrorRate*100, num(s.Tokens), num(s.OutputTokens), dur(s.DurationMs), dur(s.APIP95Ms), pct(s.APIShare))
	}
	tw.Flush()

	sb.WriteString("\nCases (mean score, passed/samples; E = errors)\n")
	tw = tabwriter.NewWriter(&sb, 0, 0, 2, ' ', 0)
	head := "  case"
	for _, s := range r.Configs {
		head += "\t" + s.Label
	}
	fmt.Fprintln(tw, head)
	for _, row := range r.Matrix {
		line := "  " + row.Case
		for _, c := range row.Cells {
			line += "\t" + cell(c)
		}
		fmt.Fprintln(tw, line)
	}
	tw.Flush()

	sb.WriteString("\nWhat to optimize\n")
	if len(r.Findings) == 0 {
		sb.WriteString("  nothing stands out: every sample passed and no threshold was crossed\n")
	}
	for _, f := range r.Findings {
		fmt.Fprintf(&sb, "  [%s] %s\n", f.Severity, findingText(f))
	}
	_, err := io.WriteString(w, sb.String())
	return err
}

// WriteMarkdown renders r as Markdown, for issues and pull request comments.
func (r Report) WriteMarkdown(w io.Writer) error {
	var sb strings.Builder
	fmt.Fprintf(&sb, "# Flare report: %s\n\n%d %s, %d %s.\n", r.Experiment, len(r.Configs), plural(len(r.Configs), "configuration", "configurations"), len(r.Cases), plural(len(r.Cases), "case", "cases"))
	for _, wn := range r.Warnings {
		fmt.Fprintf(&sb, "\n> warning: %s\n", wn)
	}

	sb.WriteString("\n## Ranking\n\n| # | configuration | score | passed | errors | tool calls | tool fail | tokens | out tokens | time | API p95 | API share |\n|---|---|---|---|---|---|---|---|---|---|---|---|\n")
	for _, s := range r.Configs {
		fmt.Fprintf(&sb, "| %d | %s | %.2f | %d/%d | %d | %.1f | %.0f%% | %s | %s | %s | %s | %s |\n", s.Rank, s.Label, s.Score, s.Passed, s.Samples, s.Errors,
			s.ToolCalls, s.ToolErrorRate*100, num(s.Tokens), num(s.OutputTokens), dur(s.DurationMs), dur(s.APIP95Ms), pct(s.APIShare))
	}

	sb.WriteString("\n## Cases (mean score, passed/samples)\n\n| case |")
	for _, s := range r.Configs {
		sb.WriteString(" " + s.Label + " |")
	}
	sb.WriteString("\n|---|" + strings.Repeat("---|", len(r.Configs)) + "\n")
	for _, row := range r.Matrix {
		fmt.Fprintf(&sb, "| %s |", row.Case)
		for _, c := range row.Cells {
			sb.WriteString(" " + cell(c) + " |")
		}
		sb.WriteString("\n")
	}

	sb.WriteString("\n## What to optimize\n\n")
	if len(r.Findings) == 0 {
		sb.WriteString("Nothing stands out: every sample passed and no threshold was crossed.\n")
	}
	for _, f := range r.Findings {
		fmt.Fprintf(&sb, "- **%s** %s\n", f.Severity, findingText(f))
	}
	_, err := io.WriteString(w, sb.String())
	return err
}

func findingText(f Finding) string {
	var scope []string
	if f.Config != "" {
		scope = append(scope, f.Config)
	}
	if f.Case != "" {
		scope = append(scope, "case "+f.Case)
	}
	if len(scope) == 0 {
		return f.Message
	}
	return strings.Join(scope, ", ") + ": " + f.Message
}

func cell(c Cell) string {
	s := fmt.Sprintf("%.2f (%d/%d)", c.Score, c.Passed, c.Samples)
	if c.Errors > 0 {
		s += fmt.Sprintf(" %dE", c.Errors)
	}
	return s
}

func num(f *float64) string {
	if f == nil {
		return "-"
	}
	return count(*f)
}

func pct(f *float64) string {
	if f == nil {
		return "-"
	}
	return fmt.Sprintf("%.0f%%", *f*100)
}

func dur(ms *float64) string {
	if ms == nil {
		return "-"
	}
	if *ms < 1000 {
		return fmt.Sprintf("%.0fms", *ms)
	}
	return time.Duration(*ms * float64(time.Millisecond)).Round(100 * time.Millisecond).String()
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}
