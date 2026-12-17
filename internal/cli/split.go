package cli

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"

	"github.com/RafaSG13/flare/internal/experiment"
)

// roleTags are the tags `flare split` owns: it replaces them on every case.
var roleTags = []string{experiment.TagTrain, experiment.TagValidation, experiment.TagTest, "holdout"}

func runSplit(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("split", flag.ContinueOnError)
	fs.SetOutput(stderr)
	seed := fs.Uint64("seed", 1, "seed of the random assignment")
	validation := fs.Float64("validation", 0.25, "fraction of the cases tagged validation")
	test := fs.Float64("test", 0.25, "fraction of the cases tagged test")
	out := fs.String("out", "", "file to write the tagged experiment to; must not exist (required)")
	if err := fs.Parse(args); err != nil {
		return ExitError
	}
	fail := func(format string, a ...any) int {
		fmt.Fprintf(stderr, "flare: split: "+format+"\n", a...)
		return ExitError
	}
	switch {
	case *out == "":
		return fail("-out is required")
	case fs.NArg() != 1:
		return fail("want 1 experiment file")
	}
	src := fs.Arg(0)
	data, err := os.ReadFile(src)
	if err != nil {
		return fail("%v", err)
	}
	exp, err := experiment.Load(bytes.NewReader(data))
	if err != nil {
		return fail("%v", err)
	}
	ids := make([]string, len(exp.Cases))
	for i, c := range exp.Cases {
		ids[i] = c.ID
	}
	roles, err := experiment.Split(ids, *seed, *validation, *test)
	if err != nil {
		return fail("%v", err)
	}

	// Edit the document as raw JSON so that nothing else in it changes.
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(data, &doc); err != nil {
		return fail("%v", err)
	}
	var cases []map[string]json.RawMessage
	if err := json.Unmarshal(doc["cases"], &cases); err != nil {
		return fail("%v", err)
	}
	srcDir, outDir, err := absDirs(src, *out)
	if err != nil {
		return fail("%v", err)
	}
	moveWorkdir := func(m map[string]json.RawMessage) error {
		raw, ok := m["workdir"]
		if !ok || srcDir == outDir {
			return nil
		}
		var wd string
		if err := json.Unmarshal(raw, &wd); err != nil {
			return err
		}
		if wd == "" || filepath.IsAbs(wd) {
			return nil
		}
		rel, err := filepath.Rel(outDir, filepath.Join(srcDir, wd))
		if err != nil {
			return err
		}
		m["workdir"], err = marshalRaw(filepath.ToSlash(rel))
		return err
	}
	if err := moveWorkdir(doc); err != nil {
		return fail("workdir: %v", err)
	}
	for i, c := range cases {
		var tags []string
		if raw, ok := c["tags"]; ok {
			if err := json.Unmarshal(raw, &tags); err != nil {
				return fail("cases[%d].tags: %v", i, err)
			}
		}
		tags = slices.DeleteFunc(tags, func(t string) bool { return slices.Contains(roleTags, t) })
		tags = append(tags, roles[exp.Cases[i].ID])
		if c["tags"], err = marshalRaw(tags); err != nil {
			return fail("%v", err)
		}
		if err := moveWorkdir(c); err != nil {
			return fail("cases[%d].workdir: %v", i, err)
		}
	}
	if doc["cases"], err = marshalRaw(cases); err != nil {
		return fail("%v", err)
	}

	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(doc); err != nil {
		return fail("%v", err)
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return fail("%v", err)
	}
	f, err := os.OpenFile(*out, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return fail("%v", err)
	}
	if _, err := f.Write(buf.Bytes()); err != nil {
		f.Close()
		return fail("%v", err)
	}
	if err := f.Close(); err != nil {
		return fail("%v", err)
	}

	n := map[string]int{}
	for _, role := range roles {
		n[role]++
	}
	fmt.Fprintf(stdout, "split: %d train, %d validation, %d test (seed %d) -> %s\n", n[experiment.TagTrain], n[experiment.TagValidation], n[experiment.TagTest], *seed, *out)
	return ExitOK
}

// absDirs returns the absolute directories of two file paths.
func absDirs(a, b string) (string, string, error) {
	da, err := filepath.Abs(filepath.Dir(a))
	if err != nil {
		return "", "", err
	}
	db, err := filepath.Abs(filepath.Dir(b))
	if err != nil {
		return "", "", err
	}
	return da, db, nil
}

// marshalRaw encodes v without escaping <, > and &: prompts stay readable.
func marshalRaw(v any) (json.RawMessage, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSpace(buf.Bytes()), nil
}
