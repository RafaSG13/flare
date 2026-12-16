package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/RafaSG13/flare/internal/skillset"
)

// skillsMaxDepth bounds the directory walk: skills live at <dir>/<name>/SKILL.md,
// sometimes one or two levels deeper in plugin layouts.
const skillsMaxDepth = 4

func runSkills(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("skills", flag.ContinueOnError)
	fs.SetOutput(stderr)
	asJSON := fs.Bool("json", false, "print the analysis as JSON")
	if err := fs.Parse(args); err != nil {
		return ExitError
	}
	if fs.NArg() == 0 {
		fmt.Fprintln(stderr, "flare: skills: want at least 1 skills directory or trace file")
		return ExitError
	}
	var skills []skillset.Skill
	for _, p := range fs.Args() {
		info, err := os.Stat(p)
		if err != nil {
			fmt.Fprintf(stderr, "flare: skills: %v\n", err)
			return ExitError
		}
		if info.IsDir() {
			skills = append(skills, skillFiles(p, 0, stderr)...)
			continue
		}
		tr, err := loadTrace(p)
		if err != nil {
			fmt.Fprintf(stderr, "flare: skills: %s: %v\n", p, err)
			return ExitError
		}
		if tr.Context == nil {
			fmt.Fprintf(stderr, "flare: skills: %s: the trace has no context (run it through the capture proxy)\n", p)
			return ExitError
		}
		for _, s := range tr.Context.Skills {
			skills = append(skills, skillset.Skill{Name: s.Name, Description: s.Description, Source: p})
		}
	}

	a := skillset.Analyze(skills)
	if *asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(a); err != nil {
			fmt.Fprintf(stderr, "flare: skills: %v\n", err)
			return ExitError
		}
	} else {
		writeSkills(stdout, a)
	}
	if a.Conflicts() {
		return ExitFail
	}
	return ExitOK
}

// skillFiles collects the SKILL.md files under dir, following symbolic links
// (skill directories are often linked in). Files that do not parse are
// reported and skipped.
func skillFiles(dir string, depth int, stderr io.Writer) []skillset.Skill {
	entries, err := os.ReadDir(dir)
	if err != nil {
		fmt.Fprintf(stderr, "flare: skills: %v\n", err)
		return nil
	}
	var out []skillset.Skill
	for _, e := range entries {
		p := filepath.Join(dir, e.Name())
		info, err := os.Stat(p)
		if err != nil {
			continue
		}
		switch {
		case info.IsDir():
			if depth < skillsMaxDepth && e.Name() != ".git" && e.Name() != "node_modules" {
				out = append(out, skillFiles(p, depth+1, stderr)...)
			}
		case e.Name() == "SKILL.md":
			f, err := os.Open(p)
			if err != nil {
				fmt.Fprintf(stderr, "flare: skills: %v\n", err)
				continue
			}
			name, desc, err := skillset.ParseFile(f)
			f.Close()
			if err != nil {
				fmt.Fprintf(stderr, "flare: skills: %s: %v\n", p, err)
				continue
			}
			if name == "" {
				name = filepath.Base(dir)
			}
			out = append(out, skillset.Skill{Name: name, Description: desc, Source: p})
		}
	}
	return out
}

func writeSkills(w io.Writer, a skillset.Analysis) {
	noun := "skills"
	if a.Skills == 1 {
		noun = "skill"
	}
	fmt.Fprintf(w, "%d %s, %s of descriptions\n", a.Skills, noun, fmtBytes(int64(a.DescriptionBytes)))
	if !a.Conflicts() {
		fmt.Fprintln(w, "no duplicated names and no overlapping descriptions")
		return
	}
	if len(a.Duplicates) > 0 {
		fmt.Fprintln(w, "\nduplicated names (one copy shadows the others):")
		for _, d := range a.Duplicates {
			fmt.Fprintf(w, "  %s (%d): %s\n", d.Name, d.Count, strings.Join(d.Sources, ", "))
		}
	}
	if len(a.Overlaps) > 0 {
		fmt.Fprintf(w, "\noverlapping descriptions (Jaccard >= %.2f over content words, at least %d shared):\n", skillset.OverlapMin, skillset.SharedMin)
		for _, o := range a.Overlaps {
			fmt.Fprintf(w, "  %.2f  %s / %s\n        shared: %s\n        only %s: %s\n        only %s: %s\n",
				o.Score, o.A, o.B, strings.Join(o.Shared, ", "), o.A, wordsOrNothing(o.OnlyA), o.B, wordsOrNothing(o.OnlyB))
		}
	}
}

func wordsOrNothing(ws []string) string {
	if len(ws) == 0 {
		return "nothing (the other description covers it)"
	}
	return strings.Join(ws, ", ")
}
