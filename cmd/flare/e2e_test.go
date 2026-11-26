package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// binPath is the flare binary compiled once by TestMain.
var binPath string

func TestMain(m *testing.M) {
	os.Exit(runTests(m))
}

// runTests builds the binary into a temp dir, runs the tests and cleans up.
// It is separate from TestMain so deferred cleanup runs before os.Exit.
func runTests(m *testing.M) int {
	dir, err := os.MkdirTemp("", "flare-e2e-")
	if err != nil {
		fmt.Fprintln(os.Stderr, "e2e: create temp dir:", err)
		return 1
	}
	defer os.RemoveAll(dir)

	binPath = filepath.Join(dir, "flare")
	if out, err := exec.Command("go", "build", "-o", binPath, ".").CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "e2e: go build: %v\n%s", err, out)
		return 1
	}

	return m.Run()
}

// flare runs the compiled binary in dir with stdin and returns stdout, stderr
// and the exit code.
func flare(t *testing.T, dir, stdin string, args ...string) (string, string, int) {
	t.Helper()

	cmd := exec.Command(binPath, args...)
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	code := 0
	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			t.Fatalf("run flare %v: %v", args, err)
		}
		code = exitErr.ExitCode()
	}
	return stdout.String(), stderr.String(), code
}

func readFixture(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "gobench", name))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	return string(data)
}

func TestCompareExitCode(t *testing.T) {
	tests := []struct {
		name string
		head string
		want int
	}{
		{"regressed head exits 1", "regressed.txt", 1},
		{"identical head exits 0", "sample.txt", 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			work := t.TempDir()

			base, stderr, code := flare(t, work, readFixture(t, "sample.txt"), "import", "--label", "base")
			if code != 0 {
				t.Fatalf("import base: exit %d: %s", code, stderr)
			}
			head, stderr, code := flare(t, work, readFixture(t, tt.head), "import", "--label", "head")
			if code != 0 {
				t.Fatalf("import head: exit %d: %s", code, stderr)
			}

			_, stderr, code = flare(t, work, "", "compare", strings.TrimSpace(base), strings.TrimSpace(head))
			if code != tt.want {
				t.Errorf("compare exit code = %d, want %d; stderr: %s", code, tt.want, stderr)
			}
		})
	}
}
