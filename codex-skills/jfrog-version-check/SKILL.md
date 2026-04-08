---
name: jfrog-version-check
description: "Usar el CLI local de JFrog en /Users/abueno/Documents/Github/jfrog para comprobar si versiones existen en repositorios Maven o SPM. Activar cuando el usuario pida verificar si una version esta publicada, confirmar una release en DEV/SNAPSHOT/PRO, comprobar widgets KMP o SDKs en Maven o SPM, o validar la existencia de un artefacto sin abrir la TUI."
---

# JFrog Version Check

## Overview

Esta skill usa el binario `jfrog-artifacts-tui` en modo CLI, no la TUI. Sirve para comprobaciones exactas de version en repositorios Maven y SPM.

## Quick Start

1. Comprobar que existen `USERNAME_ARTIFACTORY` y `TOKEN_ARTIFACTORY`.
2. Usar `./scripts/check_jfrog_version.sh`.
3. La skill puede fijar una organizacion por defecto mediante `JFROG_ORGANIZATION` o envolver el script con esa variable exportada.
4. Si el nombre publicado del artefacto no esta claro, leer `./references/workflows.md` y localizar las coordenadas reales en el repo del proyecto.

## Flujo

1. Determinar `repo`, `base-path`, `component` y `version`.
2. Ejecutar el wrapper CLI.
3. Responder con estado exacto por repo: `exists` o `missing`.

Reglas:

- No usar la TUI para una comprobacion exacta si ya conoces las coordenadas.
- No confundir nombre del repo Git con el artefacto Maven/SPM publicado.
- Si el usuario pide solo existencia, no hace falta inspeccion manual de ficheros.
- Si el usuario pide validar publicacion KMP completa, comprobar Maven y SPM si el proyecto publica en ambos.

## Coordenadas

### Maven

- `repo`: normalmente `maven-dev-fphi`, `maven-snapshot-fphi` o `maven-pro-fphi`
- `base-path`: el grupo Maven convertido a path
- `component`: el artifactId publicado

Ejemplo:

```bash
bash ~/.codex/skills/jfrog-version-check/scripts/check_jfrog_version.sh \
  --base-path org/example/sdk \
  --component my-widget \
  1.2.3
```

### SPM

- `repo`: normalmente `spm-dev-fphi`, `spm-snapshot-fphi` o `spm-pro-fphi`
- `base-path`: `WIDGET`
- `component`: nombre del artefacto SPM, por ejemplo `FPHIPhingersWidget`

Ejemplo:

```bash
bash ~/.codex/skills/jfrog-version-check/scripts/check_jfrog_version.sh \
  --repo spm-dev-fphi \
  --repo spm-pro-fphi \
  --base-path WIDGET \
  --component MyWidget \
  1.2.3
```

## Como localizar el artefacto correcto

Si el proyecto existe en local, mirar primero:

- `AGENTS.md`
- `README.md`
- `build.gradle` o `build.gradle.kts`
- `gradle/libs.versions.toml`
- `docs/publish-workflows.md`

Objetivo:

- identificar el grupo Maven real;
- identificar el artifactId real;
- identificar si iOS se publica por SPM;
- evitar suposiciones basadas en el nombre del repositorio.

## Respuesta

Responder siempre con:

- repo consultado
- componente
- version
- path exacto
- estado `exists` o `missing`

Si el usuario pide validacion KMP, separar:

- presente en Maven pero ausente en SPM
- presente en SPM pero ausente en Maven
- presente en DEV pero ausente en PRO

## Recursos

- `./scripts/check_jfrog_version.sh`: wrapper CLI para consultar repos Maven/SPM con defaults razonables
- `./references/workflows.md`: ejemplos y convenciones de Maven/SPM
