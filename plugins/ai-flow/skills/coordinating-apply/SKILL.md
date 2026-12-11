---
name: coordinating-apply
description: Coordinator detail for the main thread, loaded from ai-flow:using-ai-flow when apply starts, when rework follows the verify gate, or when an implementer returns blocked.
user-invocable: false
---

<SUBAGENT-STOP>
If you were dispatched as a sub-agent to execute a specific task, skip this skill.
</SUBAGENT-STOP>

## Coordinating apply

Apply runs one implementer instance per task, each launched fresh from the plan. A fresh instance keeps its context small and its test-first evidence checkable.

Launch with the Agent tool: `subagent_type` `ai-flow:implementer`, with the model and effort that fit the task's difficulty. Omitting `model` inherits the session model. Raise effort (or choose a stronger model) after a blocked return or an evidence miss on that task. A user instruction about model or effort overrides this guidance. Launch one implementer per task, not per batch.

Baseline. Before the first task, run the full suite once on the untouched branch and save the result to `flow/{change}/apply-baseline`: `base_sha` (`git rev-parse HEAD`), the command, the exit code, the tests that already fail, and the executed, skipped and todo counts. A failure that predates the change is then not mistaken for a regression by an implementer or the verifier. If the baseline is red, show it to the user before the tracer, because they may want it fixed first. When the Plan approval gate passes, record state `approved_spec: {observation_id, revision}` (revision = the spec observation's revision count); a later spec edit the user approves appends `{revision, reason, gate}` to `spec_errata`.

Task pack. Each launch prompt covers exactly one task and carries:
- Project: the engram `project` name.
- Change: the change name.
- Repo: the repository path and branch.
- Task id: for example 0.6, with the plan key (`flow/{change}/plan`, plus its part keys when the plan is split).
- Cited scenarios and decisions: the spec scenarios and design decisions listed in that task.
- Test plan and regression watch: the task's two blocks copied verbatim from the plan, so the instance does not depend on finding them in a long plan.
- Constraints: what must hold and the check that proves it, not a proxy for it.
- Test command: the unit command named in the task, the regression watch command, and the full-suite command to run before the commit.
- Completed tasks: the ids already done, so the instance does not redo them.
- Baseline: the pre-existing failing tests from `flow/{change}/apply-baseline`, if any.
- TDD mode: `tdd`, or `n/a` for a task the plan marks as not testable first.
- The commit message from the task.
- "Return the tdd_evidence block" (watch.command, watch.tier, watch.result, dispositions, out_of_watch) together with the return envelope.

A task the coordinator adds (not in the plan) also carries a Reason: line: why it was added and what it unblocks.

Evidence storage. The engram `topic_key` upserts, so a single apply-progress key is overwritten by each per-task implementer. Each task's implementer therefore saves its tdd_evidence to `flow/{change}/apply-evidence-{task_id}`. Read the evidence from the handback first, and use that key as the backup when the handback lacks it.

Evidence check after each task. Mode `tdd` needs test_files, red.failing, red.after_test_write, red_before_impl and green.summary. Mode `n/a` needs na_reason and verify_command. Both modes also need watch.command, watch.tier, watch.result and dispositions. On a miss, relaunch the task once with the instruction "re-establish RED", one routing step up (higher effort than the failed attempt). A second miss is recorded as a warning and shown at the next gate.

Flaky. Ask the user to approve each tdd_evidence `flaky` entry at the next gate, before launching the verifier if verify comes first; record `gates["quarantine:{task}:{test}"]` as approved or rejected. Unattended approves none.

Watch questions. The cause of an implementer `needs_input` is its question id prefix: `watch-mismatch-` (the plan does not match the code) or `out-of-watch-` (a test outside the task's watch fails). Allow one needs_input round per task and cause. On each relaunch after one, append the launch to `routing_log` with `reason: "needs_input: {cause}"`. A second needs_input for the same task and cause, found in `routing_log`, is handled as blocked: follow the Blocked routing below, which launches the debugger. A different cause on the same task gets its own round. Tests in the apply baseline never count as out-of-watch failures. Unattended, take the recommended option and print `ASSUMED ANSWER: <id>`: "treat it as keep: fix the code" for an out-of-watch failure, "accept the implementer's proposed corrected disposition list" for a watch mismatch. Each relaunch carries the Answers block, the earlier instance's record (`out_of_watch`: changed files and failing output, or its revert note) and its amended dispositions.

The batch 0 tracer gate follows the last tracer task: present what was built and the test results, and wait for the user's answer before launching tasks from later batches.

Workspace isolation is optional: before the first task, suggest a git worktree (`superpowers:using-git-worktrees` when available, else `git worktree add ../worktree-{change-name} -b apply/{change-name}`); if the user declines or does not answer, go on.

## Blocked routing

`blocked` from an implementer: launch `ai-flow:debugger` at high effort (root-causing a stuck task is hard work) with the task id, the evidence and the apply-progress key. On debugger ok, launch a fresh implementer for that task one routing step up, with the debug artifact key. If the debugger returns blocked, send a question to the user.

`blocked` from the qa-verifier, or an archivist QA refusal: follow `ai-flow:coordinating-qa`, not the debugger.

## Attempt ledger

State `attempts` maps an attempt key to a count; only the coordinator writes it. Keys: `{task|finding}|{failing check}` (a failing test `path > name` or command) and the change key `verify|rework`. Add 1 at each implementer `blocked` return, each debugger launch and each verify rework round (to each finding key and to `verify|rework`), and log it in `routing_log` with its attempt_key.

The attempt cap is 3. At the cap, stop that key and report to the user its key, count and what each attempt tried. Unattended too, with no assumed answer: print `ATTEMPT CAP: <change>: <key>` and end the flow.

## Rework Protocol

When the user selects "Rework" at the verification gate:

1. Read the verify-report from engram to identify CRITICAL and WARNING issues.
2. For each CRITICAL issue, determine if it maps to an existing plan task or requires a new task.
3. Create a rework batch: launch the implementer agent with:
   - The original plan, spec, and design
   - A "rework" directive listing the specific issues to fix from the verify-report
   - The verify-report topic key for context
   - The instruction to check each finding against the code before fixing it (the implementer's Rework section)
4. After rework completes, re-launch the verifier (one round in the Attempt ledger).
5. Present the new verdict at the human gate.

Rework chosen at the QA verification gate follows `ai-flow:coordinating-qa`.

## Ecosystem Enhancement

If `superpowers:dispatching-parallel-agents` is available in the session context, also follow its parallel dispatch pattern for spec+design and batch execution. If `superpowers:using-git-worktrees` is available, consider using it for workspace isolation during apply phases. If `superpowers:finishing-a-development-branch` is available, follow its branch completion checklist when wrapping up a change. These complement (do not replace) the existing orchestration instructions defined above. If superpowers is not installed, the protocols in this file are the complete and self-sufficient reference.
