#!/usr/bin/env bash
set -euo pipefail
source "$(dirname "${BASH_SOURCE[0]}")/../../fixtures/scaffold-lib.sh"
scaffold_textkit "$(dirname "${BASH_SOURCE[0]}")/overlay"
