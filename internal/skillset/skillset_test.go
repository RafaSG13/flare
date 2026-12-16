package skillset_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/RafaSG13/flare/internal/skillset"
)

func TestWords(t *testing.T) {
	got := skillset.Words("Use when the user asks for Greetings, a greeting or a welcome message in Go. Says exactly how to greet.")
	want := []string{"go", "greet", "message", "welcome"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestAnalyze(t *testing.T) {
	skills := []skillset.Skill{
		{Name: "greeter", Description: "Use when the user asks for a pirate greeting or a pirate welcome message.", Source: "a/SKILL.md"},
		{Name: "welcomer", Description: "Use when the user asks for a greeting or a welcome message.", Source: "b/SKILL.md"},
		{Name: "pdf", Description: "Extract text and tables from PDF files, merge or split them.", Source: "c/SKILL.md"},
		{Name: "greeter", Description: "Another copy.", Source: "d/SKILL.md"},
	}
	a := skillset.Analyze(skills)
	if a.Skills != 4 || !a.Conflicts() {
		t.Errorf("analysis %+v, want 4 skills with conflicts", a)
	}
	if want := []skillset.Duplicate{{Name: "greeter", Count: 2, Sources: []string{"a/SKILL.md", "d/SKILL.md"}}}; !reflect.DeepEqual(a.Duplicates, want) {
		t.Errorf("duplicates %+v, want %+v", a.Duplicates, want)
	}
	if len(a.Overlaps) != 1 {
		t.Fatalf("overlaps %+v, want greeter/welcomer only", a.Overlaps)
	}
	o := a.Overlaps[0]
	if o.A != "greeter" || o.B != "welcomer" || o.Score != 0.75 ||
		strings.Join(o.Shared, ",") != "greet,message,welcome" || strings.Join(o.OnlyA, ",") != "pirate" || len(o.OnlyB) != 0 {
		t.Errorf("overlap %+v, want greeter/welcomer 0.75 sharing greet,message,welcome with only greeter saying pirate", o)
	}
}

func TestAnalyzeNeedsSharedWords(t *testing.T) {
	// Identical two-word descriptions share too little to be flagged.
	a := skillset.Analyze([]skillset.Skill{{Name: "a", Description: "pdf merge"}, {Name: "b", Description: "pdf merge"}})
	if a.Conflicts() {
		t.Errorf("analysis %+v, want no overlap below %d shared words", a, skillset.SharedMin)
	}
}

func TestParseFile(t *testing.T) {
	tests := []struct {
		name, src, wantName, wantDesc, wantErr string
	}{
		{"plain", "---\nname: greeter\ndescription: Greets people.\n---\nbody", "greeter", "Greets people.", ""},
		{"quoted", "---\nname: \"g\"\ndescription: 'Says: hi'\nother: x\n---\n", "g", "Says: hi", ""},
		{"folded", "---\ndescription: >\n  Use when the user\n  asks for a greeting.\nname: g\n---\n", "g", "Use when the user asks for a greeting.", ""},
		{"no name", "---\ndescription: d\n---\n", "", "d", ""},
		{"no front matter", "# Title\n", "", "", "no front matter"},
		{"no description", "---\nname: g\n---\n", "", "", "no description"},
		{"not closed", "---\nname: g\ndescription: d\n", "", "", "not closed"},
	}
	for _, tt := range tests {
		name, desc, err := skillset.ParseFile(strings.NewReader(tt.src))
		if tt.wantErr != "" {
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("%s: err %v, want %q", tt.name, err, tt.wantErr)
			}
			continue
		}
		if err != nil || name != tt.wantName || desc != tt.wantDesc {
			t.Errorf("%s: got %q %q %v, want %q %q", tt.name, name, desc, err, tt.wantName, tt.wantDesc)
		}
	}
}
