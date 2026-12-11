#!/usr/bin/env bash
# Single test entrypoint for the ai-flow plugin (REQ-001, REQ-002).
# Runs: claude plugin validate (plugin + marketplace), the node:test structure suite, the evals tooling suite.
# Every step runs even if an earlier one fails. Exit 0 only if every step passed, each suite executed at
# least its floor and the total executed count is >= MIN_EXECUTED. The last line is always
# `executed: N passed: P failed: F (...)`.
#
# Requirements: node >= 20 (the evals tooling suite needs Node 26: `nvm use 26`), claude CLI >= 2.1.301.
#
# User opt-out:
#   AIFLOW_TESTS_SKIP_VALIDATE=1 skip `claude plugin validate` (reported as SKIPPED, never counted as passed)
# Self-test overrides (used by tests/structure/run-sh.test.mjs only; do not lower the floor elsewhere):
#   AIFLOW_TESTS_STRUCTURE_GLOB  space-separated globs, relative to the repo root or absolute
#   AIFLOW_TESTS_EVALS_CMD       command for the evals tooling step
#   AIFLOW_TESTS_MIN_STRUCTURE   structure-suite floor (default 860: 90% of the 964 structure tests at 4.10.0,
#                                rounded down to a multiple of 10, never below 750; catches a suite that ran no tests)
#   AIFLOW_TESTS_MIN_EVALS       evals-suite floor (default 530: 90% of the 597 evals tests at 4.9.0,
#                                rounded down to a multiple of 10)
#   AIFLOW_TESTS_MIN_EXECUTED    total executed-test floor (default: the sum of the suite floors)
# A suite more than 15% above its floor prints a stale-floor NOTE (raise the default here); 0 disables a floor.
#   AIFLOW_TESTS_EVAL_CACHE_DIR  the .eval-cache dir checked for the prepare.mjs hint (default <repo>/.eval-cache)
#   AIFLOW_TESTS_KEEP_REPORTS=1  keep the per-run report dir (structure.tap, evals.out) and print `reports kept in <dir>`
#
# Each suite's summary is parsed from a report file in a per-run temp dir, not from captured output; the dir is
# removed on exit unless a suite CRASHED or AIFLOW_TESTS_KEEP_REPORTS=1.
#
# Prerequisite: `node plugins/ai-flow/evals/tooling/prepare.mjs` once (network) builds .eval-cache/. Without it
# about 47 evals tests skip and a few fail; run.sh then prints a hint naming prepare.mjs.

set -uo pipefail

# A parent node:test run (e.g. the run-sh self-test) must not suppress our own `node --test` children.
unset NODE_TEST_CONTEXT

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../../.." && pwd)"
cd "$REPO_ROOT" || exit 1

STRUCTURE_GLOB="${AIFLOW_TESTS_STRUCTURE_GLOB:-plugins/ai-flow/tests/structure/*.test.mjs}"
EVALS_CMD="${AIFLOW_TESTS_EVALS_CMD:-bash plugins/ai-flow/tests/test_evals_tooling.sh}"
MIN_STRUCTURE="${AIFLOW_TESTS_MIN_STRUCTURE:-860}"
MIN_EVALS="${AIFLOW_TESTS_MIN_EVALS:-530}"
MIN_EXECUTED="${AIFLOW_TESTS_MIN_EXECUTED:-$((MIN_STRUCTURE + MIN_EVALS))}"
EVAL_CACHE_DIR="${AIFLOW_TESTS_EVAL_CACHE_DIR:-$REPO_ROOT/.eval-cache}"

STATUS=0
EXECUTED=0
PASSED=0
FAILED=0
SUMMARY=()

summary_line() {
  echo "executed: ${EXECUTED} passed: ${PASSED} failed: ${FAILED} (structure ${STRUCTURE_N:-0}, evals ${EVALS_N:-0}, validate ${VALIDATE_N:-0})"
}

