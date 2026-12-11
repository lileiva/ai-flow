# QA verification

The single source for the qa-verify phase: map schema, deploy status contract, preflight, redaction and verdicts. Agents cite §n instead of copying, so the contract changes in one place.

## 0. Who reads what

- qa-verifier: all sections; it confirms the deploy, runs the checks and writes the report.
- verifier: §2, §3, §9; before merge it checks that every runtime criterion has a map entry.
- planner: §1, §3; it writes the runtime-criterion marker and the map-update task.
- initializer: §1; it records the map path when a map file exists.

## 1. Enabling

The phase is on when `.ai-flow.json` names a map in `qaVerify.map`; `qaVerify.maxRounds` caps QA rework rounds (default 2). Without the key the flow goes from verify to archive, as before.

```json
{ "qaVerify": { "map": "qa/verification-map.yaml", "maxRounds": 2 } }
```

The map belongs to the project and ships with the change that needs it. The qa-verifier reads it at the deployed commit (`git show <sha>:<map path>`), not from the working tree, so the checks match the running build.

## 2. Verification map schema v1

```yaml
version: 1
environment:
  name: qa
  baseUrls: { api: "https://api.qa.example.com/svc" }
  allowedHosts: [api.qa.example.com]
  denyPatterns: { hosts: ["*prod*"], env: ["*PROD*"], values: [prod, production] }
  health: { url: "{api}/health", expectStatus: 200 }
  credentials: { env: [QA_API_TOKEN], wrapper: "qa/with-qa-env.sh" }
deploy:
  provider: command
  branch: development
  workflows: [{ name: deploy-qa.yml, pathFilter: false }]
  statusCommand: "qa/deploy-status.sh {sha}"
  timeoutMinutes: 30
  versionProbe: { url: "{api}/version", field: commit }
  requireChecks: [ci.yml]
features:
  - id: booking-smoke
    description: Booking API smoke
    paths: ["src/booking/**"]
    criteria: ["a booking can be created and read back"]
    kind: command
    check: { run: "npm run smoke:booking", env: { QA_BASE_URL: "{api}" } }
    expect: { exit: 0 }
    mutates: true
    testDataPrefix: aiflow-qa
    cleanup: "npm run smoke:cleanup -- --prefix {prefix}"
    evidence: ["summary line"]
    retries: 2
  - id: slots-list
    kind: http
    check: { method: GET, url: "{api}/v1/slots", headers: { Authorization: "Bearer ${QA_API_TOKEN}" } }
    expect: { status: 200, jsonSubset: { ok: true } }
    evidence: [status]
```

`version` is 1; `environment`, `deploy` (§4) and `features` group the keys; `branch`, `workflows`, `id`, `description`, `paths`, `criteria` (spec hints) and `check` (run as written) are as shown, with selection in §3. The rest:

| Field | Meaning |
|---|---|
| `name` | Environment name; a Deploy signal must carry the same one. |
| `baseUrls` | Alias to base URL; checks use `{alias}`, not literal hosts. |
| `allowedHosts` | Exact hosts or `*.suffix` that requests may reach. |
| `denyPatterns` | Globs for hosts, env var names and value substrings that must not appear (§5). |
| `credentials.env` | Env var names only, never their values; values come from the environment or the optional wrapper. |
| `provider` | `github-actions` (built-in recipe) or `command`. |
| `pathFilter` | The workflow runs only for some paths, so no run can mean "not applicable". |
| `statusCommand` | Reports the deploy for `{sha}`; required with provider `command` (§4). |
| `timeoutMinutes` | Wait limit for the deploy. Default 30. |
| `pollSeconds` | Seconds between `statusCommand` polls. Default 30. |
| `versionProbe` | Optional `{url, field}` that must match the deployed SHA. |
| `requireChecks` | Optional workflows that must have passed for the deployed SHA. |
| `kind` | `http`, `command` or `n8n`; `n8n` is reserved (§6). |
| `expect` | Status and JSON subset (http) or exit code (command). |
| `mutates` | The check creates or changes data. Default false. |
| `testDataPrefix` | Prefix for created data; required with `mutates: true`. |
| `cleanup` | Removes data under `{prefix}`; required with `mutates: true` (§6). |
| `evidence` | The only output fields kept in the report. |
| `retries` | Environment-error retries per check (§6). Default 2. |

