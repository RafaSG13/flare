<p align="center">
  <img src="assets/pandora-logo.svg" alt="Flare">
</p>


<p align="center">
  A terminal user interface to compare benchmarks.
</p>

<p align="center">
  <a href="LICENSE"><img alt="License: MIT" src="https://img.shields.io/badge/license-MIT-blue.svg"></a>
  <img alt="Go" src="https://img.shields.io/badge/go-1.27-00ADD8.svg">
</p>

## Qué es

Flare es una herramienta de terminal que **importa resultados de rendimiento de otras herramientas** (la primera: `go test -bench`), guarda su historial en local y permite **comparar ejecuciones y versiones** para detectar regresiones.

Es también un proyecto de aprendizaje: se construye por hitos pequeños (ver [ROADMAP.md](ROADMAP.md)) y tarjetas concretas (ver el [tablero Kanban](https://github.com/users/RafaSG13/projects/7)).

## Filosofía

- No ejecuta lo que ya ejecutan otras herramientas.
- No sustituye profilers nativos.
- No depende de cloud.
- Centraliza y compara.
- Funciona desde terminal.

## Decisiones técnicas

- **Go**, con **Go Benchmark** como primer adaptador de entrada.
- **Flare JSON** es el formato universal: cada importer traduce su formato de origen a este esquema, y todo lo demás (store, comparación, CLI, TUI) solo conoce ese esquema.
- **El motor de comparación es el núcleo del producto.** La TUI es una forma de explorarlo, igual que la CLI; ninguna de las dos contiene lógica de comparación.

## Arquitectura

Regla de dependencias (nunca al revés):

```
cli / tui  ->  compare, store, importer  ->  model
```

| Paquete | Responsabilidad |
|---|---|
| `cmd/flare` | Punto de entrada; solo arranca `cli`. |
| `internal/model` | Esquema JSON universal de Flare (Run, Benchmark, Metric). |
| `internal/importer` | Adaptadores de formato; `importer/gobench` es el primero. |
| `internal/store` | Persistencia local del historial (ficheros en `.flare/`). |
| `internal/compare` | Motor de comparación y regresiones. **Sin I/O; no importa `cli` ni `tui`.** |
| `internal/cli` | Subcomandos, flags, stdin/stdout, exit codes. |
| `internal/tui` | Explorador interactivo; consume `compare` y `store`. |
| `testdata/` | Entradas reales y golden files para tests. |

## Estado

Bootstrap completado; el trabajo se sigue en:

- [ROADMAP.md](ROADMAP.md): hitos y orden.
- [Tablero Kanban en GitHub Projects](https://github.com/users/RafaSG13/projects/7): tarjetas y estado actual.

## Cómo contribuir / aprender

1. Toma un issue de la columna **Todo** del [tablero](https://github.com/users/RafaSG13/projects/7) y muévelo a **In Progress** (límite WIP: máx. 2 a la vez; GitHub Projects no lo impone, se respeta a mano).
2. Lee su *Aprende* y su *Hecho cuando*.
3. Impleméntala tú.
4. Pide revisión al asistente; al cumplirse el *Hecho cuando*, ciérrala (columna **Done**).

## Uso previsto

> **Planned**: nada de esto existe todavía.

```sh
go test -bench . -benchmem | flare import --format gobench
flare list
flare compare <runA> <runB>
flare tui
```
