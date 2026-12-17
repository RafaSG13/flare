package cli

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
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
	Level          float64   `json:"level"`
	Looks          int       `json:"looks"`
	FixedCases     bool      `json:"fixed_cases,omitempty"`
	Guard          bool      `json:"guard,omitempty"`
	Regressed      []string  `json:"regressed,omitempty"`
}

func runCompare(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("compare", flag.ContinueOnError)
	fs.SetOutput(stderr)
	format := fs.String("format", "text", "output format: text or json")
	margin := fs.Float64("margin", stats.DefaultMargin, "score difference counted as equivalent")
	journal := fs.String("journal", "", "append the outcome to this JSON Lines file")
	note := fs.String("note", "", "what the candidate changes and why (recorded in the journal)")
	fixedCases := fs.Bool("fixed-cases", false, "judge on these cases only, for a change aimed at named cases (recorded in the journal)")
	guard := fs.Bool("guard", false, "validation mode: adopt when the score is not lower and no case regressed; tokens are ignored")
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
	// Every comparison of an experiment recorded in the journal is another
	// look at the same data: the level rises so that the chance of any false
	// adopt stays near 5% (Bonferroni).
	looks := 1
	if *journal != "" {
		prior, err := journalLooks(*journal, base.Manifest.Experiment)
		if err != nil {
			fmt.Fprintf(stderr, "flare: compare: %v\n", err)
			return ExitError
		}
		looks = prior + 1
	}
	d, err := report.Diff(base, cand, report.DiffOptions{
		Margin:   *margin,
		Interval: stats.Interval{Level: stats.Bonferroni(looks), FixedCases: *fixedCases},
		Guard:    *guard,
	})
	if err != nil {
		fmt.Fprintf(stderr, "flare: %v\n", err)
		return ExitError
	}
	d.Looks = looks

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
			MoreSamples: d.MoreSamples, Level: d.Level, Looks: looks, FixedCases: d.FixedCases, Guard: d.Guard, Regressed: d.Regressed,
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

// journalLooks counts the entries of the journal at path that belong to
// experiment. A missing journal has none.
func journalLooks(path, experiment string) (int, error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 1<<20)
	n := 0
	for line := 1; sc.Scan(); line++ {
		var e struct {
			Experiment string `json:"experiment"`
		}
		if err := json.Unmarshal(sc.Bytes(), &e); err != nil {
			return 0, fmt.Errorf("journal %s line %d: %v", path, line, err)
		}
		if e.Experiment == experiment {
			n++
		}
	}
	if err := sc.Err(); err != nil {
		return 0, fmt.Errorf("journal %s: %v", path, err)
	}
	return n, nil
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