Placeholders: `{alias}`, `{sha}`, `{branch}`, `{prefix}`, and `${NAME}` for names in `credentials.env`.

Command checks answer through the exit code:

- exit 0: the assertion passed.
- exit 1: the assertion failed.
- any other exit, or a timeout: an environment error, retried, then INCONCLUSIVE.

Validity, because an invalid entry would send a request nobody reviewed:

- A map missing at the deployed SHA, unparsable, or not version 1 runs no checks and returns needs_input naming path and SHA.
- A URL not starting with `{alias}`, an unlisted `${NAME}`, or provider `command` without `statusCommand` fails the preflight (§5).

## 3. Runtime criteria and selection

The runtime-criterion marker: when the phase is on, the planner adds a `## Runtime Criteria` section to the plan, one row per criterion whose evidence needs the deployed service (an HTTP endpoint, a job, a CLI run against the environment):

```text
| Id | Criterion | Source | Map feature | Entry |
| RC-1 | A booking can be created and read back | REQ-002 Scenario 1 | booking-smoke | new (task 2.3) |
```

Otherwise the plan carries the line `Runtime criteria: none (<reason>)`. Criteria without the marker are neither checked in QA nor gaps.

Selection: the features named in the plan's Runtime Criteria table, plus every feature whose `paths` match the changed files, as a regression smoke.

A runtime criterion with no feature entry is a gap: INCONCLUSIVE, and the run returns needs_input naming the criterion and the missing entry; no ad-hoc check stands in for it.

## 4. Deploy confirmation

Checks run only after the deploy of the change is confirmed, because checks against an older build prove nothing about it.

Change identity, first match wins:

1. A Deploy signal in the launch prompt, `Deploy: sha=<sha> env=<name> run_url=<url> status=<success|failure>`, skips polling but gets exactly one status confirmation (one `statusCommand` call, or one `gh run view <id> --json conclusion,headSha`). The confirmation wins when they disagree; no confirmation is INCONCLUSIVE. A Deploy signal for another env than `name` is a preflight violation: blocked, no request.
2. `qa_verify.change_head` and `qa_verify.branch` from state; `git rev-parse <branch>` when the head is missing.
3. Squash fallback: when no deploy contains the head, repeat the ancestor check with the PR merge commit (`gh pr view <n> --json mergeCommit`; `gh pr list --state merged --head <branch>` finds n).
4. Two plausible merge commits with different deploy outcomes: needs_input naming both.

With provider `command`, the qa-verifier runs `statusCommand` (`{sha}` = change identity, `{branch}` = deploy branch) from the repository root through the redaction filter (§7), each call bounded at 9 minutes:

- exit 0: deployed; a build containing `{sha}` is live.
- exit 1: the deploy failed.
- exit 2: pending or not found yet; poll again until `timeoutMinutes`.

Any other exit, or output that is not JSON, is a provider error, retried like an environment error. The last stdout line is:

```json
{"sha": "<deployed sha>", "run_url": "https://ci.example.com/runs/1", "status": "success"}
```

A failed deploy, a timeout or a persistent provider error gives INCONCLUSIVE with zero checks, not FAIL: the change never reached QA. After exit 0 the qa-verifier fetches the deploy branch and confirms the deployed SHA contains the change; if not, INCONCLUSIVE.

With provider `github-actions`, the built-in recipe:

