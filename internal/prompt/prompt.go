package prompt

import (
	"encoding/json"
	"html"
	"regexp"
	"strings"

	"github.com/RafaSG13/flare/internal/trace"
)

type request struct {
	System   json.RawMessage   `json:"system"`
	Tools    []json.RawMessage `json:"tools"`
	Messages []struct {
		Content json.RawMessage `json:"content"`
	} `json:"messages"`
}

// Parse reads the context of one request body. ok is false when the body is
// not a Messages request.
func Parse(body string) (c trace.Context, ok bool) {
	var req request
	if json.Unmarshal([]byte(body), &req) != nil || len(req.Messages) == 0 {
		return trace.Context{}, false
	}
	system := texts(req.System)
	var msgs []string
	for _, m := range req.Messages {
		msgs = append(msgs, texts(m.Content)...)
	}
	for _, t := range system {
		c.SystemBytes += len(t)
	}
	for _, t := range msgs {
		c.MessageBytes += len(t)
	}
	c.Tools = len(req.Tools)
	for _, t := range req.Tools {
		c.ToolBytes += len(t)
	}
	for _, t := range append(system, msgs...) {
		skills, n := listings(t)
		c.Skills = append(c.Skills, skills...)
		c.SkillBytes += n
	}
	return c, true
}

// texts returns the text of a content value: a string or a list of blocks, of
// which only text blocks count.
func texts(raw json.RawMessage) []string {
	if len(raw) == 0 {
		return nil
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return []string{s}
	}
	var blocks []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &blocks) != nil {
		return nil
	}
	var out []string
	for _, b := range blocks {
		if b.Type == "text" && b.Text != "" {
			out = append(out, b.Text)
		}
	}
	return out
}

const claudeHeader = "The following skills are available for use with the Skill tool:"

var (
	bullet  = regexp.MustCompile(`^- ([^\s:][^\s]*): (.*)$`)
	xmlName = regexp.MustCompile(`(?s)<skill>\s*<name>(.*?)</name>\s*<description>(.*?)</description>`)
)

// listings finds the skill listings in text and returns their skills and the
// bytes they take.
func listings(text string) ([]trace.Skill, int) {
	var skills []trace.Skill
	size := 0
	if i := strings.Index(text, claudeHeader); i >= 0 {
		s, n := bullets(text[i+len(claudeHeader):])
		skills, size = append(skills, s...), size+n
	}
	for rest := text; ; {
		i := strings.Index(rest, "<skills>")
		if i < 0 {
			break
		}
		rest = rest[i+len("<skills>"):]
		block := rest
		if j := strings.Index(rest, "</skills>"); j >= 0 {
			block, rest = rest[:j], rest[j:]
		}
		s, n := bullets(block)
		skills, size = append(skills, s...), size+n
	}
	if i := strings.Index(text, "<available_skills>"); i >= 0 {
		block := text[i:]
		if j := strings.Index(block, "</available_skills>"); j >= 0 {
			block = block[:j]
		}
		for _, m := range xmlName.FindAllStringSubmatch(block, -1) {
			skills = append(skills, trace.Skill{Name: html.UnescapeString(strings.TrimSpace(m[1])), Description: html.UnescapeString(strings.TrimSpace(m[2]))})
		}
		size += len(block)
	}
	return skills, size
}

// bullets reads the "- name: description" lines at the start of text, after
// any blank lines, and stops at the first other line.
func bullets(text string) ([]trace.Skill, int) {
	var skills []trace.Skill
	size := 0
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			if len(skills) == 0 {
				continue
			}
			break
		}
		m := bullet.FindStringSubmatch(trimmed)
		if m == nil {
			break
		}
		skills = append(skills, trace.Skill{Name: m[1], Description: m[2]})
		size += len(line) + 1
	}
	return skills, size
}
