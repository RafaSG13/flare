package prompt_test

import (
	"os"
	"strings"
	"testing"

	"github.com/RafaSG13/flare/internal/prompt"
	"github.com/RafaSG13/flare/internal/trace"
)

func names(skills []trace.Skill) string {
	var out []string
	for _, s := range skills {
		out = append(out, s.Name)
	}
	return strings.Join(out, " ")
}

// The fixtures are first requests captured from Claude Code and omp, with the
// preamble text removed and the skill listing replaced by four known skills.
func TestParseCapturedRequests(t *testing.T) {
	for _, h := range []string{"claude-code", "omp"} {
		body, err := os.ReadFile("../../testdata/requests/" + h + ".json")
		if err != nil {
			t.Fatal(err)
		}
		c, ok := prompt.Parse(string(body))
		if !ok {
			t.Fatalf("%s: not parsed", h)
		}
		if got := names(c.Skills); got != "greeter welcomer pdf-tools go-tests" {
			t.Errorf("%s: skills %q, want greeter welcomer pdf-tools go-tests", h, got)
		}
		if !strings.HasPrefix(c.Skills[0].Description, "Use when the user asks for a greeting") {
			t.Errorf("%s: description %q", h, c.Skills[0].Description)
		}
		if c.Tools != 3 || c.ToolBytes == 0 || c.SystemBytes == 0 || c.MessageBytes == 0 || c.SkillBytes < 200 {
			t.Errorf("%s: context %+v, want 3 tools and non-zero sizes", h, c)
		}
	}
}

func TestParse(t *testing.T) {
	tests := []struct {
		name   string
		body   string
		ok     bool
		skills string
	}{
		{"not json", `nope`, false, ""},
		{"not a messages request", `{"q":1}`, false, ""},
		{"no listing", `{"system":"be brief","messages":[{"role":"user","content":"hi"}]}`, true, ""},
		{"agent skills xml with escaping", `{"system":"x <available_skills>\n  <skill>\n    <name>a&amp;b</name>\n    <description>Use for &lt;tags&gt;</description>\n    <location>/s</location>\n  </skill>\n</available_skills>","messages":[{"role":"user","content":"hi"}]}`, true, "a&b"},
		{"listing stops at the first other line", `{"system":[{"type":"text","text":"<skills>\n- a: one\n- b: two\nnot a skill\n- c: three\n</skills>"}],"messages":[{"role":"user","content":[{"type":"text","text":"hi"}]}]}`, true, "a b"},
		{"repeated names are kept", `{"system":"<skills>\n- a: one\n- a: two\n</skills>","messages":[{"role":"user","content":"hi"}]}`, true, "a a"},
	}
	for _, tt := range tests {
		c, ok := prompt.Parse(tt.body)
		if ok != tt.ok || names(c.Skills) != tt.skills {
			t.Errorf("%s: ok %v skills %q, want ok %v skills %q", tt.name, ok, names(c.Skills), tt.ok, tt.skills)
		}
	}
}