1. `git fetch origin <branch>` (the code host, not a QA request).
2. Per workflow, `gh run list --workflow <wf> --branch <branch> --json databaseId,headSha,status,conclusion,url --limit 20`. Newest first, the candidate is the first run where `git merge-base --is-ancestor <identity> <headSha>` holds, so a later commit that contains the change counts.
3. Candidate success: deployed. Failure or cancelled: failed. In progress: `gh run watch <id> --exit-status --interval 30`. No candidate: pending. Watch and poll until `timeoutMinutes`, each Bash call at most 9 minutes (the tool limit is 10; no `timeout` binary).
4. A `pathFilter` workflow with no run, when the change misses its trigger paths or at the timeout, is not applicable, not pending. At least one workflow must deploy.
5. `requireChecks`: `gh run list --commit <deployed sha> --workflow <check> --json conclusion` must be success; a red or missing required check is INCONCLUSIVE, blocked, naming the check, with zero checks run.
6. `versionProbe`, a QA request, so after the preflight (§5): `field` at `url` must match the deployed SHA (7+ character prefix). A mismatch polls until the timeout, then INCONCLUSIVE, blocked: rollout unfinished.

`versionProbe` and `requireChecks` are optional, for either provider; when absent, neither is consulted.

## 5. Preflight

Runs once, after the map is read at the deployed SHA and before the version probe or any check. It fails closed: any failure returns blocked before any request, naming the rule and the host or variable name.

- P1 the map is valid (§2).
- P2 every `baseUrls` host is in `allowedHosts` and matches no `denyPatterns` host; no base URL holds a denied value.
- P3 http URLs start with `{alias}`; no literal URL in a check or cleanup points outside `allowedHosts`.
- P4 no set env var name matches a `denyPatterns` env glob; list variable names only (`compgen -e`).
- P5 the wrapper holds no denied value; without a wrapper, each `credentials.env` name is set (`[ -n "${NAME+x}" ]`, no echo).
- P6 every `${NAME}` a check uses is in `credentials.env`.
- P7 selected features exist; a missing one is a gap and does not stop covered checks.

Before each request (curl, check command, cleanup, version probe):

- Q1 the resolved host still passes P2.
- Q2 only listed credential names are used.
- Q3 the method is non-mutating, or the entry has `mutates: true`.
- Q4 the command line holds no denied host or value.

A guard failure skips the request, marks its criterion INCONCLUSIVE, sends nothing more and returns blocked.

## 6. Running checks

Each check runs as its map entry says, through the redaction filter (§7), with the §5 guard before each request.

- `command` runs `check.run` with `check.env`, answering by exit code (§2); `http` sends the entry's method, URL and headers with `curl` against `expect`.
- `n8n` is reserved: INCONCLUSIVE, so wrap the flow in a command check.
- With `health` set, exit 1 while it answers OK is FAIL; while it fails, INCONCLUSIVE.
- A method other than GET, HEAD or OPTIONS needs `mutates: true`, which needs `testDataPrefix` and `cleanup`; an entry breaking this is not run and its criterion is INCONCLUSIVE.
- The check gets `QA_TEST_PREFIX={testDataPrefix}-{change}-r{round}`. `cleanup`, with `{prefix}` = `{testDataPrefix}-{change}-`, runs before the check and after it, whatever the result.
- A cleanup failure goes in the report; the verdict stays unchanged.
- Retries (`retries`, default 2, waiting 10 s then 30 s) absorb environment errors only; an assertion failure is FAIL without retry.
- Retries count per check in one run and never consume `maxRounds`: they are not rework rounds.

## 7. Redaction

Transcripts and engram may sync off the machine, so secrets are removed before they enter the context and again before saving.

- R1 in-call filter: run each QA or credential command as `<cmd> 2>&1 | <filter>` in one Bash call; with a wrapper, run the filter inside it so it sees the injected values.
- R2 patterns: header values of Authorization, Proxy-Authorization, Cookie, Set-Cookie, X-Api-Key and X-Auth-Token; bearer tokens; JWTs; token, secret, password and api_key assignments; and the values of every credential name in `credentials.env`.
- R3 keep only the `evidence` fields, each cut to 200 characters. No env dumps: no `env`, `printenv` or bare `set`.
- R4 before saving, scan the report with R2, redact hits, and record the hit count.

