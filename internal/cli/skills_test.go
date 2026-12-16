package cli_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/RafaSG13/flare/internal/cli"
)

func TestSkillsCommand(t *testing.T) {
	crowded := "../../testdata/workdirs/crowded-skills/.claude/skills"

	// A second directory that repeats greeter (shadowing) and adds an unrelated
	// skill without a name field (named after its directory), linked in.
	extra := t.TempDir()
	if err := os.MkdirAll(filepath.Join(extra, "greeter"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(extra, "greeter", "SKILL.md"), "---\nname: greeter\ndescription: Another greeter.\n---\n")
	real := t.TempDir()
	writeFile(t, filepath.Join(real, "SKILL.md"), "---\ndescription: Extract text and tables from PDF files.\n---\n")
	if err := os.Symlink(real, filepath.Join(extra, "pdf")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(extra, "broken.md"), "ignored: not a SKILL.md")

	tr := filepath.Join(t.TempDir(), "t.json")
	writeFile(t, tr, `{"schema":"flare.trace/v1","output":"x","steps":[],"context":{"system_bytes":1,"message_bytes":1,"tools":0,"tool_bytes":0,"skill_bytes":1,
		"skills":[{"name":"a","description":"pdf"}]}}`)
	noCtx := filepath.Join(t.TempDir(), "n.json")
	writeFile(t, noCtx, `{"schema":"flare.trace/v1","output":"x","steps":[]}`)

	tests := []struct {
		name   string
		args   []string
		code   int
		stdout []string
		stderr string
	}{
		{"overlap", []string{crowded}, cli.ExitFail, []string{"2 skills", "0.75  greeter / welcomer", "only greeter: pirate"}, ""},
		{"shadowing across directories", []string{crowded, extra}, cli.ExitFail, []string{"4 skills", "greeter (2): ../../testdata/workdirs/crowded-skills/.claude/skills/greeter/SKILL.md, " + extra + "/greeter/SKILL.md"}, ""},
		{"clean", []string{real}, cli.ExitOK, []string{"1 skill,", "no duplicated names and no overlapping descriptions"}, ""},
		{"json", []string{"-json", crowded}, cli.ExitFail, []string{`"overlaps": [`, `"only_a": [`}, ""},
		{"trace context", []string{tr}, cli.ExitOK, []string{"1 skill,"}, ""},
		{"trace without context", []string{noCtx}, cli.ExitError, nil, "the trace has no context"},
		{"no args", nil, cli.ExitError, nil, "want at least 1"},
	}
	for _, tt := range tests {
		var stdout, stderr bytes.Buffer
		code := cli.Run(append([]string{"skills"}, tt.args...), &stdout, &stderr)
		if code != tt.code {
			t.Errorf("%s: exit %d, want %d; stderr %q", tt.name, code, tt.code, stderr.String())
		}
		for _, want := range tt.stdout {
			if !strings.Contains(stdout.String(), want) {
				t.Errorf("%s: stdout missing %q:\n%s", tt.name, want, stdout.String())
			}
		}
		if !strings.Contains(stderr.String(), tt.stderr) {
			t.Errorf("%s: stderr %q, want %q", tt.name, stderr.String(), tt.stderr)
		}
	}
}
