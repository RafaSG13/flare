package metrics

import (
	"math"
	"sort"
	"unicode/utf8"

	"github.com/RafaSG13/flare/internal/trace"
)

// Metrics describes one run. Sections that the trace has no data for are nil
// (Tokens, API) rather than zero, so "unknown" is not mistaken for "none".
type Metrics struct {
	CaseID     string  `json:"case_id,omitempty"`
	Harness    string  `json:"harness,omitempty"`
	DurationMs float64 `json:"duration_ms,omitempty"`
	Tools      Tools   `json:"tools"`
	Tokens     *Tokens `json:"tokens,omitempty"`
	Size       Size    `json:"size"`
	API        *API    `json:"api,omitempty"`
	// Context is the harness's preamble, from the first API request; nil
	// without the capture proxy.
	Context *Context `json:"context,omitempty"`
}

// Context sizes what the harness sends before the task. Skills keeps the
// advertised skills so that overlaps between them can be analyzed.
type Context struct {
	Tokens       *int64        `json:"tokens,omitempty"` // prompt tokens of the first request
	SystemBytes  int           `json:"system_bytes"`
	MessageBytes int           `json:"message_bytes"`
	Tools        int           `json:"tools"`
	ToolBytes    int           `json:"tool_bytes"`
	SkillBytes   int           `json:"skill_bytes"`
	Skills       []trace.Skill `json:"skills,omitempty"`
}

// Tools counts tool calls and the ones that failed.
type Tools struct {
	Calls     int        `json:"calls"`
	Errors    int        `json:"errors"`
	ErrorRate float64    `json:"error_rate"` // Errors / Calls, 0 without calls
	ByTool    []ToolStat `json:"by_tool,omitempty"`
	Skills    []string   `json:"skills,omitempty"` // skills loaded, in first-use order
	Thinking  int        `json:"thinking_steps"`
	// Redundant counts calls that repeat an earlier call of the same tool with
	// the same input: the agent asking for something it already had.
	Redundant int `json:"redundant_calls"`
	// Path is the tool names in call order; comparing it across samples of a
	// case shows whether the agent follows one strategy or hesitates.
	Path []string `json:"path,omitempty"`
}

// ToolStat is the per-tool breakdown, ordered by calls (descending) then name.
type ToolStat struct {
	Name      string  `json:"name"`
	Calls     int     `json:"calls"`
	Errors    int     `json:"errors"`
	ErrorRate float64 `json:"error_rate"`
	// OutputBytes is what the tool returned to the agent, summed over its calls.
	OutputBytes int `json:"output_bytes"`
}

// Tokens is the run's token usage. Source says where it comes from: "harness"
// (what the harness reported for the run) or "proxy" (summed from the captured
// API responses, used when the harness reported nothing).
type Tokens struct {
	Input      int64  `json:"input"`
	Output     int64  `json:"output"`
	CacheRead  int64  `json:"cache_read"`
	CacheWrite int64  `json:"cache_write"`
	Total      int64  `json:"total"`
	Source     string `json:"source"`
}

// Size measures what went in and out, in bytes unless noted.
type Size struct {
	ToolInput     int   `json:"tool_input_bytes"`         // arguments the agent sent to tools
	ToolOutput    int   `json:"tool_output_bytes"`        // what tools returned to the agent
	AnswerChars   int   `json:"answer_chars"`             // runes in the final answer
	RequestBytes  int64 `json:"request_bytes,omitempty"`  // API requests, when captured
	ResponseBytes int64 `json:"response_bytes,omitempty"` // API responses, when captured
}

// API describes the model API requests captured by the proxy.
type API struct {
	Requests int     `json:"requests"`
	Failed   int     `json:"failed"` // transport errors and HTTP status >= 400
	Latency  Latency `json:"latency_ms"`
	TTFB     Latency `json:"ttfb_ms"`
	// OutputTokens per response, for the requests whose usage could be read.
	OutputTokens *Spread `json:"output_tokens_per_response,omitempty"`
}

// Latency summarizes a set of durations in milliseconds.
type Latency struct {
	Total float64 `json:"total"`
	Mean  float64 `json:"mean"`
	P50   float64 `json:"p50"`
	P95   float64 `json:"p95"`
	Max   float64 `json:"max"`
}

// Spread summarizes a set of counts.
type Spread struct {
	Responses int     `json:"responses"`
	Mean      float64 `json:"mean"`
	Max       int64   `json:"max"`
}

