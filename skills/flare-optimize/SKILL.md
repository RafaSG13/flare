---
name: flare-optimize
description: Use when asked to optimize, tune, slim down or compare a coding-agent harness setup (skills, AGENTS.md or CLAUDE.md, prompts, model, effort, harness flags) with measured evidence. Runs Flare experiments, reads the evidence, changes one thing at a time and keeps a change only when Flare says it is better.
---

# Optimize a harness with Flare

Flare runs an experiment (cases with evaluators) through a harness, scores every sample from 0 to 1, and tells you whether a change is better, worse or not settled yet. Your job: find what to change from the evidence, change one thing, measure, and keep it only if the data says so.

## Before you start

Agree with the user, and write down, these four things. Ask for any you cannot find:

- **Binary**: `flare`, or `./bin/flare` after `make build` in the Flare repository.
- **Experiment**: an experiment file whose cases are tagged `train` and `holdout`. You tune on `train` and confirm on `holdout`. Never look at holdout results while you are choosing a change.
- **Harness configuration**: harness, model, effort, extra flags.
- **Spending limits**: a token cap per run (`-max-tokens`) and a cap for the whole session. With no limit given, use `-max-tokens 1500000` per run and at most 6 candidates.

What you may change:
- Files inside the experiment's `workdir` template: project skills, `AGENTS.md` or `CLAUDE.md`, settings.
- Harness flags, with `-arg` (`-arg --no-skills`, for example).
- `-model` and `-effort`.

Never touch the user's global configuration (`~/.claude`, `~/.omp`, `~/.pi`) without asking.

Never edit the experiment, its evaluators or its cases to make a candidate pass. That is grading your own exam.

## Runs take minutes

`flare run` starts a real agent for every sample. Run it in the background with a long timeout, or as a background job, and wait for it. Do not poll it in a loop. Every run directory must be new; `flare run` refuses to overwrite one.

## The loop

Use one directory for the session, for example `runs/`, and one journal: `runs/journal.jsonl`.

### 1. Baseline, once

```sh
flare run -harness <h> -model <m> -effort <e> -tag train -budget 30 -max-tokens 1500000 -label base -out runs/base <experiment>
```

### 2. Diagnose, then write one hypothesis

```sh
flare report -format json runs/base
flare skills <workdir>/.claude/skills        # also .omp/skills or .pi/skills, as the harness uses
flare skills runs/base/<case>.1.trace.json   # the skills the harness actually advertised
```

Read the findings and pick the one with the most evidence. Read the traces (`runs/base/<case>.<k>.trace.json`) of the samples involved: they show the tool calls, the skills loaded and the answer.

| finding | what it usually means | changes worth trying |
|---|---|---|
| `skill-overlap`, `skill-duplicate` | two skills claim the same requests | make each description say when to use it and when not to; merge the two; remove the weaker one |
| `skill-choice`, `skill-mix` | the model hesitates between skills | the same, aimed at the skills it named |
| `skills-advertised`, `context-gap` | a heavy preamble on every request | remove skills or instructions this work never needs |
| `redundant-calls`, `divergent-paths` | the agent has no clear way to do the task | state the expected procedure in `AGENTS.md` or in the skill |
| `tool-failures` (permission denials, for example) | the environment gets in the way | flags or settings, such as `-auto-approve` |
| `evaluator-failed`, `flaky` | the agent gets it wrong, or only sometimes | instructions about format or method |

Write the hypothesis in one sentence that names the evidence, for example: "greeter and welcomer overlap (skill-overlap 0.75) and use-skill-crowded loads welcomer in 2 of 4 samples; scoping welcomer's description to non-pirate greetings should make the choice stable."

### 3. Candidate: one change, same configuration otherwise

Copy the workdir template and make the change there. The experiment points at its own workdir, so also copy the experiment file into your session directory with `workdir` pointing at the copy. Leave everything else as it is.

```sh
flare run <same flags as the baseline> -tag train -budget 30 -max-tokens 1500000 -vs runs/base -label "<short name of the change>" -out runs/cand-1 <experiment copy>
```

`-vs runs/base` stops sampling as soon as the difference to the baseline is settled.

### 4. Decide with `flare compare`

```sh
flare compare -journal runs/journal.jsonl -note "<the hypothesis>" runs/base runs/cand-1
```

| exit code | decision | what to do next |
|---|---|---|
| 0 | adopt | the score is higher, or the same with fewer tokens; go to step 5 |
| 1 | reject | discard the change; the output shows what broke, so go back to step 2 with that evidence |
| 3 | inconclusive | add the samples the output asks for, once, with `flare run -more -n <k> -out runs/cand-1 …` using the same flags, then compare again; still inconclusive means reject |
| 2 | error | fix the command; this is not a result |

The comparison output is the evidence for the next hypothesis. Read it before you choose the next change:
- the cases ordered by how much their score changed;
- the evaluators that broke or got fixed;
- the findings that appeared or disappeared;
- the per-sample means: tokens, context, tool calls, repeated calls.

### 5. Confirm on holdout before adopting

```sh
flare run <baseline flags> -tag holdout -n 3 -label base-holdout -out runs/base-holdout <experiment>
flare run <candidate flags> -tag holdout -n 3 -label cand-1-holdout -out runs/cand-1-holdout <experiment copy>
flare compare -journal runs/journal.jsonl -note "holdout check of cand-1" runs/base-holdout runs/cand-1-holdout
```

Adopt the change only if the holdout comparison is not a reject (exit code 1). Once adopted, the candidate is the new baseline: use its train run as `runs/base` from now on.

## Rules

- **One change per candidate.** With two changes you cannot tell which one helped.
- **Never repeat a comparison hoping for a different verdict.** Each extra look raises the chance of a false "better". `-more` once on an inconclusive result is the only retry.
- **Keep every attempt in the journal, rejected ones too**, with the hypothesis as `-note`.
- **Respect the spending limits.** Pass `-max-tokens` to every `flare run`. Stop when the session limit is spent.
- **Report from the journal.** When you finish, list every attempt with its hypothesis, decision, score change and token change, and the final configuration. Say which changes the user still has to apply to their real setup.
