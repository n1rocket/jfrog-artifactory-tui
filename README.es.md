# jfrog-artifactory-tui

[English](README.md) | [Espanol](README.es.md)

`jfrog-artifactory-tui` es una interfaz de terminal para administrar JFrog Artifactory: explorar repositorios, buscar artefactos, revisar metadatos y ejecutar acciones comunes de forma rapida, segura y automatizable desde la linea de comandos.

## Uso Rapido

```bash
# 1) Define credenciales
export USERNAME_ARTIFACTORY="tu-usuario"
export TOKEN_ARTIFACTORY="tu-token"

# 2) Compila
go build -o jfrog-artifacts-tui ./cmd/jfrog-artifacts-tui

# 3) Ejecuta
./jfrog-artifacts-tui --base-url "https://<tu-org>.jfrog.io/artifactory"
```

Alternativa de entorno local:

```bash
cp scripts/dev-env.sh.example scripts/dev-env.sh
${EDITOR:-vi} scripts/dev-env.sh
source scripts/dev-env.sh
```

## Requisitos

- Go 1.22+
- Usuario y token de JFrog con permisos de lectura

## Instalar en PATH (macOS/Linux)

```bash
./scripts/install.sh
jfrog-artifacts-tui --base-url "https://<tu-org>.jfrog.io/artifactory"
```

## Opciones CLI

- `--base-url`: URL base de Artifactory (obligatorio)
- `--allow-delete`: habilita flujos de borrado (por defecto solo lectura)
- `--log-file`: ruta de log (obligatorio con `--debug`)
- `--debug`: activa logs de depuracion (requiere `--log-file`)

## Controles TUI

Pantalla de inicio:

- `q` o `Esc`: salir
- `TAB`: cambia el foco entre repositorios y preview
- `↑` / `↓` o `k` / `j`: navegar
- `PageUp` / `PageDown`: desplazamiento rapido
- `f`: filtrar repositorios por nombre (substring)
- `p`: filtrar artefactos por path/nombre (terminos separados por espacio se aplican como AND)
- `r`: refrescar repositorios y preview
- `y`: copiar URL seleccionada
- `o`: abrir URL seleccionada en navegador
- `SPACE` (foco preview): marcar/desmarcar version derivada del artefacto seleccionado
- `a` (foco preview): marcar todas las versiones derivables del filtro actual
- `c`: limpiar marcas de preview del repositorio seleccionado
- `b`: mostrar resumen bulk usando marcas del preview
- `d`: mostrar resumen bulk de todos los resultados actuales del preview
- `Enter`: abrir raiz del repo desde foco repositorio, o abrir `Repo + Path` derivado desde foco preview

Pantalla navegador:

- `H`: volver a Inicio
- `TAB`: cambia foco entre componentes, versiones y ficheros
- `↑` / `↓` o `k` / `j`: navegar
- `PageUp` / `PageDown`: desplazamiento rapido
- `p`: ir a path (editable)
- `g`: ir a raiz
- `[` / `]`: atras/adelante en historial
- `RIGHT` (o `l`): entrar en carpeta seleccionada
- `LEFT` (o `u` / `Backspace`): subir un nivel
- `/`: filtrar panel activo (componentes/versiones/ficheros)
- `r`: refrescar listado
- `Enter`: cargar/recargar ficheros de la version seleccionada
- `y`: copiar URL seleccionada
- `o`: abrir URL seleccionada en navegador
- `SPACE` en Componentes: marcar/desmarcar componente
- `SPACE` en Versiones: marcar/desmarcar version seleccionada
- `m`: marcar/desmarcar componente seleccionado
- `v`: marcar/desmarcar version seleccionada
- `a`: marcar todo lo filtrado en el panel activo
- `c`: limpiar marcas
- `s`: smart mark de versiones (ejemplos: `age>30`, `keep=5`, `re=^1\\.`; opcional `scope=all`)
- `b`: abrir resumen bulk
- Resumen bulk `x`: exportar plan a `.json` o `.csv`
- Resumen bulk `SPACE`: quitar item seleccionado del plan
- Resumen bulk `Enter`: continuar a confirmacion y borrar (requiere `--allow-delete`)
- `d`: borrar solo version seleccionada (requiere confirmacion y `--allow-delete`)

## Fechas (created/modified)

La interfaz muestra:

- `c:` fecha de creacion (`created`)
- `m:` fecha de ultima actualizacion (`modified`)

## Diagnostico Rapido

Si ves `No components found`, ejecuta:

```bash
./jfrog-artifacts-tui --base-url "https://<tu-org>.jfrog.io/artifactory" --debug --log-file /tmp/jfrog-artifacts-tui.log
tail -n 100 /tmp/jfrog-artifacts-tui.log
```

El log incluye URLs consultadas, path/repo usados y respuestas de Artifactory.

## Confirmacion de Borrado

Ejecuta con `--allow-delete` para habilitar borrados.

Al borrar con `d`, escribe exactamente:

```text
BORRAR <componente>/<version>
```

Si el nombre del repo parece `dev` o `pro`, se pide confirmacion extra con `confirmar`.

## Script Auxiliar Opcional

```bash
./jfrog-remove-version.sh --base-url "https://<tu-org>.jfrog.io/artifactory"
```

## Roadmap

Ver `ROADMAP.md`.
