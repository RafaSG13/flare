// Package evaluator defines evaluators: deterministic checks on a
// trace.Trace. There are two families: checks on the final answer
// (Trace.Output) and checks on the trace (tool calls and skills).
//
// Evaluators are built from JSON specs with Parse and are stateless, so one
// instance can be shared across cases.
//
// Dependencies: trace only.
package evaluator
