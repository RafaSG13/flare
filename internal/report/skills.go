package report

import (
	"fmt"
	"sort"
	"strings"

	"github.com/RafaSG13/flare/internal/metrics"
	"github.com/RafaSG13/flare/internal/skillset"
)

// The findings in this file look for a harness that gives the model too much
// to choose from: skills that compete for the same requests, a model that
// loads several skills or a different one each time, repeated work, no
// settled strategy, and a heavy preamble.

// advertisedSkills analyzes the skills the harness advertised: duplicated
// names and overlapping descriptions. Cases can run in different workdirs and
// so see different skills, so each case's first captured context is analyzed
// on its own; a conflict found in only some cases names them. Overlaps that
// involve a skill the run loaded come first and raise the severity.
func advertisedSkills(s Summary, ss []Sample, cases []string) []Finding {
	loaded := map[string]bool{}
	ctxByCase := map[string]*metrics.Context{}
	for _, smp := range ss {
		if smp.Metrics == nil {
			continue
		}
		if ctxByCase[smp.Case.ID] == nil && smp.Metrics.Context != nil {
			ctxByCase[smp.Case.ID] = smp.Metrics.Context
		}
		for _, k := range smp.Metrics.Tools.Skills {
			loaded[k] = true
		}
	}
	type seen struct {
		overlap skillset.Overlap
		dup     skillset.Duplicate
		cases   []string
	}
	var overlaps, dups []*seen
	overlapIdx, dupIdx := map[string]*seen{}, map[string]*seen{}
	analyzed, most := 0, 0
	var mostBytes int
	for _, id := range cases {
		ctx := ctxByCase[id]
		if ctx == nil {
			continue
		}
		analyzed++
		if len(ctx.Skills) > most {
			most, mostBytes = len(ctx.Skills), ctx.SkillBytes
		}
		skills := make([]skillset.Skill, len(ctx.Skills))
		for i, k := range ctx.Skills {
			skills[i] = skillset.Skill{Name: k.Name, Description: k.Description}
		}
		a := skillset.Analyze(skills)
		for _, o := range a.Overlaps {
			key := o.A + "\x00" + o.B
			if overlapIdx[key] == nil {
				overlapIdx[key] = &seen{overlap: o}
				overlaps = append(overlaps, overlapIdx[key])
			}
			overlapIdx[key].cases = append(overlapIdx[key].cases, id)
		}
		for _, d := range a.Duplicates {
			if dupIdx[d.Name] == nil {
				dupIdx[d.Name] = &seen{dup: d}
				dups = append(dups, dupIdx[d.Name])
			}
			dupIdx[d.Name].cases = append(dupIdx[d.Name].cases, id)
		}
	}
	if analyzed == 0 {
		return nil
	}
	where := func(cs []string) string {
		if len(cs) == analyzed {
			return ""
		}
		return " [in case " + strings.Join(cs, ", ") + "]"
	}

	var out []Finding
	for _, d := range dups {
		out = append(out, Finding{Medium, "skill-duplicate", s.Label, "", fmt.Sprintf(
			"skill %q is advertised %d times%s: one copy shadows the others and the model sees both descriptions (flare skills shows where each comes from)", d.dup.Name, d.dup.Count, where(d.cases))})
	}
	if len(overlaps) > 0 {
		sort.SliceStable(overlaps, func(i, j int) bool {
			a, b := involves(overlaps[i].overlap, loaded), involves(overlaps[j].overlap, loaded)
			if a != b {
				return a
			}
			return overlaps[i].overlap.Score > overlaps[j].overlap.Score
		})
		sev := Low
		if involves(overlaps[0].overlap, loaded) {
			sev = Medium
		}
		shown := make([]string, 0, maxOverlapsShown)
		for _, o := range overlaps[:min(len(overlaps), maxOverlapsShown)] {
			shown = append(shown, overlapText(o.overlap, loaded)+where(o.cases))
		}
		out = append(out, Finding{sev, "skill-overlap", s.Label, "", fmt.Sprintf(
			"%d %s of advertised skills %s overlapping descriptions, so the model has to guess between them: %s",
			len(overlaps), plural(len(overlaps), "pair", "pairs"), plural(len(overlaps), "has", "have"), strings.Join(shown, "; "))})
	}
	if most >= manySkills {
		out = append(out, Finding{Low, "skills-advertised", s.Label, "", fmt.Sprintf(
			"advertises %d skills (%s of listing) on every request; the ones this experiment never loads still cost tokens and attention", most, size(mostBytes))})
	}
	return out
}

func involves(o skillset.Overlap, loaded map[string]bool) bool { return loaded[o.A] || loaded[o.B] }

