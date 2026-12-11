# Engram Convention for AI-Flow

## Artifact Naming

All AI-Flow artifacts use deterministic topic keys for engram persistence:

| Artifact | Topic Key Pattern | Example |
|----------|------------------|---------|
| Project context | `flow-init/{project-name}` | `flow-init/my-app` |
| Exploration | `flow/{change-name}/explore` | `flow/auth-system/explore` |
| Brainstorm | `flow/{change-name}/brainstorm` | `flow/auth-system/brainstorm` |
| Proposal | `flow/{change-name}/proposal` | `flow/auth-system/proposal` |
| Spec | `flow/{change-name}/spec` | `flow/auth-system/spec` |
| Design | `flow/{change-name}/design` | `flow/auth-system/design` |
| Plan | `flow/{change-name}/plan` | `flow/auth-system/plan` |
| Apply baseline | `flow/{change-name}/apply-baseline` | `flow/auth-system/apply-baseline` |
| Apply progress | `flow/{change-name}/apply-progress` | `flow/auth-system/apply-progress` |
| Verify report | `flow/{change-name}/verify-report` | `flow/auth-system/verify-report` |
| QA verify report | `flow/{change-name}/qa-verify-report` | `flow/auth-system/qa-verify-report` |
| Archive report | `flow/{change-name}/archive-report` | `flow/auth-system/archive-report` |
| DAG state | `flow/{change-name}/state` | `flow/auth-system/state` |
| Lessons ledger | `flow-lessons/{project-name}` | `flow-lessons/my-app` |

Writers of the DAG state: the coordinator (the main thread, at every phase transition), the proposer (pending approval) and the archivist (archived). Each reads the current state and upserts the full document.

The state document carries, besides the phase fields: `gates` (map of gate name to approved, pending or rejected; it also holds `quarantine:{task}:{test}` answers), `pending_questions` (open_questions awaiting a user answer), `routing_log` (one entry per launch: phase, agent, model, effort, outcome), `approved_spec` (`{observation_id, revision}` of the spec, recorded when the Plan approval gate passes) and `spec_errata` (a list of `{revision, reason, gate}`, one per later spec edit the user approves). It also carries `attempts`, a map of attempt key to count (see the Attempt ledger in `ai-flow:coordinating-apply`).

The qa-verify phase runs when `.ai-flow.json` has `qaVerify`.
Then the state also carries `qa_verify`: `change_head`, `branch`, `max_rounds`, `rounds` (QA rework rounds started), `deployed_sha`, `deploy_run`, `verdict` (PASS, FAIL or INCONCLUSIVE) and `skipped` (a reason, only when nothing was selected for checking). `current_phase` gains `awaiting-qa-deploy` (verify passed, waiting for the merge and deploy); `status` gains `ready-in-qa`, recorded on a QA PASS before archive; `gates` gains `qa-verify`. The writers stay the same: the qa-verifier does not write state, it returns evidence and the coordinator upserts it.

## Return Envelope

Every sub-agent returns the envelope defined in `persistence-contract.md`; this is its field list, and the two documents must agree.

Envelope fields: `status`, `executive_summary`, `artifacts`, `next_recommended`, `risks`, `open_questions`, `blocked_reason`, `evidence`.

## Two-Step Recovery (Mandatory)

Engram search results are truncated. Always use two steps:

1. **Search**: `mem_search(query: "{topic_key}", project: "{project}")` → get observation ID
2. **Retrieve**: `mem_get_observation(id: {observation_id})` → get full content

Never trust truncated search results as complete artifacts.

## Writing Artifacts

When saving an artifact:

1. Use `mem_save` with the deterministic topic key
2. Include the `project` field (derived from project directory name)
3. Structure the content as markdown with clear sections
4. Always include a metadata header:

```
## Metadata
- **Change**: {change-name}
- **Phase**: {phase-name}
- **Created**: {ISO timestamp}
- **Status**: draft | approved | superseded
```

Engram cuts long observations short, so split an artifact above about 45,000 chars into numbered part keys before saving. The base key (`flow/{change-name}/{type}`) holds part 1 and starts with an index of every part key; the other parts go to `flow/{change-name}/{type}-part-2` ... `{type}-part-N`. End the last part with a marker line (for example `END OF PLAN`), and after saving read each part back with `mem_get_observation` and check its tail. For records that grow during a phase, prefer one key per task (as `flow/{change-name}/apply-evidence-{task_id}`) over an append-only record that outgrows the limit.

## Upsert Behavior

Saving to an existing topic key overwrites the previous content. This is intentional — each artifact has exactly one current version. The engram history preserves previous versions.

## Cross-Reference Convention

When an artifact references another artifact, use the topic key:

```
See proposal: `flow/{change-name}/proposal`
Derived from spec scenario: `flow/{change-name}/spec` → REQ-003 → Scenario 2
```
