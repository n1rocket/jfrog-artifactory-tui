# jfrog-artifactory-tui

[English](README.md) | [Espanol](README.es.md)

`jfrog-artifactory-tui` is a terminal UI for managing JFrog Artifactory: browse repositories, search artifacts, inspect metadata, and run common actions quickly, safely, and in an automation-friendly workflow from the command line.

## Quick Start

```bash
# 1) Set credentials
export USERNAME_ARTIFACTORY="your-user"
export TOKEN_ARTIFACTORY="your-token"

# 2) Build
go build -o jfrog-artifacts-tui ./cmd/jfrog-artifacts-tui

# 3) Run
./jfrog-artifacts-tui --base-url "https://<your-org>.jfrog.io/artifactory"
```

Alternative local setup:

```bash
cp scripts/dev-env.sh.example scripts/dev-env.sh
${EDITOR:-vi} scripts/dev-env.sh
source scripts/dev-env.sh
```

## Requirements

- Go 1.22+
- JFrog user and token with read permissions

## Install to PATH (macOS/Linux)

```bash
./scripts/install.sh
jfrog-artifacts-tui --base-url "https://<your-org>.jfrog.io/artifactory"
```

## CLI Options

- `--base-url`: Artifactory base URL (required)
- `--allow-delete`: enables deletion flows (default is read-only mode)
- `--log-file`: log file path (required with `--debug`)
- `--debug`: enables debug logs (requires `--log-file`)

## CLI Subcommands

The binary still launches the TUI by default, but it now also exposes non-interactive commands:

```bash
# Check one or more versions
./jfrog-artifacts-tui --base-url "https://<your-org>.jfrog.io/artifactory" \
  check-version \
  --repo maven-dev-fphi \
  --base-path org/example/sdk \
  --component my-widget \
  1.2.3 1.2.4

# Delete one or more versions and verify they are gone
./jfrog-artifacts-tui --base-url "https://<your-org>.jfrog.io/artifactory" \
  delete-version \
  --allow-delete \
  --repo maven-dev-fphi \
  --base-path org/example/sdk \
  --component my-widget \
  --yes \
  1.2.3
```

Notes:

- `check-version` prints one line per version with `status="exists"` or `status="missing"`.
- `delete-version` prints `status="deleted"` when the delete finishes and the version is no longer present.
- `delete-version` requires both `--allow-delete` and `--yes`.
- Exit codes are automation-friendly:
  - `0`: everything succeeded
- `1`: at least one version is missing or a delete did not complete
- `2`: usage or configuration error
- `3`: Artifactory query error

## JFrog Workflow

Recommended wrapper for exact version checks:

```bash
./scripts/check_jfrog_version.sh \
  --base-path org/example/sdk \
  --component my-widget \
  1.2.3
```

SPM example:

```bash
./scripts/check_jfrog_version.sh \
  --repo spm-dev-fphi \
  --repo spm-pro-fphi \
  --base-path WIDGET \
  --component MyWidget \
  1.2.3
```

Notes:

- If you do not pass `--repo`, the script checks `maven-dev-fphi`, `maven-snapshot-fphi`, and `maven-pro-fphi`.
- Pass the base URL with `--base-url` or through `JFROG_BASE_URL` / `JFROG_ARTIFACTORY_BASE_URL`.
- You can also pass `--organization <org>` or export `JFROG_ORGANIZATION=<org>` to derive `https://<org>.jfrog.io/artifactory`.
- For Maven, `--base-path` is the group converted to a path.
- For SPM, `--base-path` is usually `WIDGET`.
- The script exits with `0` if the version exists in at least one queried repository.

## Configure Organization

There are three ways to provide the organization:

1. By flag:

```bash
./scripts/check_jfrog_version.sh \
  --organization my-company \
  --base-path org/example/sdk \
  --component my-widget \
  1.2.3
```

2. By environment variable:

```bash
export JFROG_ORGANIZATION="my-company"
./scripts/check_jfrog_version.sh \
  --base-path org/example/sdk \
  --component my-widget \
  1.2.3
```

3. By full base URL:

