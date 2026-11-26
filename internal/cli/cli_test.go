package cli_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"flare/internal/cli"
)

const samplePath = "../../testdata/gobench/sample.txt"

func TestRunErrors(t *testing.T) {
	tests := []struct {
		name       string
		args       []string
		stdin      string
		wantStderr string
	}{
		{"no args", nil, "", "usage:"},
		{"unknown command", []string{"foo"}, "", "unknown command"},
		{"unsupported format", []string{"import", "--format", "json"}, "", "unsupported format"},
		{"unknown flag", []string{"import", "--nope"}, "", "flag provided but not defined"},
		{"compare no args", []string{"compare"}, "", "usage: flare compare"},
		{"compare unknown run", []string{"compare", "a", "b"}, "", "flare compare:"},
		{"compare bad threshold", []string{"compare", "--threshold", "0", "a", "b"}, "", "threshold"},
		{"compare bad format", []string{"compare", "--format", "xml", "a", "b"}, "", "unsupported format"},
		{"no benchmark lines", []string{"import"}, "nothing here\n", "gobench"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Chdir(t.TempDir())

			var stdout, stderr bytes.Buffer
			code := cli.Run(tt.args, strings.NewReader(tt.stdin), &stdout, &stderr)

			if code != cli.ExitError {
				t.Errorf("exit code = %d, want %d", code, cli.ExitError)
			}
			if !strings.Contains(stderr.String(), tt.wantStderr) {
				t.Errorf("stderr = %q, want it to contain %q", stderr.String(), tt.wantStderr)
			}
			if stdout.Len() != 0 {
				t.Errorf("stdout = %q, want empty", stdout.String())
			}
			if _, err := os.Stat(".flare"); err == nil {
				t.Errorf(".flare was created on a failed command")
			}
		})
	}
}

func TestRunImport(t *testing.T) {
	sample, err := os.ReadFile(samplePath)
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	t.Chdir(t.TempDir())

	var stdout, stderr bytes.Buffer
	code := cli.Run([]string{"import", "--label", "test"}, bytes.NewReader(sample), &stdout, &stderr)

	if code != cli.ExitOK {
		t.Fatalf("exit code = %d, want %d; stderr: %s", code, cli.ExitOK, stderr.String())
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr = %q, want empty", stderr.String())
	}

	id := strings.TrimSpace(stdout.String())
	if id == "" || strings.Contains(id, "\n") {
		t.Fatalf("stdout = %q, want a single run ID", stdout.String())
	}

	data, err := os.ReadFile(filepath.Join(".flare", "runs", id+".json"))
	if err != nil {
		t.Fatalf("stored run not found: %v", err)
	}
	if !strings.Contains(string(data), `"label": "test"`) {
		t.Errorf("stored run does not contain the label; got:\n%s", data)
	}
}

func TestRunCompare(t *testing.T) {
	sample, err := os.ReadFile(samplePath)
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	t.Chdir(t.TempDir())

	var out, errb bytes.Buffer
	if code := cli.Run([]string{"import"}, bytes.NewReader(sample), &out, &errb); code != cli.ExitOK {
		t.Fatalf("import: exit %d: %s", code, errb.String())
	}
	id := strings.TrimSpace(out.String())

	out.Reset()
	code := cli.Run([]string{"compare", id, id}, nil, &out, &errb)
	if code != cli.ExitOK {
		t.Fatalf("exit code = %d, want %d; stderr: %s", code, cli.ExitOK, errb.String())
	}
	got := out.String()
	for _, want := range []string{"BENCHMARK", "VERDICT", "ns/op", "+0.0%", "noise"} {
		if !strings.Contains(got, want) {
			t.Errorf("stdout does not contain %q; got:\n%s", want, got)
		}
	}
}

func TestRunCompareJSON(t *testing.T) {
	sample, err := os.ReadFile(samplePath)
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	t.Chdir(t.TempDir())

	var out, errb bytes.Buffer
	if code := cli.Run([]string{"import"}, bytes.NewReader(sample), &out, &errb); code != cli.ExitOK {
		t.Fatalf("import: exit %d: %s", code, errb.String())
	}
	id := strings.TrimSpace(out.String())

	out.Reset()
	if code := cli.Run([]string{"compare", "--format", "json", id, id}, nil, &out, &errb); code != cli.ExitOK {
		t.Fatalf("exit code = %d; stderr: %s", code, errb.String())
	}

	var got struct {
		Benchmarks []struct {
			Name    string `json:"name"`
			Verdict string `json:"verdict"`
			Metrics []struct {
				Name  string `json:"name"`
				Valid bool   `json:"valid"`
			} `json:"metrics"`
		} `json:"benchmarks"`
		HasRegression bool `json:"has_regression"`
	}
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("stdout is not valid JSON: %v\n%s", err, out.String())
	}
	if len(got.Benchmarks) == 0 || got.Benchmarks[0].Name == "" || len(got.Benchmarks[0].Metrics) == 0 {
		t.Fatalf("unexpected report: %s", out.String())
	}
	if v := got.Benchmarks[0].Verdict; v != "noise" {
		t.Errorf("verdict = %q, want %q", v, "noise")
	}
	if got.HasRegression {
		t.Errorf("has_regression = true, want false")
	}
}
