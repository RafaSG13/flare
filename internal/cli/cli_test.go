package cli_test

import (
	"bytes"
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
