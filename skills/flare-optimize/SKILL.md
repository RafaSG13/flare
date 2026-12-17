---
name: flare-optimize
description: Use when asked to optimize, tune, slim down or compare a coding-agent harness setup (skills, AGENTS.md or CLAUDE.md, prompts, model, effort, harness flags) with measured evidence. Runs Flare experiments, reads the evidence, changes one thing at a time and keeps a change only when Flare says it is better on cases it was not tuned on.
---

# Optimize a harness with Flare

Flare runs an experiment (cases with evaluators) through a harness, scores every sample from 0 to 1, and tells you whether a change is better, worse or not settled yet. Your job: find what to change from the evidence, change one thing, measure, and keep it only if the data says so.

The danger is overfitting: a change that raises the score of the cases you tuned on and nothing else. The protocol below has three sets of cases, a leak check, a stricter confidence level for every extra look at the data, and a final test you run once.

## Before you start

Agree with the user, and write down, these things. Ask for any you cannot find:

- **Binary**: `flare`, or `./bin/flare` after `make build` in the Flare repository.
- **Experiment**: an experiment file whose cases are tagged `train`, `validation` and `test`.
  - **train**: you tune on these.
  - **validation**: a change must not lose here before you adopt it.
  - **test**: looked at once, at the end. Never look at test results while you are choosing a change.
  - If the cases carry other tags (`holdout`, or none), run once, at the start: `flare split -out runs/experiment.json <experiment>`. It tags the cases at random (`-seed`, `-validation`, `-test`) and writes a copy where only the tags changed. Use that copy from then on.
  - Aim for at least 10 `train` cases and 4 `validation` cases, and give cases `variants` (other wordings of the prompt): the samples of a case rotate through them, so a change that only works for one wording does not pass.
- **Harness configuration**: harness, model, effort, extra flags.
- **Spending limits**: a token cap per run (`-max-tokens`) and a cap for the whole session. With no limit given, use `-max-tokens 1500000` per run and at most 6 candidates.

What you may change:
- Files inside the experiment's `workdir` template: project skills, `AGENTS.md` or `CLAUDE.md`, settings.
- Harness flags, with `-arg` (`-arg --no-skills`, for example).
- `-model` and `-effort`.

Never touch the user's global configuration (`~/.claude`, `~/.omp`, `~/.pi`) without asking.

Never edit the experiment, its evaluators, its cases or its tags to make a candidate pass. That is grading your own exam. `flare split` at the start is the only exception. Flare fingerprints the prompts and evaluators of every run, and refuses to compare, continue (`-more`) or steer (`-vs`) runs whose cases differ.

## Runs take minutes

`flare run` starts a real agent for every sample. Run it in the background with a long timeout, or as a background job, and wait for it. Do not poll it in a loop. Every run directory must be new; `flare run` refuses to overwrite one.

## The loop

Use one directory for the session, for example `runs/`, and one journal: `runs/journal.jsonl`. In the commands, `<experiment>` is the baseline experiment file and `<experiment copy>` the candidate's.

Every `flare compare -journal` is another look at the same data, so each one raises the confidence level of the next comparisons of that experiment (Bonferroni over the journal entries: 95%, 97.5%, 98.3%, …). Journal every comparison, validation and test ones too, and do not compare more than you need.

### 1. Baseline, once

