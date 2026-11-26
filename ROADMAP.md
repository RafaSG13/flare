# Roadmap

Orden estricto: **M3 empieza solo tras M1 + M2; M5 solo tras M4.** Las tarjetas de cada hito son los issues del milestone correspondiente en el [tablero](https://github.com/users/RafaSG13/projects/7).

## M0 — Fundamentos
- **Objetivo:** repo, módulo Go, testing y chequeos locales (`go vet`, `go test`).
- **Al terminar sabrás:** módulos Go, paquetes, `go test`.
- **Criterio de salida:** `make build test vet` termina con exit 0.

## M1 — Modelo + importer Go Benchmark
- **Objetivo:** esquema Flare JSON y parser de `go test -bench -benchmem`.
- **Al terminar sabrás:** structs, JSON tags, parseo con `bufio`/`regexp`, tests table-driven, golden files.
- **Criterio de salida:** `gobench.Parse` convierte `testdata/gobench/sample.txt` en un `model.Run` válido, con round-trip JSON estable.

## M2 — Store local
- **Objetivo:** guardar, listar y leer runs en `.flare/`.
- **Al terminar sabrás:** I/O de ficheros, generación de IDs, interfaces para testabilidad.
- **Criterio de salida:** tests con `t.TempDir()` demuestran Save/List/Get sobre disco.

## M3 — Motor de comparación (corazón)
- **Objetivo:** delta %, agrupación por benchmark, umbral de regresión, estadística básica (mediana de N muestras, ruido).
- **Al terminar sabrás:** diseño de dominio puro, funciones sin I/O, property/table tests.
- **Criterio de salida:** `compare.Compare(base, head, opts)` devuelve un `Report` con veredicto por benchmark, cubierto por tests de casos de borde. Requiere M1 + M2.

## M4 — CLI
- **Objetivo:** `import`, `list`, `compare`, `show`; exit code != 0 si hay regresión (usable en CI).
- **Al terminar sabrás:** flags y subcomandos (`flag` de stdlib primero; después decidir cobra), stdin/stdout, exit codes.
- **Criterio de salida:** test end-to-end con el binario compilado: importar dos runs y `flare compare` devuelve 1 ante una regresión.

## M5 — TUI
- **Objetivo:** lista de runs, vista de comparación, ordenar y filtrar.
- **Al terminar sabrás:** Bubble Tea (arquitectura Elm: Model/Update/View), lipgloss, cómo testear `Update`.
- **Criterio de salida:** `flare tui` navega runs y muestra una comparación; `Update` cubierto por tests. Requiere M4.

## M6 — Historia y tendencias
- **Objetivo:** serie temporal por benchmark entre versiones, detección de regresión en el historial, sparklines en la TUI.
- **Al terminar sabrás:** análisis de series, metadata git (commit/tag) en runs.
- **Criterio de salida:** la TUI muestra la evolución de un benchmark y señala tendencias de empeoramiento.

## M7 — Segundo formato (extensibilidad)
- **Objetivo:** interfaz `Importer` estable y un segundo adaptador (decidir entre Lighthouse JSON u otro).
- **Al terminar sabrás:** diseño de plugins/adapters, versionado de schema.
- **Criterio de salida:** `flare import --format <nuevo>` funciona sin tocar `compare`, `store`, `cli` más allá del registro de formatos.

## M8 — Release
- **Objetivo:** `goreleaser` o `go install`, documentación y ejemplos.
- **Al terminar sabrás:** empaquetado y versionado de releases en Go.
- **Criterio de salida:** tag `v0.1.0` instalable con un solo comando.

## M9 — Dashboard visual
- **Objetivo:** TUI con paneles y gráficos (barras base vs head, tabla con flechas, tendencia entre runs) siguiendo el diseño objetivo de `flare.jpeg`, usando `ntcharts`.
- **Al terminar sabrás:** layouts con lipgloss, componentes de terceros como sub-modelos de Bubble Tea, tests de vistas.
- **Personalización:** tema con la paleta del logo, selector de gráficos según los datos disponibles y configuración persistente en `.flare/config.json`.
- **Criterio de salida:** `flare tui` muestra un dashboard navegable solo con teclado. Requiere M5 y M6. Fuera de alcance: métricas que `go test -bench` no produce (RPS, error rate, CPU, memoria).
