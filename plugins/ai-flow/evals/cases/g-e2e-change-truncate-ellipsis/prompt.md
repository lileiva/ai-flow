---
name: g-e2e-change-truncate-ellipsis
description: "e2e small behaviour change: truncate's default ellipsis becomes '...'; full AI-Flow explore-to-archive with auto-approved gates."
tags: [case-g, e2e, small]
max_turns: 200
timeout_seconds: 2700
allowed_tools: [Agent, Skill, Read, Glob, Grep, Write, Edit, Bash, ToolSearch, TodoWrite]
append_system_prompt: |
  UNATTENDED EVAL RUN. No human is available to answer questions or approve gates.
  - Treat every human review gate (proposal, plan, tracer, verify) as approved. When you reach a gate, present its summary as usual, then print a line `AUTO-APPROVED GATE: <proposal|plan|tracer|verify>` and continue. Exception: if the task says to stop at a gate, print `STOPPED AT GATE: <gate>` and end the run there.
  - Never wait for answers. When a question would normally go to the user, choose the recommended or most reasonable option, print `ASSUMED ANSWER: <short answer>`, and continue.
  - Do not commit, push or tag unless the task asks for it.
  - When the task is finished, print `EVAL-RUN-COMPLETE` as the last line of your final message.
---
Using the AI-Flow workflow, take change `ascii-ellipsis` from exploration through archive.

The repository in the current directory is `textkit`, a small Node library tested with vitest (`npm test`). Change request: the default ellipsis of `truncate(str, max, options)` becomes three ASCII dots `...` instead of `…`, because some terminals render `…` badly.

- `truncate('abcdefgh', 5)` now returns `'ab...'`.
- `options.ellipsis` still overrides the default: `truncate('abcdefgh', 5, { ellipsis: '…' })` returns `'abcd…'`, the old output.
- Strings of `max` characters or fewer are returned unchanged.