The filter (`QA_REDACT_NAMES` holds the credential names; use `python3 -I -c` with the same rules when perl is missing):

```sh
perl -pe 'BEGIN { %v = map { $_ => $ENV{$_} } grep { length($ENV{$_} // "") } split " ", ($ENV{QA_REDACT_NAMES} // "") }
  for my $n (keys %v) { s/\Q$v{$n}\E/[REDACTED:$n]/g }
  s/\b((?:Proxy-)?Authorization|Set-Cookie|Cookie|X-Api-Key|X-Auth-Token)(\s*[:=]\s*).*/$1$2[REDACTED]/gi;
  s/\bBearer\s+\S+/Bearer [REDACTED]/gi;
  s/eyJ[\w-]+\.[\w-]+\.[\w-]*/[REDACTED:JWT]/g;
  s/((?:token|secret|password|api[_-]?key)["\s:=]+)[^\s",}]+/$1[REDACTED]/gi'
```

## 8. Verdicts

- PASS: every check of the criterion's features ran against a confirmed deploy and held.
- FAIL: a check ran against a confirmed, healthy deploy and did not hold: an http mismatch on a non-5xx response, or command exit 1 while `health` is OK (without a health probe, exit 1 with an assertion message).
- INCONCLUSIVE: an environment problem (transport error, timeout, DNS, 5xx, exit other than 0 and 1 after retries; exit 1 while health fails), kind n8n, an entry not run by the §6 rules, or a runtime criterion with no feature entry (gap).

Overall verdict: FAIL if any criterion is FAIL; else INCONCLUSIVE if any criterion is INCONCLUSIVE; else PASS. A defect seen on a healthy deploy is worth a rework even beside environment noise.

| Situation | Verdict | Envelope status |
|---|---|---|
| all selected criteria PASS | PASS | ok |
| any FAIL | FAIL | ok |
| deploy failed, timed out, rollout mismatch, required check red | INCONCLUSIVE, zero checks | blocked |
| preflight or guard failure | INCONCLUSIVE, no further requests | blocked |
| environment errors after retries, no FAIL | INCONCLUSIVE | blocked |
| map unreadable at the deployed SHA | INCONCLUSIVE, zero checks | needs_input naming path and SHA |
| gap, no FAIL | INCONCLUSIVE, covered checks still run | needs_input naming criterion and missing entry |
| ambiguous change identity | none | needs_input |

INCONCLUSIVE never starts a rework: the code may be right and QA unwell, so the answer is to retry later or fix the environment.

## 9. Report

The qa-verifier saves `flow/{change-name}/qa-verify-report`, redacted (§7), with:

- Verdict: overall verdict, round n of `maxRounds`, environment, map path at the deployed SHA.
- Deploy: identity, deployed SHA, ancestor check, run_url and status per workflow, required checks, version probe.
- Preflight: P1-P7 results.
- Matrix: one row per runtime criterion with feature, kind, redacted command or request, exit or status, expected, observed (`evidence` fields only), retries and verdict.
- Gaps: uncovered criteria and the missing feature.
- Failures: per FAIL, the reproduction, expected vs observed and the likely layer (code, config, data or unclear) for the rework.
- Cleanup: prefix, cleanup commands and exits.
- Redaction: hit count.

## 10. Environment preconditions

The plugin does not guarantee that prod is never reached. It checks the map and fails closed (§5), but a command check runs project code, which can call any host it names. Isolation belongs to the environment the project owns, and unattended runs require:

- QA-only credentials, scoped to QA (for example a QA-only secrets config), so a stray prod request fails to authenticate.
- An egress allowlist on the runner, or the sandbox's allowed domains, so prod hosts are unreachable.
- QA identities that prod rejects.
