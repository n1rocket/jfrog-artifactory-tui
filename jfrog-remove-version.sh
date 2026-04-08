#!/usr/bin/env bash

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$SCRIPT_DIR"

if [[ -x "./jfrog-artifacts-tui" ]]; then
  exec "./jfrog-artifacts-tui" delete-version --allow-delete "$@"
fi

# Fallback: run from source (slower).
exec go run ./cmd/jfrog-artifacts-tui delete-version --allow-delete "$@"
