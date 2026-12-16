package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/RafaSG13/flare/internal/report"
	"github.com/RafaSG13/flare/internal/stats"
)

// journalEntry is one line of the -journal file: what was tried and what the
// data said, kept whether the candidate was adopted or not.
type journalEntry struct {
	Time           time.Time `json:"time"`
	Experiment     string    `json:"experiment"`
	Baseline       string    `json:"baseline"`
	Candidate      string    `json:"candidate"`
	BaselineLabel  string    `json:"baseline_label"`
	CandidateLabel string    `json:"candidate_label"`
	Note           string    `json:"note,omitempty"`
	Decision       string    `json:"decision"`
	Reason         string    `json:"reason"`
	ScoreDiff      *float64  `json:"score_diff,omitempty"`
	ScoreLo        *float64  `json:"score_lo,omitempty"`
	ScoreHi        *float64  `json:"score_hi,omitempty"`
	TokensDiff     *float64  `json:"tokens_diff,omitempty"`
	MoreSamples    int       `json:"more_samples,omitempty"`
}

func runCompare(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("compare", flag.ContinueOnError)
	fs.SetOutput(stderr)
	format := fs.String("format", "text", "output format: text or json")
	margin := fs.Float64("margin", stats.DefaultMargin, "score difference counted as equivalent")
	journal := fs.String("journal", "", "append the outcome to this JSON Lines file")
	note := fs.String("note", "", "what the candidate changes and why (recorded in the journal)")
	if err := fs.Parse(args); err != nil {
		return ExitError
	}
	if fs.NArg() != 2 {
		fmt.Fprintln(stderr, "flare: compare: want a baseline and a candidate run directory")
		return ExitError
	}
	if *format != "text" && *format != "json" {
		fmt.Fprintf(stderr, "flare: compare: unknown format %q (want text or json)\n", *format)
		return ExitError
	}
	if *margin < 0 {
		fmt.Fprintln(stderr, "flare: compare: -margin must be >= 0")
		return ExitError
	}
	base, err := loadRun(fs.Arg(0))
	if err != nil {
		fmt.Fprintf(stderr, "flare: %v\n", err)
		return ExitError
	}
	cand, err := loadRun(fs.Arg(1))
	if err != nil {
		fmt.Fprintf(stderr, "flare: %v\n", err)
		return ExitError
	}
	d, err := report.Diff(base, cand, *margin)
	if err != nil {
		fmt.Fprintf(stderr, "flare: %v\n", err)
		return ExitError
	}

	if *format == "json" {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		err = enc.Encode(d)
	} else {
		err = d.WriteText(stdout)
	}
	if err != nil {
		fmt.Fprintf(stderr, "flare: compare: %v\n", err)
		return ExitError
	}
	if *journal != "" {
		e := journalEntry{
			Time: time.Now().UTC(), Experiment: d.Experiment, Baseline: fs.Arg(0), Candidate: fs.Arg(1),
			BaselineLabel: d.Baseline.Label, CandidateLabel: d.Candidate.Label, Note: *note,
			Decision: d.Decision, Reason: d.Reason, ScoreDiff: d.Score.Diff, ScoreLo: d.Score.Lo, ScoreHi: d.Score.Hi,
			MoreSamples: d.MoreSamples,
		}
		if d.Tokens != nil {
			e.TokensDiff = d.Tokens.Diff
		}
		if err := appendJSONLine(*journal, e); err != nil {
			fmt.Fprintf(stderr, "flare: compare: journal: %v\n", err)
			return ExitError
		}
	}
	switch d.Decision {
	case report.Adopt:
		return ExitOK
	case report.Reject:
		return ExitFail
	}
	return ExitInconclusive
}

func appendJSONLine(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	if err := json.NewEncoder(f).Encode(v); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
