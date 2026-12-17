package leak

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Sources of a Probe. Prompts and variants carry "prompt" or "variant N".
const (
	SourceExpected = "expected output"
	SourcePrompt   = "prompt"
)

const (
	minLiteralRunes = 3 // shorter expected values are too generic to look for
	minPromptWords  = 4 // shorter prompts are too generic to look for
	maxWindowWords  = 8 // words of a prompt that must appear in a row
)

// Line is one line of text with its 1-based line number.
type Line struct {
	N    int
	Text string
}

// Probe is a text of a case to look for: the expected output (Source
// SourceExpected, matched literally) or a prompt (any other Source, matched
// by a run of its words).
type Probe struct {
	Case   string
	Source string
	Text   string
}

// Hit is a probe found in a line of File.
type Hit struct {
	Probe
	File string
	Line int
}

// AddedLines returns the lines of cand absent from base, counting repeats: a
// line that appears twice in cand and once in base is added once.
func AddedLines(base, cand string) []Line {
	have := map[string]int{}
	for _, l := range splitLines(base) {
		have[l]++
	}
	var out []Line
	for i, l := range splitLines(cand) {
		if have[l] > 0 {
			have[l]--
			continue
		}
		out = append(out, Line{N: i + 1, Text: l})
	}
	return out
}

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSuffix(l, "\r")
	}
	return lines
}

// Scan returns every probe found in lines of file, at most one hit per probe
// and line.
func Scan(file string, lines []Line, probes []Probe) []Hit {
	type compiled struct {
		p       Probe
		literal string              // lowercased expected output; empty for prompts
		bounded bool                // the literal must stand alone as a token
		windows map[string]struct{} // word windows of a prompt
		n       int
	}
	var cs []compiled
	for _, p := range probes {
		if p.Source == SourceExpected {
			v := strings.ToLower(strings.TrimSpace(p.Text))
			if utf8.RuneCountInString(v) < minLiteralRunes {
				continue
			}
			cs = append(cs, compiled{p: p, literal: v, bounded: isToken(v)})
			continue
		}
		words := words(p.Text)
		if len(words) < minPromptWords {
			continue
		}
		n := min(maxWindowWords, len(words))
		w := map[string]struct{}{}
		for i := 0; i+n <= len(words); i++ {
			w[strings.Join(words[i:i+n], " ")] = struct{}{}
		}
		cs = append(cs, compiled{p: p, windows: w, n: n})
	}

	var hits []Hit
	for _, l := range lines {
		lower := strings.ToLower(l.Text)
		lw := words(l.Text)
		for _, c := range cs {
			found := false
			if c.literal != "" {
				found = containsLiteral(lower, c.literal, c.bounded)
			} else {
				for i := 0; i+c.n <= len(lw) && !found; i++ {
					_, found = c.windows[strings.Join(lw[i:i+c.n], " ")]
				}
			}
			if found {
				hits = append(hits, Hit{Probe: c.p, File: file, Line: l.N})
			}
		}
	}
	return hits
}

// words splits s into lowercase runs of letters and digits.
func words(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

// isToken reports whether v is made of letters, digits, dots and dashes only:
// a version, an identifier, a word. Those must not match inside a longer one.
func isToken(v string) bool {
	for _, r := range v {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '.' && r != '-' {
			return false
		}
	}
	return true
}

func containsLiteral(s, v string, bounded bool) bool {
	if !bounded {
		return strings.Contains(s, v)
	}
	for from := 0; ; {
		i := strings.Index(s[from:], v)
		if i < 0 {
			return false
		}
		start, end := from+i, from+i+len(v)
		before, _ := utf8.DecodeLastRuneInString(s[:start])
		after, _ := utf8.DecodeRuneInString(s[end:])
		if !isWordRune(before, start > 0) && !isWordRune(after, end < len(s)) {
			return true
		}
		from = start + 1
	}
}

func isWordRune(r rune, present bool) bool {
	return present && (unicode.IsLetter(r) || unicode.IsDigit(r))
}
