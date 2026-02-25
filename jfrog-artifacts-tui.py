#!/usr/bin/env python3
"""
DEPRECATED.

Wrapper para mantener compatibilidad con el entrypoint antiguo en Python.
La implementacion principal esta en Go (`./jfrog-artifacts-tui`).

Nota: `--env` ya no existe. Se ignora y se reemplaza por filtros dentro de la TUI.
"""

from __future__ import annotations

import os
import sys


def _strip_deprecated_env_flag(argv: list[str]) -> tuple[list[str], bool]:
    out: list[str] = []
    dropped = False
    i = 0
    while i < len(argv):
        a = argv[i]
        if a == "--env":
            dropped = True
            i += 2  # skip value if present
            continue
        if a.startswith("--env="):
            dropped = True
            i += 1
            continue
        out.append(a)
        i += 1
    return out, dropped


def main() -> None:
    script_dir = os.path.dirname(os.path.abspath(__file__))
    os.chdir(script_dir)

    args, dropped = _strip_deprecated_env_flag(sys.argv[1:])
    if dropped:
        print("Aviso: '--env' esta obsoleto y se ignora. Usa filtros en la TUI.", file=sys.stderr)

    bin_path = os.path.join(script_dir, "jfrog-artifacts-tui")
    if os.path.isfile(bin_path) and os.access(bin_path, os.X_OK):
        os.execv(bin_path, [bin_path, *args])

    # Fallback: run from source (slower).
    os.execvp("go", ["go", "run", "./cmd/jfrog-artifacts-tui", *args])


if __name__ == "__main__":
    main()

