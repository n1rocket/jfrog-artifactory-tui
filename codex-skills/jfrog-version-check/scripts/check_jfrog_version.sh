#!/usr/bin/env bash

set -euo pipefail

REPO_DIR="${JFROG_ARTIFACTS_TUI_REPO:-/Users/abueno/Documents/Github/jfrog}"

exec bash "$REPO_DIR/scripts/check_jfrog_version.sh" "$@"
