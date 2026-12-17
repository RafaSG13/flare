package cli

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"

	"github.com/RafaSG13/flare/internal/evaluator"
	"github.com/RafaSG13/flare/internal/leak"
)

const (
	leakMaxFile = 1 << 20 // larger files are not text worth scanning
	leakSniff   = 8000    // bytes inspected for a NUL, as git does
)

// leakFinding is one line of the `flare leak` report.
type leakFinding struct {
	Case    string `json:"case"`
	Kind    string `json:"kind"` // "copied" or "spec"
	Source  string `json:"source,omitempty"`
	Text    string `json:"text,omitempty"`
	File    string `json:"file,omitempty"`
	Line    int    `json:"line,omitempty"`
	Message string `json:"message"`
}

func runLeak(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("leak", flag.ContinueOnError)
	fs.SetOutput(stderr)
	asJSON := fs.Bool("json", false, "print the findings as a JSON array")
	if err := fs.Parse(args); err != nil {
		return ExitError
	}
	if fs.NArg() != 2 {
		fmt.Fprintln(stderr, "flare: leak: want a baseline experiment and a candidate experiment")
		return ExitError
	}
	fail := func(err error) int {
		fmt.Fprintf(stderr, "flare: leak: %v\n", err)
		return ExitError
	}
	basePath, candPath := fs.Arg(0), fs.Arg(1)
	base, err := loadExperiment(basePath)
	if err != nil {
		return fail(err)
	}
	cand, err := loadExperiment(candPath)
	if err != nil {
		return fail(err)
	}
	if base.Name != cand.Name {
		return fail(fmt.Errorf("the experiments are different: %q and %q", base.Name, cand.Name))
	}
	if len(base.Cases) != len(cand.Cases) {
		return fail(fmt.Errorf("the experiments have different cases: %d and %d", len(base.Cases), len(cand.Cases)))
	}
	for _, c := range cand.Cases {
		if _, ok := base.Case(c.ID); !ok {
			return fail(fmt.Errorf("case %q is not in the baseline experiment", c.ID))
		}
	}

	var findings []leakFinding
	type pair struct{ base, cand string }
	var pairs []pair
	seenPair := map[pair]bool{}
	var probes []leak.Probe
	seenProbe := map[leak.Probe]bool{}
	addProbe := func(p leak.Probe) {
		if !seenProbe[p] {
			seenProbe[p] = true
			probes = append(probes, p)
		}
	}
	baseDir, candDir := filepath.Dir(basePath), filepath.Dir(candPath)
	for _, c := range cand.Cases {
		b, _ := base.Case(c.ID)
		if b.Fingerprint != c.Fingerprint {
			findings = append(findings, leakFinding{Case: c.ID, Kind: "spec",
				Message: fmt.Sprintf("leak: case %s: prompt, variants or evaluators differ from the baseline experiment", c.ID)})
		}
		if cd := templateDir(candDir, c.Workdir); cd != "" {
			if p := (pair{templateDir(baseDir, b.Workdir), cd}); !seenPair[p] {
				seenPair[p] = true
				pairs = append(pairs, p)
			}
		}
		for _, ev := range c.Evaluators {
			for _, v := range evaluator.Expected(ev) {
				addProbe(leak.Probe{Case: c.ID, Source: leak.SourceExpected, Text: v})
			}
		}
		addProbe(leak.Probe{Case: c.ID, Source: leak.SourcePrompt, Text: c.Prompt})
		for i, v := range c.Variants {
			addProbe(leak.Probe{Case: c.ID, Source: "variant " + strconv.Itoa(i+1), Text: v})
		}
	}

	seenHit := map[string]bool{}
	for _, p := range pairs {
		hits, err := scanChanges(p.base, p.cand, candDir, probes)
		if err != nil {
			return fail(err)
		}
		for _, h := range hits {
			key := fmt.Sprintf("%s\x00%s\x00%s\x00%s\x00%d", h.Case, h.Source, h.Text, h.File, h.Line)
			if seenHit[key] {
				continue
			}
			seenHit[key] = true
			findings = append(findings, leakFinding{Case: h.Case, Kind: "copied", Source: h.Source, Text: h.Text, File: h.File, Line: h.Line,
				Message: fmt.Sprintf("leak: case %s: %s %q found in %s:%d", h.Case, h.Source, shorten(h.Text), h.File, h.Line)})
		}
	}

	if *asJSON {
		if findings == nil {
			findings = []leakFinding{}
		}
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(findings); err != nil {
			return fail(err)
		}
	} else {
		for _, f := range findings {
			fmt.Fprintln(stdout, f.Message)
		}
		if len(findings) == 0 {
			fmt.Fprintln(stdout, "leak: nothing from the cases in the candidate's changes")
		} else {
			fmt.Fprintf(stdout, "leak: %d finding(s): rewrite the change in general terms\n", len(findings))
		}
	}
	if len(findings) > 0 {
		return ExitFail
	}
	return ExitOK
}

// scanChanges looks for probes in the lines that the text files under candDir
// add to the same files under baseDir (a missing base file or directory adds
// every line). File names in the hits are relative to relTo.
func scanChanges(baseDir, candDir, relTo string, probes []leak.Probe) ([]leak.Hit, error) {
	var hits []leak.Hit
	err := filepath.WalkDir(candDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.Type().IsRegular() {
			return nil
		}
		text, ok, err := readText(path)
		if err != nil || !ok {
			return err
		}
		var old string
		if baseDir != "" {
			rel, err := filepath.Rel(candDir, path)
			if err != nil {
				return err
			}
			if b, ok, err := readText(filepath.Join(baseDir, rel)); err != nil {
				return err
			} else if ok {
				old = b
			}
		}
		name, err := filepath.Rel(relTo, path)
		if err != nil {
			name = path
		}
		hits = append(hits, leak.Scan(filepath.ToSlash(name), leak.AddedLines(old, text), probes)...)
		return nil
	})
	return hits, err
}

// readText returns the content of the file at path when it is a text file of
// reasonable size; a missing file is not an error.
func readText(path string) (string, bool, error) {
	info, err := os.Stat(path)
	if os.IsNotExist(err) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	if !info.Mode().IsRegular() || info.Size() > leakMaxFile {
		return "", false, nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", false, err
	}
	if bytes.IndexByte(b[:min(len(b), leakSniff)], 0) >= 0 {
		return "", false, nil
	}
	return string(b), true, nil
}

// shorten cuts s to 80 runes for a message.
func shorten(s string) string {
	if r := []rune(s); len(r) > 80 {
		return string(r[:80]) + "…"
	}
	return s
}
