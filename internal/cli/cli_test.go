package cli_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/RafaSG13/flare/internal/cli"
)

const (
	repoQA   = "../../testdata/experiment/repo-qa.json"
	invalid  = "../../testdata/experiment/invalid.json"
	passFile = "../../testdata/trace/go-version-pass.json"
	failFile = "../../testdata/trace/go-version-fail.json"
)

func TestRun(t *testing.T) {
	tests := []struct {
		name       string
		args       []string
		wantCode   int
		wantStdout string // prefix
		wantStderr string // substring
	}{
		{"no args", nil, cli.ExitError, "", "usage: flare"},
		{"help", []string{"help"}, cli.ExitOK, "usage: flare", ""},
		{"--help", []string{"--help"}, cli.ExitOK, "usage: flare", ""},
		{"unknown command", []string{"nope"}, cli.ExitError, "", `flare: unknown command "nope"`},
		{"validate ok", []string{"validate", repoQA}, cli.ExitOK, `ok: experiment "repo-qa": 2 cases, 8 evaluators`, ""},
		{"validate invalid", []string{"validate", invalid}, cli.ExitError, "", "duplicate id"},
		{"validate no file arg", []string{"validate"}, cli.ExitError, "", "flare: validate: want 1 experiment file"},
		{"validate missing file", []string{"validate", "nope.json"}, cli.ExitError, "", "flare: open nope.json"},
		{"evaluate pass", []string{"evaluate", "-trace", passFile, repoQA}, cli.ExitOK, "case go-version: PASS (4/4 passed, score 1.00)", ""},
		{"evaluate fail", []string{"evaluate", "-trace", failFile, repoQA}, cli.ExitFail, "case go-version: FAIL (1/4 passed, score 0.25)", ""},
		{"evaluate -case override", []string{"evaluate", "-case", "has-license", "-trace", passFile, repoQA}, cli.ExitFail, "case has-license: FAIL", ""},
		{"evaluate missing case", []string{"evaluate", "-case", "missing", "-trace", passFile, repoQA}, cli.ExitError, "", `has no case "missing"`},
		{"evaluate no -trace", []string{"evaluate", repoQA}, cli.ExitError, "", "flare: evaluate: -trace is required"},
		{"evaluate no experiment", []string{"evaluate", "-trace", passFile}, cli.ExitError, "", "flare: evaluate: want 1 experiment file"},
		{"evaluate bad experiment", []string{"evaluate", "-trace", passFile, invalid}, cli.ExitError, "", "experiment:"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := cli.Run(tt.args, &stdout, &stderr)
			if code != tt.wantCode {
				t.Errorf("exit code %d, want %d (stderr %q)", code, tt.wantCode, stderr.String())
			}
			if !strings.HasPrefix(stdout.String(), tt.wantStdout) {
				t.Errorf("stdout %q, want prefix %q", stdout.String(), tt.wantStdout)
			}
			if !strings.Contains(stderr.String(), tt.wantStderr) {
				t.Errorf("stderr %q, want containing %q", stderr.String(), tt.wantStderr)
			}
		})
	}
}

func TestEvaluateReportLines(t *testing.T) {
	var stdout, stderr bytes.Buffer
	cli.Run([]string{"evaluate", "-trace", failFile, repoQA}, &stdout, &stderr)
	want := []string{
		"case go-version: FAIL (1/4 passed, score 0.25)",
		"  PASS  max_tool_calls    1 tool calls (max 10)",
		"  FAIL  no_tool_errors    1 tool errors (first: Bash)",
		`  FAIL  contains          output does not contain "1.27.4"`,
		`  FAIL  read-go-mod       tool "Read" called 0 times (want >= 1)`,
	}
	if got := strings.Split(strings.TrimRight(stdout.String(), "\n"), "\n"); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestEvaluateNoCaseID(t *testing.T) {
	// A trace without case_id requires -case.
	dir := t.TempDir()
	path := dir + "/t.json"
	writeFile(t, path, `{"schema":"flare.trace/v1","output":"1.27.4"}`)

	var stdout, stderr bytes.Buffer
	code := cli.Run([]string{"evaluate", "-trace", path, repoQA}, &stdout, &stderr)
	if code != cli.ExitError || !strings.Contains(stderr.String(), "no case id: pass -case or set case_id in the trace") {
		t.Errorf("got code %d stderr %q, want ExitError with no case id message", code, stderr.String())
	}
}
