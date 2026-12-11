# Regression watch

Which tests a change puts at risk and what happens to each, so that no test of unchanged behaviour is edited to pass new code.

## 0. Who reads what

Explorer §2-§3, specifier §1-§2, planner §1-§3, implementer §1 and §4, verifier §1 and §5.

## 1. Dispositions

One disposition per test at risk; REQ-x names the requirement behind it.
- `keep`: behaviour unchanged; when it fails, fix the code, not the test.
- `update(REQ-x)`: old behaviour of a MODIFIED requirement. Edit the expectation, see it fail on the old code, then change the source.
- `remove(REQ-x)`: a REMOVED requirement; delete the test with it.
- `create(REQ-x)`: a new test for an ADDED or MODIFIED requirement.

A test not listed is keep (§5 rates an assertion edit to it WARNING). A test named in the spec's Old-behaviour tests takes the spec's disposition. Tests are written `path > test name` everywhere.

## 2. Test inventory

List the tests encoding each behaviour in the change area: grep the changed symbols, follow importers and re-exports to test files, and add the runner's related-tests listing if any. A behaviour without tests reads none found, with the search used.

## 3. Tiered selection

List the lowest tier you can justify for every task, whatever the suite's speed:
- tier 1: related tests, from `relatedTestsCommand` in `.ai-flow.json` with `{files}` replaced by the changed paths.
- tier 2: the transitive import graph; grep only finds its seeds.
- tier 3: the package or module.
- tier 4: the full suite.

Escalate on config, a lockfile, fixtures, conftest or setup files, snapshots, migrations, generated code, reflection, DI or dynamic imports, or very wide utilities. An empty selection is unknown, not safe: escalate.

Per stack: jest `--listTests --findRelatedTests <files>` lists without running; `vitest related --run <files>` runs; Go uses `go list -deps -test`; pytest-picked picks changed test files, not related tests; pytest-testmon needs a cold full run first.

## 4. Running the watch

- Before the first edit, read the listed tests and the code they cover, and run the watch once.
- Fix trivial drift in place and record it as an amendment in the evidence dispositions: a moved path, renamed test, command flag, test the spec names but the plan misses, or zero tests selected (widen a tier).
- A mismatch returns needs_input (`watch-mismatch-{task}`) with corrected dispositions before any edit: a listed test is missing or does not cover its claim, or an unlisted test encodes changed behaviour.
- Run the watch at every GREEN and the full suite once before the commit.
- A failure outside the watch and the apply baseline, on a test the spec does not name, returns needs_input (`out-of-watch-{task}`), recommending "treat it as keep: fix the code", after recording the changed files and failing output or reverting to the last green state. The same cause twice returns blocked.

## 5. Checking the test diff

The verifier maps tests to dispositions (amendments override the plan) and reads the test diff.
- Highest severity: a keep test with an assertion change or deleted; a test deleted, skipped or focused without an update or remove disposition or an approved quarantine (markers: verifier Test Diff Check); a watch failing on a test outside the apply baseline.
- WARNING: an update test without an assertion change or red_seen; a remove test still present; a MODIFIED or REMOVED requirement whose Old-behaviour tests were not updated or deleted; an unlisted test with an assertion change or fewer assertions; an approved quarantine; renames, parametrized tests and snapshots; a missing watch result.
