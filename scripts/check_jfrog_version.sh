#!/usr/bin/env bash

set -euo pipefail

REPO_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BASE_URL="${JFROG_BASE_URL:-${JFROG_ARTIFACTORY_BASE_URL:-}}"
ORGANIZATION="${JFROG_ORGANIZATION:-}"

repos=()
versions=()
base_path=""
component=""

usage() {
  cat <<'EOF'
Usage:
  check_jfrog_version.sh --base-path <path> --component <artifact> <version>...
  check_jfrog_version.sh --repo <repo> --base-path <path> --component <artifact> <version>...
  check_jfrog_version.sh --organization <org> --base-path <path> --component <artifact> <version>...

Defaults:
  repos: maven-dev-fphi, maven-snapshot-fphi, maven-pro-fphi
  base-url: use --base-url, or derive it from --organization / JFROG_ORGANIZATION

Examples:
  check_jfrog_version.sh \
    --base-path org/example/sdk \
    --component my-widget \
    1.2.3

  check_jfrog_version.sh \
    --organization my-company \
    --base-path org/example/sdk \
    --component my-widget \
    1.2.3

  check_jfrog_version.sh \
    --repo spm-dev-fphi \
    --repo spm-pro-fphi \
    --base-path WIDGET \
    --component MyWidget \
    1.2.3
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    -h|--help)
      usage
      exit 0
      ;;
    --repo)
      repos+=("$2")
      shift 2
      ;;
    --repo=*)
      repos+=("${1#*=}")
      shift
      ;;
    --organization)
      ORGANIZATION="$2"
      shift 2
      ;;
    --organization=*)
      ORGANIZATION="${1#*=}"
      shift
      ;;
    --base-path)
      base_path="$2"
      shift 2
      ;;
    --base-path=*)
      base_path="${1#*=}"
      shift
      ;;
    --component)
      component="$2"
      shift 2
      ;;
    --component=*)
      component="${1#*=}"
      shift
      ;;
    --base-url)
      BASE_URL="$2"
      shift 2
      ;;
    --base-url=*)
      BASE_URL="${1#*=}"
      shift
      ;;
    --)
      shift
      while [[ $# -gt 0 ]]; do
        versions+=("$1")
        shift
      done
      ;;
    -*)
      echo "Unknown option: $1" >&2
      usage >&2
      exit 2
      ;;
    *)
      versions+=("$1")
      shift
      ;;
  esac
done

if [[ -z "$base_path" || -z "$component" || ${#versions[@]} -eq 0 ]]; then
  usage >&2
  exit 2
fi

if [[ ${#repos[@]} -eq 0 ]]; then
  repos=(maven-dev-fphi maven-snapshot-fphi maven-pro-fphi)
fi

if [[ -z "$BASE_URL" && -n "$ORGANIZATION" ]]; then
  BASE_URL="https://${ORGANIZATION}.jfrog.io/artifactory"
fi

if [[ -z "$BASE_URL" ]]; then
  echo "Missing base URL. Use --base-url, or set --organization / JFROG_ORGANIZATION, or export JFROG_BASE_URL / JFROG_ARTIFACTORY_BASE_URL." >&2
  exit 2
fi

if [[ -z "${USERNAME_ARTIFACTORY:-}" || -z "${TOKEN_ARTIFACTORY:-}" ]]; then
  echo "Missing USERNAME_ARTIFACTORY or TOKEN_ARTIFACTORY." >&2
  exit 2
fi

cd "$REPO_DIR"

if [[ ! -x "./jfrog-artifacts-tui" ]]; then
  go build -o jfrog-artifacts-tui ./cmd/jfrog-artifacts-tui
fi

found_any=false
query_error=false

for repo in "${repos[@]}"; do
  set +e
  output="$(
    ./jfrog-artifacts-tui \
      --base-url "$BASE_URL" \
      check-version \
      --repo "$repo" \
      --base-path "$base_path" \
      --component "$component" \
      "${versions[@]}" 2>&1
  )"
  rc=$?
  set -e

  printf '%s\n' "$output"

  if [[ $rc -eq 0 ]]; then
    found_any=true
  elif [[ $rc -ge 2 ]]; then
    query_error=true
  fi
done

if [[ "$found_any" == true ]]; then
  exit 0
fi
if [[ "$query_error" == true ]]; then
  exit 3
fi
exit 1
