#!/usr/bin/env bash

set -euo pipefail

REPO_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$REPO_DIR"

echo "Building jfrog-artifacts-tui..."
go build -o jfrog-artifacts-tui ./cmd/jfrog-artifacts-tui

INSTALL_DIR="${HOME}/.local/bin"
mkdir -p "$INSTALL_DIR"

cp -f jfrog-artifacts-tui "${INSTALL_DIR}/jfrog-artifacts-tui"
chmod +x "${INSTALL_DIR}/jfrog-artifacts-tui"

echo "Installed: ${INSTALL_DIR}/jfrog-artifacts-tui"
echo
echo "If needed, add to PATH:"
echo "  export PATH=\"${INSTALL_DIR}:\$PATH\""

