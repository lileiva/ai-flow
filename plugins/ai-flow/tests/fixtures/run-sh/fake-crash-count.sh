#!/usr/bin/env bash
# Fixture for run-sh.test.mjs: counts its invocations in $AIFLOW_TEST_COUNTER_FILE, then crashes without a summary.
echo run >>"$AIFLOW_TEST_COUNTER_FILE"
exit 3
