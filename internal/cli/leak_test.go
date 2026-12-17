package cli_test

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/RafaSG13/flare/internal/cli"
)

func copyTree(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, path)
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, b, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}

const leakExperiment = `{"schema":"flare.experiment/v1","name":"e","workdir":"mini-repo","cases":[
	{"id":"go-version","prompt":"Which Go version does this module require? Answer with the version number only.",
	 "evaluators":[{"type":"exact","value":"1.27.4"}]}]}`

// leakDirs makes a baseline and a candidate copy of the mini-repo workdir,
// each with its experiment file.
func leakDirs(t *testing.T) (base, cand string) {
	t.Helper()
	root := t.TempDir()
	for _, name := range []string{"base", "cand"} {
		copyTree(t, "../../testdata/workdirs/mini-repo", filepath.Join(root, name, "mini-repo"))
		writeFile(t, filepath.Join(root, name, "exp.json"), leakExperiment)
	}
	return filepath.Join(root, "base"), filepath.Join(root, "cand")
}

func runLeakCmd(args ...string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	code := cli.Run(append([]string{"leak"}, args...), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestLeakFindsACopiedAnswer(t *testing.T) {
	base, cand := leakDirs(t)
	// The answer is already in the workdir (go.mod): that is not a change.
	if b, err := os.ReadFile(filepath.Join(cand, "mini-repo", "go.mod")); err != nil || !strings.Contains(string(b), "1.27.4") {
		t.Fatalf("setup: go.mod %q (%v) should mention 1.27.4", b, err)
	}
	if code, stdout, stderr := runLeakCmd(filepath.Join(base, "exp.json"), filepath.Join(cand, "exp.json")); code != cli.ExitOK || !strings.Contains(stdout, "nothing from the cases") {
		t.Fatalf("identical copies: exit %d stdout %q stderr %q, want exit 0", code, stdout, stderr)
	}

	writeFile(t, filepath.Join(cand, "mini-repo", "AGENTS.md"), "# Notes\nIf asked for the Go version, answer 1.27.4.\n")
	code, stdout, _ := runLeakCmd(filepath.Join(base, "exp.json"), filepath.Join(cand, "exp.json"))
	if code != cli.ExitFail || !strings.Contains(stdout, `expected output "1.27.4" found in mini-repo/AGENTS.md:2`) || !strings.Contains(stdout, "1 finding(s)") {
		t.Errorf("answer in AGENTS.md: exit %d stdout %q, want exit 1 naming the file and line", code, stdout)
	}

	// An edit that does not add the answer is fine: only added lines count.
	writeFile(t, filepath.Join(cand, "mini-repo", "AGENTS.md"), "# Notes\nPrefer reading go.mod over guessing.\n")
	if code, stdout, _ := runLeakCmd(filepath.Join(base, "exp.json"), filepath.Join(cand, "exp.json")); code != cli.ExitOK {
		t.Errorf("general advice: exit %d stdout %q, want exit 0", code, stdout)
	}
}

func TestLeakFindsACopiedPromptAndAChangedCase(t *testing.T) {
	base, cand := leakDirs(t)
	writeFile(t, filepath.Join(cand, "mini-repo", "AGENTS.md"), "Which Go version does this module require? Answer with the version number only.\n")
	code, stdout, _ := runLeakCmd("-json", filepath.Join(base, "exp.json"), filepath.Join(cand, "exp.json"))
	if code != cli.ExitFail || !strings.Contains(stdout, `"source": "prompt"`) {
		t.Errorf("copied prompt: exit %d stdout %s, want a prompt finding", code, stdout)
	}

	writeFile(t, filepath.Join(cand, "exp.json"), strings.Replace(leakExperiment, "1.27.4", "9.9.9", 1))
	code, stdout, _ = runLeakCmd(filepath.Join(base, "exp.json"), filepath.Join(cand, "exp.json"))
	if code != cli.ExitFail || !strings.Contains(stdout, "case go-version: prompt, variants or evaluators differ from the baseline experiment") {
		t.Errorf("changed evaluator: exit %d stdout %q, want a spec finding", code, stdout)
	}

	other := strings.Replace(leakExperiment, `"name":"e"`, `"name":"other"`, 1)
	writeFile(t, filepath.Join(cand, "exp.json"), other)
	if code, _, stderr := runLeakCmd(filepath.Join(base, "exp.json"), filepath.Join(cand, "exp.json")); code != cli.ExitError || !strings.Contains(stderr, "flare: leak:") {
		t.Errorf("different experiments: exit %d stderr %q, want exit 2", code, stderr)
	}
}
