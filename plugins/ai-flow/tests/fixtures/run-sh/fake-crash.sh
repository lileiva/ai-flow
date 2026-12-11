#!/usr/bin/env bash
# Fixture for run-sh.test.mjs: a suite that prints 25 numbered lines and dies without a summary.
for i in $(seq 1 25); do echo "line $i"; done
exit 3
