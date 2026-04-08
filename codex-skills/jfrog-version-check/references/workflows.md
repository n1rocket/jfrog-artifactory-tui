# Workflows

## Quick Start

Wrapper recomendado:

```bash
bash ~/.codex/skills/jfrog-version-check/scripts/check_jfrog_version.sh
```

Variables esperadas:

- `USERNAME_ARTIFACTORY`
- `TOKEN_ARTIFACTORY`
- `JFROG_BASE_URL` o `JFROG_ARTIFACTORY_BASE_URL`, o pasar `--base-url`
- `JFROG_ORGANIZATION` para derivar `https://<organization>.jfrog.io/artifactory`

## Repos por defecto

Maven:

- `maven-dev-fphi`
- `maven-snapshot-fphi`
- `maven-pro-fphi`

SPM:

- `spm-dev-fphi`
- `spm-snapshot-fphi`
- `spm-pro-fphi`

## Convenciones

### Maven

- `base-path` = grupo Maven en formato path
- `component` = artifactId

Ejemplo:

```bash
bash ~/.codex/skills/jfrog-version-check/scripts/check_jfrog_version.sh \
  --organization my-company \
  --base-path org/example/sdk \
  --component my-widget \
  1.2.3
```

### SPM

- `base-path` = `WIDGET`
- `component` = nombre del artefacto SPM

Ejemplo:

```bash
bash ~/.codex/skills/jfrog-version-check/scripts/check_jfrog_version.sh \
  --repo spm-dev-fphi \
  --repo spm-pro-fphi \
  --base-path WIDGET \
  --component MyWidget \
  1.2.3
```

## Checklist de comprobacion

1. Localizar las coordenadas publicadas reales.
2. Consultar primero Maven si el artefacto es Android/KMP.
3. Consultar SPM si el proyecto publica iOS por Swift Package Manager.
4. No asumir que el nombre del repo Git coincide con el artefacto publicado.
5. Responder siempre con repo, componente, version, path y estado.