func overlapText(o skillset.Overlap, loaded map[string]bool) string {
	name := func(n string) string {
		if loaded[n] {
			return n + " (loaded)"
		}
		return n
	}
	only := func(ws []string) string {
		if len(ws) == 0 {
			return "nothing"
		}
		return strings.Join(ws, ", ")
	}
	return fmt.Sprintf("%s / %s (%.2f, shared: %s; only %s says: %s; only %s says: %s)",
		name(o.A), name(o.B), o.Score, strings.Join(o.Shared, ", "), o.A, only(o.OnlyA), o.B, only(o.OnlyB))
}

// finished returns the metrics of the finished samples of case id.
func finished(ss []Sample, id string) []*metrics.Metrics {
	var out []*metrics.Metrics
	for _, smp := range ss {
		if smp.Case.ID == id && smp.Metrics != nil {
			out = append(out, smp.Metrics)
		}
	}
	return out
}

// skillMix flags cases where a sample loaded more than one skill.
func skillMix(s Summary, ss []Sample, cases []string) []Finding {
	var out []Finding
	for _, id := range cases {
		ms := finished(ss, id)
		n := 0
		var example []string
		for _, m := range ms {
			if len(m.Tools.Skills) > 1 {
				n++
				if example == nil {
					example = m.Tools.Skills
				}
			}
		}
		if n > 0 {
			out = append(out, Finding{Medium, "skill-mix", s.Label, id, fmt.Sprintf(
				"loads more than one skill in %d of %d samples (%s): their instructions may compete", n, len(ms), strings.Join(example, " + "))})
		}
	}
	return out
}

// skillChoice flags cases where samples loaded different sets of skills.
func skillChoice(s Summary, ss []Sample, cases []string) []Finding {
	var out []Finding
	for _, id := range cases {
		count := map[string]int{}
		var order []string
		any := false
		for _, m := range finished(ss, id) {
			key := "none"
			if len(m.Tools.Skills) > 0 {
				any = true
				sorted := append([]string(nil), m.Tools.Skills...)
				sort.Strings(sorted)
				key = "{" + strings.Join(sorted, ", ") + "}"
			}
			if count[key] == 0 {
				order = append(order, key)
			}
			count[key]++
		}
		if !any || len(order) < 2 {
			continue
		}
		parts := make([]string, len(order))
		for i, k := range order {
			parts[i] = fmt.Sprintf("%s in %d", k, count[k])
		}
		out = append(out, Finding{Medium, "skill-choice", s.Label, id, fmt.Sprintf(
			"loads different skills from sample to sample (%s): the model is not sure which skill applies", strings.Join(parts, ", "))})
	}
	return out
}

// redundantCalls flags cases whose samples repeat identical tool calls.
func redundantCalls(s Summary, ss []Sample, cases []string) []Finding {
	var out []Finding
	for _, id := range cases {
		ms := finished(ss, id)
		if len(ms) == 0 {
			continue
		}
		total := 0
		for _, m := range ms {
			total += m.Tools.Redundant
		}
		if mean := float64(total) / float64(len(ms)); mean >= redundantMin {
			out = append(out, Finding{Low, "redundant-calls", s.Label, id, fmt.Sprintf(
				"repeats an identical tool call %.1f times per sample: it asks again for results it already has", mean)})
		}
	}
	return out
}

// divergentPaths flags cases where every sample used a different sequence of
// tools.
func divergentPaths(s Summary, ss []Sample, cases []string) []Finding {
	var out []Finding
	for _, id := range cases {
		ms := finished(ss, id)
		if len(ms) < divergentMinSamples {
			continue
		}
		paths := map[string]bool{}
		calls := 0
		for _, m := range ms {
			paths[strings.Join(m.Tools.Path, ">")] = true
			calls += m.Tools.Calls
		}
		if len(paths) == len(ms) && float64(calls)/float64(len(ms)) >= divergentMinCalls {
			out = append(out, Finding{Low, "divergent-paths", s.Label, id, fmt.Sprintf(
				"takes a different sequence of tools in each of its %d samples: there is no settled way to do this case", len(ms))})
		}
	}
	return out
}

// contextGap compares the preamble of every configuration with the lightest.
func contextGap(sums []Summary) []Finding {
	var light *Summary
	for i := range sums {
		if c := sums[i].ContextTokens; c != nil && *c > 0 && (light == nil || *c < *light.ContextTokens) {
			light = &sums[i]
		}
	}
	if light == nil {
		return nil
	}
	var out []Finding
	for _, o := range sums {
		if o.ContextTokens == nil || o.Label == light.Label {
			continue
		}
		if f := *o.ContextTokens / *light.ContextTokens; f >= contextGapFactor {
			out = append(out, Finding{Medium, "context-gap", o.Label, "", fmt.Sprintf(
				"starts every task with %.1f× the context of %q (%s vs %s tokens before the task): that preamble is paid on every request",
				f, light.Label, count(*o.ContextTokens), count(*light.ContextTokens))})
		}
	}
	return out
}

func size(n int) string {
	if n >= 1<<10 {
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}