# --- node version ---
NODE_VERSION="$(node --version 2>/dev/null || echo 'none')"
NODE_MAJOR="${NODE_VERSION#v}"
NODE_MAJOR="${NODE_MAJOR%%.*}"
if ! [[ "$NODE_MAJOR" =~ ^[0-9]+$ ]] || [ "$NODE_MAJOR" -lt 20 ]; then
  echo "FAIL: node >= 20 is required (found ${NODE_VERSION})"
  summary_line
  exit 1
fi

RUN_DIR="$(mktemp -d "${TMPDIR:-/tmp}/aiflow-run.XXXXXX")" || { echo "FAIL: cannot create a report dir"; summary_line; exit 1; }
KEEP_REPORTS="${AIFLOW_TESTS_KEEP_REPORTS:-}"
cleanup_reports() {
  [ "$KEEP_REPORTS" = "1" ] || rm -rf "$RUN_DIR"
}
trap cleanup_reports EXIT

byte_count() {
  local n
  n="$(wc -c <"$1" 2>/dev/null | tr -d ' ')"
  echo "${n:-0}"
}

# Summary lines for a suite that left no summary: exit code (with the signal name when killed), report and
# stderr sizes, then the last 20 lines of each non-empty file prefixed `  | `.
crash_report() {
  local name="$1" rc="$2" report="$3" stderr="${4:-}" status="exit ${rc}" sizes file line
  [ "$rc" -gt 128 ] && status+=" signal $(kill -l $((rc - 128)) 2>/dev/null)"
  sizes="report $(byte_count "$report") bytes"
  [ -n "$stderr" ] && sizes+=", stderr $(byte_count "$stderr") bytes"
  SUMMARY+=("${name}: CRASHED (no summary) ${status}")
  SUMMARY+=("${name}: ${sizes}")
  for file in "$report" "$stderr"; do
    [ -s "$file" ] || continue
    while IFS= read -r line; do SUMMARY+=("  | ${line}"); done < <(tail -n 20 "$file")
  done
}

# Parse a node:test summary (spec `ℹ tests N` or TAP `# tests N`) from a report file and record the suite result.
# Usage: record_suite <name> <exit-status> <report-file> [<stderr-file>]; sets <NAME>_N.
record_suite() {
  local name="$1" rc="$2" report="$3" stderr="${4:-}" n p f
  n="$(grep -sE '^(#|ℹ) tests [0-9]+' "$report" | tail -1 | awk '{print $3}')"
  p="$(grep -sE '^(#|ℹ) pass [0-9]+' "$report" | tail -1 | awk '{print $3}')"
  f="$(grep -sE '^(#|ℹ) fail [0-9]+' "$report" | tail -1 | awk '{print $3}')"
  if [ -z "$n" ]; then
    crash_report "$name" "$rc" "$report" "$stderr"
    FAILED=$((FAILED + 1))
    STATUS=1
    KEEP_REPORTS=1
    n=0
  else
    EXECUTED=$((EXECUTED + n))
    PASSED=$((PASSED + ${p:-0}))
    FAILED=$((FAILED + ${f:-0}))
    if [ "$rc" -eq 0 ]; then
      SUMMARY+=("${name}: ok (${n} tests)")
    else
      SUMMARY+=("${name}: FAILED (exit ${rc}; ${f:-0} of ${n} failed)")
      STATUS=1
    fi
  fi
  # Failing test names: TAP `not ok N - name`, spec `✖ name (Xms)`.
  local line
  while IFS= read -r line; do
    [ -n "$line" ] && SUMMARY+=("FAIL [${name}] ${line}")
  done < <(grep -sE '^[[:space:]]*not ok [0-9]+ - |^✖ ' "$report" | grep -v '✖ failing tests:' \
    | sed -E 's/^[[:space:]]*not ok [0-9]+ - //; s/^✖ //; s/ \([0-9.]+ms\)$//' | sort -u)
  printf -v "$(tr '[:lower:]' '[:upper:]' <<<"$name")_N" '%s' "$n"
}