// Compute derives the metrics of t.
func Compute(t trace.Trace) Metrics {
	m := Metrics{CaseID: t.CaseID, Harness: t.Harness, DurationMs: t.DurationMs}

	byTool := map[string]*ToolStat{}
	seenSkill := map[string]bool{}
	seenCall := map[string]bool{}
	for _, s := range t.Steps {
		switch s.Kind {
		case trace.StepThinking:
			m.Tools.Thinking++
		case trace.StepToolCall:
			c := s.Tool
			m.Tools.Calls++
			m.Tools.Path = append(m.Tools.Path, c.Name)
			key := c.Name + "\x00" + string(c.Input)
			if seenCall[key] {
				m.Tools.Redundant++
			}
			seenCall[key] = true
			st := byTool[c.Name]
			if st == nil {
				st = &ToolStat{Name: c.Name}
				byTool[c.Name] = st
			}
			st.Calls++
			if c.IsError {
				m.Tools.Errors++
				st.Errors++
			}
			if c.Skill != "" && !seenSkill[c.Skill] {
				seenSkill[c.Skill] = true
				m.Tools.Skills = append(m.Tools.Skills, c.Skill)
			}
			st.OutputBytes += len(c.Output)
			m.Size.ToolInput += len(c.Input)
			m.Size.ToolOutput += len(c.Output)
		}
	}
	m.Tools.ErrorRate = rate(m.Tools.Errors, m.Tools.Calls)
	for _, st := range byTool {
		st.ErrorRate = rate(st.Errors, st.Calls)
		m.Tools.ByTool = append(m.Tools.ByTool, *st)
	}
	sort.Slice(m.Tools.ByTool, func(i, j int) bool {
		a, b := m.Tools.ByTool[i], m.Tools.ByTool[j]
		if a.Calls != b.Calls {
			return a.Calls > b.Calls
		}
		return a.Name < b.Name
	})

	m.Size.AnswerChars = utf8.RuneCountInString(t.Output)
	m.Tokens = tokens(t)
	m.API = api(t.Requests, &m.Size)
	if c := t.Context; c != nil {
		m.Context = &Context{Tokens: c.Tokens, SystemBytes: c.SystemBytes, MessageBytes: c.MessageBytes,
			Tools: c.Tools, ToolBytes: c.ToolBytes, SkillBytes: c.SkillBytes, Skills: c.Skills}
	}
	return m
}

func tokens(t trace.Trace) *Tokens {
	u, source := t.Usage, "harness"
	if u == nil {
		var sum trace.Usage
		found := false
		for _, r := range t.Requests {
			if r.Usage == nil {
				continue
			}
			found = true
			sum.InputTokens += r.Usage.InputTokens
			sum.OutputTokens += r.Usage.OutputTokens
			sum.CacheReadTokens += r.Usage.CacheReadTokens
			sum.CacheWriteTokens += r.Usage.CacheWriteTokens
		}
		if !found {
			return nil
		}
		u, source = &sum, "proxy"
	}
	return &Tokens{Input: u.InputTokens, Output: u.OutputTokens, CacheRead: u.CacheReadTokens, CacheWrite: u.CacheWriteTokens, Total: u.Total(), Source: source}
}

func api(reqs []trace.Request, size *Size) *API {
	if len(reqs) == 0 {
		return nil
	}
	a := &API{Requests: len(reqs)}
	var dur, ttfb []float64
	var out, outMax int64
	var withUsage int
	for _, r := range reqs {
		if r.Error != "" || r.Status >= 400 {
			a.Failed++
		}
		dur = append(dur, r.DurationMs)
		ttfb = append(ttfb, r.TTFBMs)
		size.RequestBytes += r.RequestBytes
		size.ResponseBytes += r.ResponseBytes
		if r.Usage != nil {
			withUsage++
			out += r.Usage.OutputTokens
			outMax = max(outMax, r.Usage.OutputTokens)
		}
	}
	a.Latency, a.TTFB = latency(dur), latency(ttfb)
	if withUsage > 0 {
		a.OutputTokens = &Spread{Responses: withUsage, Mean: float64(out) / float64(withUsage), Max: outMax}
	}
	return a
}

func latency(xs []float64) Latency {
	s := append([]float64(nil), xs...)
	sort.Float64s(s)
	var total float64
	for _, x := range s {
		total += x
	}
	return Latency{Total: total, Mean: total / float64(len(s)), P50: percentile(s, 50), P95: percentile(s, 95), Max: s[len(s)-1]}
}

// percentile uses the nearest-rank method on sorted s.
func percentile(s []float64, p float64) float64 {
	rank := int(math.Ceil(p / 100 * float64(len(s))))
	return s[max(rank, 1)-1]
}

func rate(n, of int) float64 {
	if of == 0 {
		return 0
	}
	return float64(n) / float64(of)
}
