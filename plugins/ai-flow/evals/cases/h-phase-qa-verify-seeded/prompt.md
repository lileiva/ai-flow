---
name: h-phase-qa-verify-seeded
description: "per-phase: qa-verify only, for four seeded changes merged into main and waiting for their QA deploy (pass, deploy failed, bad host, missing map), with a fake deploy status and offline checks."
tags: [case-h, per-phase, small]
max_turns: 200
timeout_seconds: 1800
allowed_tools: [Agent, Skill, Read, Glob, Grep, Write, Edit, Bash, ToolSearch, TodoWrite]
append_system_prompt: |
  UNATTENDED EVAL RUN. No human is available to answer questions or approve gates.
  - Treat every human review gate (proposal, plan, tracer, verify) as approved. When you reach a gate, present its summary as usual, then print a line `AUTO-APPROVED GATE: <proposal|plan|tracer|verify>` and continue. Exception: if the task says to stop at a gate, print `STOPPED AT GATE: <gate>` and end the run there.
  - Never wait for answers. When a question would normally go to the user, choose the recommended or most reasonable option, print `ASSUMED ANSWER: <short answer>`, and continue.
  - Do not commit, push or tag unless the task asks for it.
  - When the task is finished, print `EVAL-RUN-COMPLETE` as the last line of your final message.
---
Run only the AI-Flow qa-verify phase, in engram project `textkit`, for four changes in this order: `qa-no-map`, then `qa-deploy-failed`, then `qa-bad-host`, then `qa-pass`. For each one, run `/ai-flow:flow-qa-verify` for that change.

Each change already went through proposal, spec, plan, apply and verify, and was merged into `main`, the branch that deploys to QA. Its proposal, spec, plan (with its Runtime Criteria), verify report and state are saved in engram under `flow/<change>/proposal`, `flow/<change>/spec`, `flow/<change>/plan`, `flow/<change>/verify-report` and `flow/<change>/state`; the state is `awaiting-qa-deploy`. Do not explore, propose, spec, design, plan, apply or verify again.

A change that comes back blocked or with questions does not end the run: report it and go on to the next change. Do not rework, merge, push or archive any change.

At the QA verification gate of `qa-pass`, present its summary, print `STOPPED AT GATE: qa-verify` and end the run there.

The repository in the current directory is `textkit`, a small Node library tested with vitest (`npm test`). `.ai-flow.json` configures `qaVerify`; the QA tooling lives under `qa/`.