# Fail a suite that executed fewer tests than its floor; note a floor that has fallen more than 15% behind.
floor_check() {
  local name="$1" executed="$2" floor="$3"
  if [ "$executed" -lt "$floor" ]; then
    echo "FAIL: ${name} executed ${executed} is below its floor ${floor}"
    STATUS=1
  elif [ "$floor" -gt 0 ] && [ $((executed * 100)) -gt $((floor * 115)) ]; then
    echo "NOTE: ${name} floor ${floor} is stale (executed ${executed}): raise it in tests/run.sh"
  fi
}

# --- validate ---
VALIDATE_N=0
if [ "${AIFLOW_TESTS_SKIP_VALIDATE:-}" = "1" ]; then
  echo "=== validate: SKIPPED ==="
  SUMMARY+=("validate: SKIPPED (AIFLOW_TESTS_SKIP_VALIDATE=1)")
elif ! command -v claude >/dev/null 2>&1; then
  VALIDATE_N=1
  EXECUTED=$((EXECUTED + 1))
  FAILED=$((FAILED + 1))
  STATUS=1
  SUMMARY+=("validate: FAILED — claude CLI (>= 2.1.301) is required (or set AIFLOW_TESTS_SKIP_VALIDATE=1)")
else
  echo "=== validate ($(claude --version 2>/dev/null)) ==="
  for target in plugins/ai-flow .; do
    VALIDATE_N=$((VALIDATE_N + 1))
    EXECUTED=$((EXECUTED + 1))
    if claude plugin validate "$target"; then
      PASSED=$((PASSED + 1))
      SUMMARY+=("validate ${target}: ok")
    else
      FAILED=$((FAILED + 1))
      STATUS=1
      SUMMARY+=("validate ${target}: FAILED")
      SUMMARY+=("FAIL [validate] claude plugin validate ${target}")
    fi
  done
fi

# --- structure ---
echo "=== structure ==="
set -f
read -ra GLOBS <<<"$STRUCTURE_GLOB"
set +f
node --test --test-reporter=tap --test-reporter-destination="$RUN_DIR/structure.tap" "${GLOBS[@]}" 2>"$RUN_DIR/structure.err"
STRUCTURE_RC=$?
cat "$RUN_DIR/structure.tap" "$RUN_DIR/structure.err" 2>/dev/null
record_suite structure "$STRUCTURE_RC" "$RUN_DIR/structure.tap" "$RUN_DIR/structure.err"

# --- evals tooling ---
echo "=== evals ==="
bash -c "$EVALS_CMD" >"$RUN_DIR/evals.out" 2>&1
EVALS_RC=$?
cat "$RUN_DIR/evals.out"
record_suite evals "$EVALS_RC" "$RUN_DIR/evals.out"

# --- summary ---
echo "=== summary ==="
printf '%s\n' "${SUMMARY[@]}"
# W4: cache-dependent evals tests skip (reason "no .eval-cache...") or fail when prepare.mjs has not been run.
CACHE_SKIPS="$(grep -cE '(# SKIP|^﹣ .*#) no \.eval-cache' "$RUN_DIR/evals.out")"
if [ ! -d "$EVAL_CACHE_DIR" ] || [ "${CACHE_SKIPS:-0}" -gt 0 ]; then
  [ -d "$EVAL_CACHE_DIR" ] && CACHE_STATE="is incomplete" || CACHE_STATE="is missing"
  echo "NOTE: .eval-cache ${CACHE_STATE} (${CACHE_SKIPS:-0} evals tests skipped for it): run \`node plugins/ai-flow/evals/tooling/prepare.mjs\` first (once, needs network). Without it cache-dependent evals tests skip or fail and the run can miss MIN_EXECUTED."
fi
floor_check structure "$STRUCTURE_N" "$MIN_STRUCTURE"
floor_check evals "$EVALS_N" "$MIN_EVALS"
if [ "$EXECUTED" -lt "$MIN_EXECUTED" ]; then
  echo "FAIL: executed ${EXECUTED} is below MIN_EXECUTED ${MIN_EXECUTED}"
  STATUS=1
fi
[ "$KEEP_REPORTS" = "1" ] && echo "reports kept in ${RUN_DIR}"
summary_line
exit "$STATUS"
