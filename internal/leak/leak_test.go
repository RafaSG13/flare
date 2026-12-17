package leak_test

import (
	"reflect"
	"testing"

	"github.com/RafaSG13/flare/internal/leak"
)

func TestAddedLines(t *testing.T) {
	base := "a\nb\nb\nc\n"
	cand := "a\nb\nnew\nb\nb\nc\nnew\n"
	got := leak.AddedLines(base, cand)
	want := []leak.Line{{N: 3, Text: "new"}, {N: 5, Text: "b"}, {N: 7, Text: "new"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("AddedLines = %v, want %v (a repeated line counts once per extra copy)", got, want)
	}
	if got := leak.AddedLines("", "x\ny"); len(got) != 2 || got[1].N != 2 {
		t.Errorf("new file: %v, want both lines", got)
	}
	if got := leak.AddedLines("x\n", "x\n"); len(got) != 0 {
		t.Errorf("unchanged file: %v, want none", got)
	}
}

func lines(texts ...string) []leak.Line {
	var out []leak.Line
	for i, t := range texts {
		out = append(out, leak.Line{N: i + 1, Text: t})
	}
	return out
}

func TestScanExpectedOutput(t *testing.T) {
	probe := func(text string) []leak.Probe {
		return []leak.Probe{{Case: "c", Source: leak.SourceExpected, Text: text}}
	}
	tests := []struct {
		name  string
		probe string
		line  string
		want  bool
	}{
		{"inside a sentence", "1.27.4", "Answer: use 1.27.4 here", true},
		{"end of sentence", "1.27.4", "The version is 1.27.4.", true},
		{"longer version", "1.27.4", "go 1.27.45", false},
		{"longer prefix", "1.27.4", "go 11.27.4", false},
		{"ignores case", "GoLang", "we use golang daily", true},
		{"short values are too generic", "3", "there are 3 files", false},
		{"free text is a substring", "no issues found", "Reply: no issues found, thanks", true},
		{"absent", "1.27.4", "nothing to see", false},
	}
	for _, tt := range tests {
		got := leak.Scan("f", lines(tt.line), probe(tt.probe))
		if (len(got) == 1) != tt.want {
			t.Errorf("%s: hits %v, want found = %v", tt.name, got, tt.want)
		}
	}
	hit := leak.Scan("AGENTS.md", lines("x", "answer 1.27.4"), probe("1.27.4"))
	if len(hit) != 1 || hit[0].File != "AGENTS.md" || hit[0].Line != 2 || hit[0].Case != "c" {
		t.Errorf("hit %+v, want case c at AGENTS.md:2", hit)
	}
}

func TestScanPrompts(t *testing.T) {
	prompt := "Count how many exported functions the package internal slash greet declares and answer with a number"
	probes := []leak.Probe{{Case: "c", Source: leak.SourcePrompt, Text: prompt}, {Case: "c", Source: "variant 1", Text: "Too short"}}
	copied := "When asked: count how many exported functions the package internal slash greet declares -> 4"
	if got := leak.Scan("f", lines(copied), probes); len(got) != 1 || got[0].Source != leak.SourcePrompt {
		t.Errorf("8 consecutive words copied: hits %v, want one prompt hit", got)
	}
	paraphrase := "Count the exported functions of a package, then answer with a number"
	if got := leak.Scan("f", lines(paraphrase), probes); len(got) != 0 {
		t.Errorf("paraphrase: hits %v, want none", got)
	}
	if got := leak.Scan("f", lines("too short"), probes); len(got) != 0 {
		t.Errorf("a 2-word prompt probe matched: %v", got)
	}
}
