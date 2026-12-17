package cli_test

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/RafaSG13/flare/internal/cli"
)

func TestCompare(t *testing.T) {
	exp := twoCaseExperiment(t)
	right, _, _ := fakeHarness(t, "cat "+ompRead)
	wrong, _, _ := fakeHarness(t, "sed 's/1\\.27\\.4/9.9.9/g' "+ompRead)
	run := func(bin, label string, n string) string {
		out := t.TempDir()
		var stdout, stderr bytes.Buffer
		cli.Run([]string{"run", "-harness", "omp", "-bin", bin, "-label", label, "-n", n, "-out", out, exp}, &stdout, &stderr)
		return out
	}
	good, bad := run(right, "good", "3"), run(wrong, "bad", "3")
	goodOne, badOne := run(right, "good1", "1"), run(wrong, "bad1", "1")
	journal := filepath.Join(t.TempDir(), "log", "journal.jsonl")

	tests := []struct {
		name string
		args []string
		code int
		want string
	}{
		{"adopt", []string{"-journal", journal, "-note", "fix the answer", bad, good}, cli.ExitOK, "decision: ADOPT: the score is higher"},
		{"reject", []string{"-journal", journal, good, bad}, cli.ExitFail, "decision: REJECT: the score is lower"},
		{"inconclusive", []string{badOne, goodOne}, cli.ExitInconclusive, "decision: INCONCLUSIVE"},
		{"json", []string{"-format", "json", bad, good}, cli.ExitOK, `"decision": "adopt"`},
		{"one dir", []string{good}, cli.ExitError, ""},
		{"not a run", []string{good, t.TempDir()}, cli.ExitError, ""},
	}
	for _, tt := range tests {
		var stdout, stderr bytes.Buffer
		code := cli.Run(append([]string{"compare"}, tt.args...), &stdout, &stderr)
		if code != tt.code || !strings.Contains(stdout.String(), tt.want) {
			t.Errorf("%s: exit %d, want %d; stdout:\n%s\nstderr: %s", tt.name, code, tt.code, stdout.String(), stderr.String())
		}
	}

	f, err := os.Open(journal)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var entries []map[string]any
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var e map[string]any
		if err := json.Unmarshal(sc.Bytes(), &e); err != nil {
			t.Fatal(err)
		}
		entries = append(entries, e)
	}
	if len(entries) != 2 || entries[0]["decision"] != "adopt" || entries[0]["note"] != "fix the answer" || entries[1]["decision"] != "reject" || entries[0]["score_diff"] != 1.0 {
		t.Errorf("journal %v, want an adopt with its note, then a reject", entries)
	}
}

func TestCompareJournalRaisesTheLevel(t *testing.T) {
	exp := twoCaseExperiment(t)
	right, _, _ := fakeHarness(t, "cat "+ompRead)
	run := func(label string) string {
		out := t.TempDir()
		var stdout, stderr bytes.Buffer
		cli.Run([]string{"run", "-harness", "omp", "-bin", right, "-label", label, "-n", "3", "-out", out, exp}, &stdout, &stderr)
		return out
	}
	a, b := run("a"), run("b")
	journal := filepath.Join(t.TempDir(), "journal.jsonl")
	var stdout, stderr bytes.Buffer
	for range 2 {
		stdout.Reset()
		if code := cli.Run([]string{"compare", "-guard", "-journal", journal, a, b}, &stdout, &stderr); code != cli.ExitOK {
			t.Fatalf("guard on equal runs: exit %d, want 0; stdout:\n%s\nstderr: %s", code, stdout.String(), stderr.String())
		}
	}
	if !strings.Contains(stdout.String(), "confidence: 97.5% (comparison 2 of this experiment in the journal)") || !strings.Contains(stdout.String(), "mode: guard") {
		t.Errorf("second comparison:\n%s", stdout.String())
	}
	data, err := os.ReadFile(journal)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 2 || !strings.Contains(lines[0], `"looks":1`) || !strings.Contains(lines[1], `"looks":2`) || !strings.Contains(lines[1], `"level":0.975`) || !strings.Contains(lines[1], `"guard":true`) {
		t.Errorf("journal:\n%s\nwant looks 1 then 2 at level 0.975, guard recorded", data)
	}

	bad := filepath.Join(t.TempDir(), "bad.jsonl")
	if err := os.WriteFile(bad, []byte("not json\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	stderr.Reset()
	if code := cli.Run([]string{"compare", "-journal", bad, a, b}, &stdout, &stderr); code != cli.ExitError || !strings.Contains(stderr.String(), "line 1") {
		t.Errorf("corrupt journal: exit %d stderr %q, want exit 2 naming line 1", code, stderr.String())
	}
}
