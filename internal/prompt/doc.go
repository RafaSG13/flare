// Package prompt reads what a harness put in front of the model before the
// task, from the body of an Anthropic Messages API request: the size of the
// system prompt and initial messages, the tool definitions, and the skills the
// harness advertises.
//
// Skill listings are found by their known shapes: Claude Code's "The following
// skills are available for use with the Skill tool:" list, omp's <skills>
// block of "- name: description" lines, and the <available_skills> XML of the
// Agent Skills format used by pi.
//
// Dependencies: trace.
package prompt
