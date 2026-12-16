package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/RafaSG13/flare/internal/metrics"
)

func runMetrics(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("metrics", flag.ContinueOnError)
	fs.SetOutput(stderr)
	asJSON := fs.Bool("json", false, "print a JSON array instead of text")
	if err := fs.Parse(args); err != nil {
		return ExitError
	}
	if fs.NArg() == 0 {
		fmt.Fprintln(stderr, "flare: metrics: want at least 1 trace file")
		return ExitError
	}

	all := make([]metrics.Metrics, 0, fs.NArg())
	for _, path := range fs.Args() {
		tr, err := loadTrace(path)
		if err != nil {
			fmt.Fprintf(stderr, "flare: %v\n", err)
			return ExitError
		}
		all = append(all, metrics.Compute(tr))
	}

	if *asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(all); err != nil {
			fmt.Fprintf(stderr, "flare: metrics: %v\n", err)
			return ExitError
		}
		return ExitOK
	}
	for i, m := range all {
		if i > 0 {
			fmt.Fprintln(stdout)
		}
		renderMetrics(stdout, fs.Arg(i), m)
	}
	return ExitOK
}

// renderMetrics prints the full text report of one run.
func renderMetrics(w io.Writer, name string, m metrics.Metrics) {
	title := name
	if m.CaseID != "" {
		title = m.CaseID
	}
	head := title
	if m.Harness != "" {
		head += " (" + m.Harness + ")"
	}
	if m.DurationMs > 0 {
		head += " " + fmtMs(m.DurationMs)
	}
	fmt.Fprintln(w, head)

	t := m.Tools
	line := fmt.Sprintf("%d calls, %d errors", t.Calls, t.Errors)
	if t.Calls > 0 {
		parts := make([]string, len(t.ByTool))
		for i, s := range t.ByTool {
			parts[i] = fmt.Sprintf("%s %d", s.Name, s.Calls)
			if s.Errors > 0 {
				parts[i] += fmt.Sprintf(" (%d failed)", s.Errors)
			}
		}
		line += fmt.Sprintf(" (%.0f%% failed): %s", t.ErrorRate*100, strings.Join(parts, ", "))
	}
	if t.Redundant > 0 {
		line += fmt.Sprintf("; %d repeated an earlier call exactly", t.Redundant)
	}
	fmt.Fprintf(w, "  tools    %s\n", line)
	if len(t.Skills) > 0 {
		fmt.Fprintf(w, "  skills   %s\n", strings.Join(t.Skills, ", "))
	}

	if k := m.Tokens; k != nil {
		fmt.Fprintf(w, "  tokens   %s total: in %s, out %s, cache read %s, cache write %s (%s)\n",
			fmtCount(k.Total), fmtCount(k.Input), fmtCount(k.Output), fmtCount(k.CacheRead), fmtCount(k.CacheWrite), k.Source)
	} else {
		fmt.Fprintln(w, "  tokens   unknown")
	}

	if a := m.API; a != nil {
		fmt.Fprintf(w, "  api      %d requests, %d failed; latency mean %s p95 %s max %s; ttfb mean %s p95 %s\n",
			a.Requests, a.Failed, fmtMs(a.Latency.Mean), fmtMs(a.Latency.P95), fmtMs(a.Latency.Max), fmtMs(a.TTFB.Mean), fmtMs(a.TTFB.P95))
		if o := a.OutputTokens; o != nil {
			fmt.Fprintf(w, "           output per response: mean %.0f, max %d tokens (%d responses)\n", o.Mean, o.Max, o.Responses)
		}
	} else {
		fmt.Fprintln(w, "  api      not captured")
	}

	if c := m.Context; c != nil {
		tok := "unknown"
		if c.Tokens != nil {
			tok = fmtCount(*c.Tokens)
		}
		fmt.Fprintf(w, "  context  %s tokens before the task: system %s, messages %s, %d tools (%s), %d skills advertised (%s)\n",
			tok, fmtBytes(int64(c.SystemBytes)), fmtBytes(int64(c.MessageBytes)), c.Tools, fmtBytes(int64(c.ToolBytes)), len(c.Skills), fmtBytes(int64(c.SkillBytes)))
	}

	s := m.Size
	size := fmt.Sprintf("tools in %s / out %s, answer %d chars", fmtBytes(int64(s.ToolInput)), fmtBytes(int64(s.ToolOutput)), s.AnswerChars)
	if m.API != nil {
		size = fmt.Sprintf("api requests %s / responses %s, ", fmtBytes(s.RequestBytes), fmtBytes(s.ResponseBytes)) + size
	}
	fmt.Fprintf(w, "  size     %s\n", size)
}

// metricsLine is the one-line summary printed after each case by `run`.
func metricsLine(m metrics.Metrics) string {
	parts := []string{fmt.Sprintf("%d tool calls (%d failed)", m.Tools.Calls, m.Tools.Errors)}
	if m.Tokens != nil {
		parts = append(parts, fmt.Sprintf("%s tokens (in %s, out %s)", fmtCount(m.Tokens.Total), fmtCount(m.Tokens.Input), fmtCount(m.Tokens.Output)))
	}
	if m.API != nil {
		parts = append(parts, fmt.Sprintf("API p95 %s", fmtMs(m.API.Latency.P95)))
	}
	if c := m.Context; c != nil && c.Tokens != nil {
		parts = append(parts, fmt.Sprintf("context %s (%d skills)", fmtCount(*c.Tokens), len(c.Skills)))
	}
	return strings.Join(parts, " · ")
}

func fmtMs(ms float64) string {
	if ms < 1000 {
		return fmt.Sprintf("%.0fms", ms)
	}
	return (time.Duration(ms * float64(time.Millisecond))).Round(10 * time.Millisecond).String()
}

func fmtCount(n int64) string {
	switch {
	case n >= 1_000_000:
		return fmt.Sprintf("%.1fM", float64(n)/1e6)
	case n >= 10_000:
		return fmt.Sprintf("%.1fk", float64(n)/1e3)
	}
	return fmt.Sprint(n)
}

func fmtBytes(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}
