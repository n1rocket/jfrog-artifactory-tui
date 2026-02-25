# Roadmap

Ideas de mejoras (prioridad orientativa):

1. Listados grandes: paginacion (AQL offset/limit) cuando haya mas de 2000 items.
2. "Fast list": listar carpetas por `/api/storage ...?list` y completar timestamps por AQL en background.
3. Bookmarks: guardar combinaciones `repo + path` frecuentes (y un selector rapido).
4. Retention policies: reglas tipo `keep=`, `age>`, `re=` persistentes por `repo/path`.
5. Progreso de borrado bulk: contador X/Y y errores por item en una vista de resumen.
6. Tamaño estimado a borrar: sumar tamaños de ficheros (cuando se pueda) antes de borrar.
7. Importar/exportar planes: aplicar un `.json` exportado para reproducir un borrado en otra sesion.
8. Tests: unit tests para `parseSmartSpec`, `buildDeletePlan`, `parentPath/joinPath`.

