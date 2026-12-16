package skillset

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"unicode"
)

const (
	// OverlapMin is the Jaccard index from which two descriptions overlap.
	OverlapMin = 0.5
	// SharedMin is the fewest content words two overlapping descriptions share.
	SharedMin = 3
)

// Skill is one skill: its name, its description, and where it came from (a
// file, or the trace whose context advertised it).
type Skill struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Source      string `json:"source,omitempty"`
}

// Duplicate is a name that appears more than once.
type Duplicate struct {
	Name    string   `json:"name"`
	Count   int      `json:"count"`
	Sources []string `json:"sources,omitempty"` // distinct sources, in order of appearance
}

// Overlap is a pair of skills whose descriptions claim similar requests.
type Overlap struct {
	A      string   `json:"a"`
	B      string   `json:"b"`
	Score  float64  `json:"score"`  // Jaccard index of the content words
	Shared []string `json:"shared"` // content words in both
	OnlyA  []string `json:"only_a"` // content words that set A apart; empty: B says everything A says
	OnlyB  []string `json:"only_b"`
}

// Analysis is what Analyze found in a set of skills.
type Analysis struct {
	Skills           int         `json:"skills"`
	DescriptionBytes int         `json:"description_bytes"`
	Duplicates       []Duplicate `json:"duplicates,omitempty"`
	Overlaps         []Overlap   `json:"overlaps,omitempty"` // strongest first
}

// Conflicts reports whether a found anything.
func (a Analysis) Conflicts() bool { return len(a.Duplicates) > 0 || len(a.Overlaps) > 0 }

// Analyze looks for duplicated names and overlapping descriptions. A
// duplicated name is compared once, with its first description.
func Analyze(skills []Skill) Analysis {
	a := Analysis{Skills: len(skills)}
	count := map[string]int{}
	sources := map[string][]string{}
	var unique []Skill
	for _, s := range skills {
		a.DescriptionBytes += len(s.Description)
		if count[s.Name] == 0 {
			unique = append(unique, s)
		}
		count[s.Name]++
		if s.Source != "" && !contains(sources[s.Name], s.Source) {
			sources[s.Name] = append(sources[s.Name], s.Source)
		}
	}
	for _, s := range unique {
		if count[s.Name] > 1 {
			a.Duplicates = append(a.Duplicates, Duplicate{Name: s.Name, Count: count[s.Name], Sources: sources[s.Name]})
		}
	}

	words := make([]map[string]bool, len(unique))
	for i, s := range unique {
		words[i] = set(Words(s.Description))
	}
	for i := range unique {
		for j := i + 1; j < len(unique); j++ {
			shared, onlyA, onlyB := split(words[i], words[j])
			union := len(shared) + len(onlyA) + len(onlyB)
			if len(shared) < SharedMin || union == 0 {
				continue
			}
			score := float64(len(shared)) / float64(union)
			if score < OverlapMin {
				continue
			}
			a.Overlaps = append(a.Overlaps, Overlap{A: unique[i].Name, B: unique[j].Name, Score: score, Shared: shared, OnlyA: onlyA, OnlyB: onlyB})
		}
	}
	sort.SliceStable(a.Overlaps, func(i, j int) bool { return a.Overlaps[i].Score > a.Overlaps[j].Score })
	return a
}

func split(a, b map[string]bool) (shared, onlyA, onlyB []string) {
	for w := range a {
		if b[w] {
			shared = append(shared, w)
		} else {
			onlyA = append(onlyA, w)
		}
	}
	for w := range b {
		if !a[w] {
			onlyB = append(onlyB, w)
		}
	}
	sort.Strings(shared)
	sort.Strings(onlyA)
	sort.Strings(onlyB)
	return shared, onlyA, onlyB
}

var stop = set(strings.Fields(`a an and any are as ask asks asked at be by can do does for from how if in into is it its
me my of on or so such that the their them then this to up us use used uses using user users we when whenever with you your
also all about should must only not no will skill skills eg etc like want wants need needs help helps task tasks say says
exactly even just more other there these those what which who why where while was were has have had been being our out over
under down than too very via per each every some most many much own same both either neither nor yet one two new make makes
made get gets got set sets run runs i e g`))

// Words returns the content words of text, sorted and without repeats: lower
// case, split on anything but letters and digits, stop words and one-letter
// words removed, and plural, -ing and -ed endings trimmed.
func Words(text string) []string {
	seen := map[string]bool{}
	var out []string
	for _, w := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if len([]rune(w)) < 2 || stop[w] {
			continue
		}
		w = stem(w)
		if stop[w] || seen[w] {
			continue
		}
		seen[w] = true
		out = append(out, w)
	}
	sort.Strings(out)
	return out
}

func stem(w string) string {
	if len(w) > 4 && strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "ss") {
		w = w[:len(w)-1]
	}
	if len(w) > 5 && strings.HasSuffix(w, "ing") {
		w = w[:len(w)-3]
	}
	if len(w) > 4 && strings.HasSuffix(w, "ed") {
		w = w[:len(w)-2]
	}
	return w
}

// ParseFile reads the name and description from the YAML front matter of a
// SKILL.md file. Folded and literal block scalars (">", "|") are joined into
// one line. A missing name is returned empty for the caller to default.
func ParseFile(r io.Reader) (name, description string, err error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	if !sc.Scan() || strings.TrimSpace(sc.Text()) != "---" {
		return "", "", errors.New("skillset: no front matter")
	}
	var block *string
	var lines []string
	flush := func() {
		if block != nil {
			*block = strings.Join(lines, " ")
		}
		block, lines = nil, nil
	}
	for sc.Scan() {
		line := sc.Text()
		if strings.TrimSpace(line) == "---" {
			flush()
			if description == "" {
				return name, "", errors.New("skillset: front matter has no description")
			}
			return name, description, nil
		}
		if block != nil && (strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") || strings.TrimSpace(line) == "") {
			if t := strings.TrimSpace(line); t != "" {
				lines = append(lines, t)
			}
			continue
		}
		flush()
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		var dst *string
		switch strings.TrimSpace(key) {
		case "name":
			dst = &name
		case "description":
			dst = &description
		default:
			continue
		}
		value = strings.TrimSpace(value)
		switch value {
		case "", ">", "|", ">-", "|-", ">+", "|+":
			block = dst
		default:
			*dst = unquote(value)
		}
	}
	if err := sc.Err(); err != nil {
		return "", "", fmt.Errorf("skillset: %w", err)
	}
	return "", "", errors.New("skillset: front matter is not closed")
}

func unquote(s string) string {
	if len(s) >= 2 && (s[0] == '"' || s[0] == '\'') && s[len(s)-1] == s[0] {
		s = strings.ReplaceAll(s[1:len(s)-1], `\"`, `"`)
	}
	return s
}

func set(ws []string) map[string]bool {
	m := make(map[string]bool, len(ws))
	for _, w := range ws {
		m[w] = true
	}
	return m
}

func contains(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}