```sh
flare run -harness <h> -model <m> -effort <e> -tag train -budget <5 x train cases> -max-tokens 1500000 -label base -out runs/base <experiment>
flare run <same flags> -tag validation -n 3 -label base-val -out runs/base-val <experiment>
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

Write the change in general terms. Never copy an expected answer or a prompt of any case (train, validation or test) into the workdir: that raises the score of those cases and teaches the agent nothing.

### 3. Candidate: one change, same configuration otherwise

Copy the workdir template and make the change there. The experiment points at its own workdir, so also copy the experiment file into your session directory with `workdir` pointing at the copy. Leave everything else as it is.

Check the copy for leaks before running anything:

```sh
flare leak <experiment> <experiment copy>
```

Exit 0: nothing from the cases was written into the lines you changed. Exit 1: it names the case, the file and the line. A leak is a rejection, not a warning: rewrite the change in general terms and run `flare leak` again.

Decide `-fixed-cases` now, before any result exists. Use it only when the hypothesis names the cases it attacks (say so in `-note`); then the comparison is about those cases only. Otherwise leave it off: the comparison then also asks whether the gain would hold on new cases like these, and a gain that comes from one case out of many is reported as inconclusive. Never switch it after seeing a result.

```sh
flare run <same flags as the baseline> -tag train -budget <5 x train cases> -max-tokens 1500000 -vs runs/base [-fixed-cases] -label "<short name of the change>" -out runs/cand-1 <experiment copy>
```

`-vs runs/base` stops sampling as soon as the difference to the baseline is settled at a strict level (99%), or when more samples cannot settle it because it depends on which cases are drawn.

### 4. Decide on train with `flare compare`

```sh
flare compare -journal runs/journal.jsonl [-fixed-cases] -note "<the hypothesis>" runs/base runs/cand-1
```

| exit code | decision | what to do next |
|---|---|---|
| 0 | adopt | the score is higher, or the same with fewer tokens, and no case regressed; go to step 5 |
| 1 | reject | the score is lower, or a case regressed (every candidate sample below every baseline sample); discard the change, and read what broke before the next hypothesis |
| 3 | inconclusive | if the output says "more samples will not settle it", reject; otherwise add the samples it asks for, once, with `flare run -more -n <k> -out runs/cand-1 …` using the same flags, then compare again; still inconclusive means reject |
| 2 | error | fix the command; this is not a result. Different prompts or evaluators between the runs is an error: you changed the experiment |

The comparison output is the evidence for the next hypothesis. Read it before you choose the next change:
- the cases ordered by how much their score changed;
- the evaluators that broke or got fixed;
- the findings that appeared or disappeared;
- the per-sample means: tokens, context, tool calls, repeated calls.

### 5. Validate: the change must not lose on other cases

```sh
flare run <candidate flags> -tag validation -n 3 -label cand-1-val -out runs/cand-1-val <experiment copy>
flare compare -guard -journal runs/journal.jsonl -note "validation of cand-1" runs/base-val runs/cand-1-val
```

`-guard` asks for non-inferiority: it adopts when the validation score is not lower (better or equivalent) and no case regressed. Tokens are ignored.

| exit code | what to do next |
|---|---|
| 0 | adopt the change |
| 1 | reject it, however good train looked |
| 3 | `flare run -more -n 3 -out runs/cand-1-val …` once, `flare compare -guard` again; still inconclusive means reject |

### 6. After adopting: a fresh baseline

The adopted configuration is the new baseline. Run it again from scratch on train and validation, with the same flags as step 1:

```sh
flare run <adopted flags> -tag train -budget <5 x train cases> -max-tokens 1500000 -label base-2 -out runs/base-2 <experiment copy>
flare run <adopted flags> -tag validation -n 3 -label base-2-val -out runs/base-2-val <experiment copy>
```

Never reuse the candidate's own runs as the baseline: they were chosen because they came out high, so they overstate the configuration.

### 7. Ablation, when you adopted two or more changes

Changes adopted one at a time may stop being useful once others are in. For each adopted change, make the final configuration without it and measure it:

```sh
flare run <flags of final without the change> -tag train -budget <5 x train cases> -vs runs/<final> -label "final without <change>" -out runs/abl-<change> <experiment copy without the change>
flare compare -guard -journal runs/journal.jsonl -note "ablation of <change>" runs/<final> runs/abl-<change>
```

Exit 0: the configuration is no worse without the change, so the change is not needed. Remove it and run a fresh baseline (step 6). Exit 1: it earns its place. Exit 3: keep it.

### 8. Test, once

When you stop, compare the original baseline with the final configuration on the test cases:

```sh
flare run <original flags> -tag test -n 5 -label start-test -out runs/start-test <experiment>
flare run <final flags> -tag test -n 5 -label final-test -out runs/final-test <experiment copy>
flare compare -journal runs/journal.jsonl -note "final test" runs/start-test runs/final-test
```

Report the result as it is, whatever the decision. Do not change anything and test again.

## Rules

- **One change per candidate.** With two changes you cannot tell which one helped.
- **Never repeat a comparison hoping for a different verdict.** Each extra look raises the chance of a false "better". `-more` once on an inconclusive result is the only retry.
- **Never edit tags or cases**, except with `flare split` at the start. Never edit evaluators.
- **A leak is a rejection, not a warning.** `flare leak` exit 1 means the change goes back to be rewritten.
- **Keep every attempt in the journal, rejected ones too**, with the hypothesis as `-note`.
- **Respect the spending limits.** Pass `-max-tokens` to every `flare run`. Stop when the session limit is spent.
- **Report from the journal.** When you finish, list every attempt with its hypothesis, decision, score change and token change, the test result, and the final configuration. Say which changes the user still has to apply to their real setup.
