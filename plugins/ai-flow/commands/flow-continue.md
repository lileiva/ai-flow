---
description: Resume a change from where it left off by recovering state from engram
disable-model-invocation: true
---

# Continue Change

Load ai-flow:using-ai-flow (skip if it is already loaded) and coordinate on the main thread: you launch each phase agent yourself, and no agent launches another.

Resume the change named "$ARGUMENTS" from the last completed phase.

Execute these steps:

1. **Search engram** for `flow/$ARGUMENTS/state` to recover DAG state.
   If no state is found in engram:
   a. Search for individual artifacts: `flow/$ARGUMENTS/proposal`, `flow/$ARGUMENTS/spec`, etc.
   b. Reconstruct state from whichever artifacts exist
   c. If NO artifacts exist at all, inform the user: "No state found for change '$ARGUMENTS'. Use `/ai-flow:flow-new $ARGUMENTS` to start a new change."
2. Identify which phases are complete and which artifacts exist.
3. Determine the **next pending phase** in the dependency chain:
   - No proposal → launch `proposer`
   - Proposal but no spec/design → launch `specifier` and `designer` in parallel
   - Spec + design but no plan → launch `planner`
   - Plan but incomplete apply → launch `implementer` for the next batch
   - Apply complete but no verify → launch `verifier`
   - Verify PASS and state `awaiting-qa-deploy` (or `qa-verify` after an INCONCLUSIVE) → launch `qa-verifier`
   - Verify PASS without `qa_verify`, or QA PASS → launch `archivist`
4. Present the recovered state to the user and confirm before launching.