```bash
export JFROG_BASE_URL="https://my-company.jfrog.io/artifactory"
./scripts/check_jfrog_version.sh \
  --base-path org/example/sdk \
  --component my-widget \
  1.2.3
```

Priority:

- `--base-url`
- `JFROG_BASE_URL` or `JFROG_ARTIFACTORY_BASE_URL`
- `--organization`
- `JFROG_ORGANIZATION`

## Codex Skill

The repo includes a CLI-only Codex skill at:

```text
codex-skills/jfrog-version-check
```

Install it with:

```bash
./scripts/install_codex_skill.sh
```

This copies the skill to:

```text
${CODEX_HOME:-$HOME/.codex}/skills/jfrog-version-check
```

The skill uses CLI only, not the TUI, and delegates to:

```bash
./scripts/check_jfrog_version.sh
```

The installed `jfrog-version-check` skill can define a default organization. You can override it with `JFROG_ORGANIZATION` or `--organization`.

## TUI Controls

Home screen:

- `q` or `Esc`: quit
- `TAB`: switch focus between repositories and preview
- `↑` / `↓` or `k` / `j`: navigate
- `PageUp` / `PageDown`: fast scroll
- `f`: filter repositories by name (substring)
- `p`: filter artifacts by path/name (space-separated terms are ANDed)
- `r`: refresh repositories and preview
- `y`: copy selected URL
- `o`: open selected URL in browser
- `SPACE` (preview focus): mark/unmark derived version from selected artifact
- `a` (preview focus): mark all derivable versions from current preview filter
- `c`: clear preview marks for selected repository
- `b`: show bulk summary using preview marks
- `d`: show bulk summary from all current preview results
- `Enter`: open repository root from repository focus, or open derived `Repo + Path` from preview focus

Browser screen:

- `H`: go back to Home
- `TAB`: switch focus between components, versions, and files
- `↑` / `↓` or `k` / `j`: navigate
- `PageUp` / `PageDown`: fast scroll
- `p`: go to path (editable)
- `g`: go to root
- `[` / `]`: back/forward path history
- `RIGHT` (or `l`): enter selected folder
- `LEFT` (or `u` / `Backspace`): go one level up
- `/`: filter active panel (components/versions/files)
- `r`: refresh listing
- `Enter`: load/reload files for selected version
- `y`: copy selected URL
- `o`: open selected URL in browser
- `SPACE` in Components: mark/unmark component
- `SPACE` in Versions: mark/unmark selected version
- `m`: mark/unmark selected component
- `v`: mark/unmark selected version
- `a`: mark everything currently filtered in active panel
- `c`: clear marks
- `s`: smart mark versions (examples: `age>30`, `keep=5`, `re=^1\\.`; optional `scope=all`)
- `b`: open bulk summary
- Bulk summary `x`: export plan to `.json` or `.csv`
- Bulk summary `SPACE`: remove selected item from plan
- Bulk summary `Enter`: continue to confirmation and delete (requires `--allow-delete`)
- `d`: delete only selected version (requires confirmation and `--allow-delete`)

## Dates (created/modified)

The UI shows:

- `c:` creation date (`created`)
- `m:` last update date (`modified`)

## Quick Troubleshooting

If you see `No components found`, run:

```bash
./jfrog-artifacts-tui --base-url "https://<your-org>.jfrog.io/artifactory" --debug --log-file /tmp/jfrog-artifacts-tui.log
tail -n 100 /tmp/jfrog-artifacts-tui.log
```

The log includes requested URLs, repo/path inputs, and Artifactory responses.

## Safe Delete Confirmation

Run with `--allow-delete` to enable delete actions.

When deleting with `d`, type exactly:

```text
BORRAR <component>/<version>
```

If a repository name looks like `dev` or `pro`, an extra `confirmar` step is requested.

## Optional Helper Script

```bash
./jfrog-remove-version.sh \
  --base-url "https://<your-org>.jfrog.io/artifactory" \
  --repo maven-dev-fphi \
  --base-path org/example/sdk \
  --component my-widget \
  --yes \
  1.2.3
```

Check helper:

```bash
./scripts/check_jfrog_version.sh \
  --base-path org/example/sdk \
  --component my-widget \
  1.2.3
```

## Roadmap

See `ROADMAP.md`.
