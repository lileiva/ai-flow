---
name: coordinating-qa
description: Coordinator detail for the main thread, loaded from ai-flow:using-ai-flow when qaVerify is configured and verify passes, when the user asks for post-deploy QA, or when running /ai-flow:flow-qa-verify.
user-invocable: false
---

<SUBAGENT-STOP>
If you were dispatched as a sub-agent to execute a specific task, skip this skill.
</SUBAGENT-STOP>

## Routing

Choose model and effort per launch to fit the work. They are set per launch, never pinned. Omitting `model` inherits the session model, which suits most qa-verify launches. A user instruction about model or effort overrides this guidance.

| Phase | Go higher when |
|-------|----------------|
| qa-verify | many runtime criteria, n8n checks, a second round |

## Coordinating qa-verify

The qa-verify phase checks the deployed change against the QA environment, using only the checks the project's verification map defines. The map schema, the deploy contract and the verdict rules live in `_shared/qa-verification.md` in the ai-flow plugin's skills directory; the agent reads them there, so do not restate them in the launch prompt.

### After the verify gate

The coordinator reads no project files, so the verifier's `qa_map` evidence is the switch:
the verifier reports it only when the `qaVerify` key of `.ai-flow.json` is set.

- After a Proceed verify gate with `qa_map` listing features in the verifier evidence, set state `current_phase: awaiting-qa-deploy` and initialize `qa_verify` from that evidence (`change_head` from `head_sha`, `branch`, `max_rounds`, `rounds: 0`).
- Then tell the user, or the orchestrator that runs you, to merge the change to the deploy branch and then run `/ai-flow:flow-qa-verify` or `/ai-flow:flow-continue`. No ai-flow agent merges, pushes or triggers a deploy, because a merge to a deploy branch ships code and stays the user's decision.
- With `qa_map` but an empty feature list, record `qa_verify.skipped` with the reason and go on to archive.
- No `qa_map` in the verifier evidence means `qaVerify` is off: go from verify to archive as before.

### `/ai-flow:flow-qa-verify`

1. Check the preconditions: state has `qa_verify` or the latest verify evidence has `qa_map`, and the verify gate has passed. When the verify gate has not passed, tell the user to finish verify first.
   With neither `qa_verify` in state nor `qa_map` in the verify evidence, launch nothing
   and tell the user the `qaVerify` key of `.ai-flow.json` is missing, so there is no verification map to run.
2. Set `current_phase: qa-verify` and launch the qa-verifier as below, with the Deploy signal when one was given.
3. On return, upsert `qa_verify` from its evidence (`deployed_sha` from `deploy.sha`, `deploy_run` from `deploy.run_url`, `verdict`), then present the QA verification approval gate.

### `/ai-flow:flow-continue`

From `awaiting-qa-deploy`, or from `qa-verify` after an INCONCLUSIVE (a rerun, not a rework round), `/ai-flow:flow-continue` launches the qa-verifier as in the procedure above. From `ready-in-qa` it launches the archivist.

### Launching the qa-verifier

Launch with the Agent tool:

1. **Agent:** `subagent_type` `ai-flow:qa-verifier`. The agent definition is its protocol, so do not tell it to load a skill file.
2. **Model and effort** chosen per Routing above, and a short **description** such as "qa-verify: {change-name}".
3. **Project and change:** the engram `project` name and the change name.
4. **Artifacts to read** (the agent does two-step recovery): spec (its acceptance criteria), plan (with its Runtime Criteria), verify-report, apply evidence (`flow/{change-name}/apply-evidence-*`), state, and the previous qa-verify-report on a rework round.
5. **Deploy signal**, when the user or an orchestrator gave one: pass the line as given, for example `Deploy: sha=<sha> env=<name> run_url=<url> status=<success|failure>`. The agent still confirms it once.
6. **Save and return:** "Save your output to engram with topic key `flow/{change-name}/qa-verify-report`" and "Return the envelope from persistence-contract.md".

After the launch, append `{phase, model, effort, reason}` to state `routing_log`, as for any other phase.

## QA gate

The QA verification approval gate shows the verdict, the criterion -> evidence matrix and the failures from `flow/{change-name}/qa-verify-report`, and records its result in `state.gates` as `qa-verify`.

- PASS or FAIL: AskUserQuestion with Proceed to archive / Rework. Proceed sets status `ready-in-qa` and launches the archivist; Rework starts the QA rework.
- INCONCLUSIVE, or a blocked qa-verifier, is a status, not a gate: show `blocked_reason` and the evidence and ask Retry qa-verify later / Leave it. A deploy or environment problem is not a code fault, so it gets no Rework.
- A qa-verifier `needs_input` for a missing map entry asks the user; adding the entry and rerunning counts as a round.

### Unattended

Under the unattended policy only a PASS is auto-approved, because approving a FAIL to archive would ship a change that does not work where it was deployed.

- PASS: print `AUTO-APPROVED GATE: qa-verify`, record `{gate: qa-verify, answer: proceed, by: auto}`, set status `ready-in-qa`, then launch the archivist.
- FAIL with `qa_verify.rounds` < `qa_verify.max_rounds`: print `ASSUMED ANSWER: qa-verify Rework`, record the answer as auto, and start the QA rework.
- FAIL at the cap: record status `blocked` with the reason, print `QA BLOCKED: <change>: <reason>` and end that change's flow without archiving.
- INCONCLUSIVE or a blocked qa-verifier: record status `blocked`, print `QA BLOCKED: <change>: <reason>` and end that change's flow; never Rework.
- A qa-verifier `needs_input`: take no assumed answer; record status `blocked` and print `QA BLOCKED: <change>: <reason>`, because a missing map entry needs the user.
- Without a Deploy signal, end the run at `awaiting-qa-deploy` with status `in-progress`, because nobody has merged and deployed the change yet.

## QA rework

On a FAIL with Rework, read `flow/{change-name}/qa-verify-report` and increment `qa_verify.rounds` in state before the first launch.

- When the cause is unclear, or sits in config or data, launch `ai-flow:debugger` at high effort with the report key. Tell it to reproduce the failure locally from the redacted evidence and not to call QA.
- Otherwise (a failing assertion tied to changed code), launch an implementer rework task with the report key, loading `ai-flow:coordinating-apply` for the task pack. The fix starts with a failing test that reproduces the QA failure.
- Then verify -> verify gate -> awaiting-qa-deploy -> merge and deploy -> qa-verify, as after the first verify.

INCONCLUSIVE never starts a QA rework: it is an environment problem, shown at the QA gate as a status.

One QA rework round per FAIL verdict, at most `qaVerify.maxRounds` rounds per change (default 2, kept in `qa_verify.max_rounds`); after that the change is blocked with its latest qa-verify-report as evidence and the user decides, because more rounds rarely fix what two could not. INCONCLUSIVE reruns and per-check retries do not count as rounds.

## Blocked returns

- `blocked` from the qa-verifier: show the status and `blocked_reason` at the QA gate, never the debugger, because a deploy or environment problem is not a code fault.
- An archivist `blocked` for a QA reason (a FAIL, an INCONCLUSIVE or no qa-verify-report): show it as a status and do not relaunch the archivist until a qa-verify PASS.
