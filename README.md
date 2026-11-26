<p align="center">
  <img src="assets/flare-logo.svg" alt="Flare">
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
| `internal/importer` | Interfaz `Importer`, registro de formatos y adaptadores (`gobench`, `lighthouse`). |
| `internal/store` | Persistencia local del historial (ficheros en `.flare/`). |
| `internal/compare` | Motor de comparación y regresiones. **Sin I/O; no importa `cli` ni `tui`.** |
| `internal/cli` | Subcomandos, flags, stdin/stdout, exit codes. |
| `internal/config` | Lectura y escritura de `.flare/config.json`. |
| `internal/tui` | Explorador interactivo; consume `compare` y `store`. Subpaquetes `theme` (paleta) y `charts` (gráficos). |
| `testdata/` | Entradas reales y golden files para tests. |

## Estado

v0.1.0 en preparación. El trabajo se sigue en:

- [ROADMAP.md](ROADMAP.md): hitos y orden.
- [Tablero Kanban en GitHub Projects](https://github.com/users/RafaSG13/projects/7): tarjetas y estado actual.

## Cómo contribuir / aprender

1. Toma un issue de la columna **Todo** del [tablero](https://github.com/users/RafaSG13/projects/7) y muévelo a **In Progress** (límite WIP: máx. 2 a la vez; GitHub Projects no lo impone, se respeta a mano).
2. Lee su *Aprende* y su *Hecho cuando*.
3. Impleméntala tú.
4. Pide revisión al asistente; al cumplirse el *Hecho cuando*, ciérrala (columna **Done**).

## Instalación

```sh
go install github.com/RafaSG13/flare/cmd/flare@latest
flare --version
```

## Uso

Flare no ejecuta benchmarks: importa su salida. Flujo completo:

```sh
# 1. Mide antes del cambio e importa
go test -bench . -benchmem -count=5 ./... | flare import --label before

# 2. Cambia el código, mide de nuevo e importa
go test -bench . -benchmem -count=5 ./... | flare import --label after

# 3. Lista los runs guardados (IDs, del más antiguo al más reciente)
flare list

# 4. Compara base y head
flare compare <before> <after>
```

Ejemplo de salida de `flare compare` (el umbral por defecto es 5 %, ajustable con `--threshold`):

```
BENCHMARK         METRIC     BASE   HEAD    DELTA   VERDICT
BenchmarkBuilder  ns/op      228.4  319.76  +40.0%  regression
BenchmarkBuilder  B/op       248    248     +0.0%
BenchmarkBuilder  allocs/op  5      5       +0.0%
BenchmarkConcat   ns/op      2144   3001.6  +40.0%  regression
BenchmarkConcat   B/op       5664   5664    +0.0%
BenchmarkConcat   allocs/op  99     99      +0.0%
```

Salida en JSON y uso en CI (código de salida `1` si hay regresión, `2` si hay error):

```sh
flare compare --format json <before> <after>
flare compare <before> <after> || echo "regresión detectada"
```

### Otros formatos de entrada

```sh
flare import --format lighthouse < report.json
```

Formatos disponibles: `gobench` (por defecto) y `lighthouse`.

### TUI

```sh
flare tui
```

| Tecla | Acción |
|---|---|
| `↑` `↓` | moverse |
| `space` | marcar run (el primero es base, el segundo head) |
| `enter` | comparar los dos marcados |
| `[` `]` | cambiar de gráfico (solo los aplicables a tus datos) |
| `m` | cambiar de métrica |
| `s` `/` | ordenar por delta / filtrar por nombre |
| `h` | historia del benchmark seleccionado |
| `t` `w` | cambiar de tema / guardar preferencias |
| `?` | ayuda |
| `esc` `q` | volver / salir |

Gráficos: barras base vs head, delta, tendencia, mapa de calor, distribución (requiere `-count` > 1), dispersión (requiere `-benchmem`) y sparklines.

### Configuración

Opcional, en `.flare/config.json`:

```json
{
  "theme": "flare",
  "default_chart": "trend",
  "metric": "ns/op",
  "threshold": 5
}
```

Los flags `flare tui --theme light --chart trend` la sobrescriben para esa sesión. Temas: `flare`, `light`.
