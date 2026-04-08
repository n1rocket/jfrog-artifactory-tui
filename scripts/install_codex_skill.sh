#!/usr/bin/env bash

set -euo pipefail

REPO_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SKILL_NAME="jfrog-version-check"
SOURCE_DIR="$REPO_DIR/codex-skills/$SKILL_NAME"
TARGET_ROOT="${CODEX_HOME:-$HOME/.codex}/skills"
TARGET_DIR="$TARGET_ROOT/$SKILL_NAME"

if [[ ! -d "$SOURCE_DIR" ]]; then
  echo "Skill template not found at: $SOURCE_DIR" >&2
  exit 1
fi

mkdir -p "$TARGET_ROOT"
rm -rf "$TARGET_DIR"
cp -R "$SOURCE_DIR" "$TARGET_DIR"

if [[ -d "$TARGET_DIR/scripts" ]]; then
  chmod +x "$TARGET_DIR"/scripts/*.sh
fi

echo "Installed Codex skill: $TARGET_DIR"
