#!/usr/bin/env bash
# Fixture for run-sh.test.mjs: a suite that kills itself with SIGKILL before any summary.
echo booting
kill -KILL $$
