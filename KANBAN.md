# Kanban

Límite WIP: **máx. 2 tarjetas en curso.** Hitos y orden en [ROADMAP.md](ROADMAP.md).

Formato de tarjeta: `- [ ] **Mx-NN** Título — *Aprende:* concepto. *Hecho cuando:* criterio observable (comando -> salida).`

## Backlog

### M0 Fundamentos

- [ ] **M0-02** Primer test trivial — *Aprende:* convención `_test.go` y `testing.T`. *Hecho cuando:* `go test ./...` -> `ok` en el paquete con el test.
- [ ] **M0-03** vet, gofmt y Makefile — *Aprende:* chequeos estáticos de Go y targets de Make. *Hecho cuando:* `make build test vet` -> exit 0 y `gofmt -l .` -> sin salida.

### M1 Modelo + importer Go Benchmark

- [ ] **M1-01** Definir `model.Run/Benchmark/Metric` con JSON tags — *Aprende:* structs, tags `json:"..."`, `omitempty`. *Hecho cuando:* `go build ./internal/model` -> exit 0 y un `Run` de ejemplo se serializa con `json.MarshalIndent` a un JSON legible.
- [ ] **M1-02** Guardar `testdata/gobench/sample.txt` con salida real — *Aprende:* cómo luce la salida de `go test -bench`. *Hecho cuando:* el fichero viene de `go test -bench . -benchmem -count=5` y contiene líneas `Benchmark... ns/op B/op allocs/op`.
- [ ] **M1-03** Parser `gobench.Parse(io.Reader) (model.Run, error)` — *Aprende:* `bufio.Scanner` y `regexp`/`strings.Fields`. *Hecho cuando:* `Parse` sobre `sample.txt` -> `Run` con 5 muestras por benchmark.
- [ ] **M1-04** Tests table-driven y casos inválidos — *Aprende:* tests table-driven y subtests con `t.Run`. *Hecho cuando:* `go test ./internal/importer/gobench` -> `ok`, incluyendo líneas malformadas y entrada vacía que devuelven error.
- [ ] **M1-05** Test de round-trip JSON — *Aprende:* marshal/unmarshal y comparación con `reflect.DeepEqual`/`cmp`. *Hecho cuando:* `go test ./internal/model` -> `ok` con marshal -> unmarshal igual al original.
- [ ] **M1-06** Versión de schema `"schema": "flare/v1"` — *Aprende:* versionado de formatos de datos. *Hecho cuando:* todo `Run` serializado incluye `"schema": "flare/v1"` y un test falla si falta o difiere.

### M2 Store local

- [ ] **M2-01** Interfaz `store.Store` (Save/List/Get) — *Aprende:* interfaces pequeñas en el lado del consumidor. *Hecho cuando:* `go build ./internal/store` -> exit 0 con la interfaz documentada.
- [ ] **M2-02** Implementación en disco `.flare/runs/<id>.json` — *Aprende:* `os`, `filepath`, permisos y escritura de ficheros. *Hecho cuando:* `Save` crea `.flare/runs/<id>.json` y `Get` lo devuelve idéntico.
- [ ] **M2-03** Generación de ID (timestamp + hash corto) — *Aprende:* `crypto/sha256`, formato de tiempo, IDs ordenables. *Hecho cuando:* dos runs distintos -> IDs distintos y ordenados cronológicamente; mismo contenido en el mismo instante -> mismo ID.
- [ ] **M2-04** Tests con `t.TempDir()` — *Aprende:* aislar tests de I/O en directorios temporales. *Hecho cuando:* `go test ./internal/store` -> `ok` sin dejar ficheros fuera de `t.TempDir()`.
- [ ] **M2-05** Metadata de run (commit git, fecha, etiqueta, host) — *Aprende:* `os/exec` para `git rev-parse`, `os.Hostname`. *Hecho cuando:* un run guardado incluye commit, fecha, etiqueta y host en su JSON.

### M3 Motor de comparación

- [ ] **M3-01** `compare.Compare(base, head model.Run, opts) Report` — *Aprende:* diseño de API de dominio puro. *Hecho cuando:* `go build ./internal/compare` -> exit 0 y el paquete no importa `cli`, `tui` ni `os`.
- [ ] **M3-02** Agrupar muestras por benchmark y calcular mediana — *Aprende:* agrupación con `map`, ordenación y mediana. *Hecho cuando:* test con muestras `[3,1,2,10,2]` -> mediana `2`.
- [ ] **M3-03** Delta % por métrica (ns/op, B/op, allocs/op) — *Aprende:* aritmética de variación relativa y su signo. *Hecho cuando:* base `100` y head `110` ns/op -> delta `+10%`.
- [ ] **M3-04** Umbral configurable de regresión/mejora/ruido — *Aprende:* el patrón de options struct. *Hecho cuando:* con umbral 5 %, `+10%` -> regresión, `+2%` -> ruido, `-10%` -> mejora.
- [ ] **M3-05** `Report` con veredicto por benchmark — *Aprende:* modelar resultados como tipos (enum con `iota`). *Hecho cuando:* `Report` expone un veredicto por benchmark y uno global (hay regresión: sí/no).
- [ ] **M3-06** Tests de casos de borde — *Aprende:* testear límites (benchmark en un solo lado, 0 muestras, división por 0). *Hecho cuando:* `go test ./internal/compare` -> `ok`, cubriendo benchmark solo en base, solo en head, 0 muestras y base `0` sin pánico.

### M4 CLI

- [ ] **M4-01** `flare import` — *Aprende:* leer stdin, `flag.FlagSet` por subcomando. *Hecho cuando:* `go test -bench . -benchmem | flare import --format gobench` -> imprime el ID del run y existe `.flare/runs/<id>.json`.
- [ ] **M4-02** `flare list` — *Aprende:* escribir en stdout con `text/tabwriter`. *Hecho cuando:* `flare list` -> una línea por run guardado, ordenada por fecha.
- [ ] **M4-03** `flare compare` con tabla en texto — *Aprende:* formateo de tablas y separar lógica (`compare`) de presentación. *Hecho cuando:* `flare compare <runA> <runB>` -> tabla con benchmark, base, head, delta % y veredicto.
- [ ] **M4-04** `--format json` para comparar — *Aprende:* `encoding/json` aplicado a salida de CLI. *Hecho cuando:* `flare compare --format json <a> <b>` -> JSON válido (`jq .` -> exit 0).
- [ ] **M4-05** Exit code 1 en regresión — *Aprende:* `os.Exit` y exit codes para CI. *Hecho cuando:* `flare compare <a> <b>; echo $?` -> `1` si hay regresión y `0` si no.
- [ ] **M4-06** Test end-to-end con binario compilado — *Aprende:* `os/exec` en tests y `TestMain`. *Hecho cuando:* `go test ./...` compila el binario, importa dos runs y verifica el exit code de `flare compare`.

### M5 TUI

- [ ] **M5-01** Hello Bubble Tea — *Aprende:* Model/Update/View y `tea.Program`. *Hecho cuando:* `flare tui` -> abre una pantalla con texto y sale con `q`.
- [ ] **M5-02** Lista de runs — *Aprende:* componentes `bubbles/list` y mensajes (`tea.Msg`). *Hecho cuando:* `flare tui` -> muestra los runs del store y se mueve con las flechas.
- [ ] **M5-03** Vista de comparación — *Aprende:* composición de vistas y estilos con lipgloss. *Hecho cuando:* seleccionar dos runs en `flare tui` -> muestra el `Report` de `compare` con regresiones destacadas.
- [ ] **M5-04** Navegación, ordenar y filtrar — *Aprende:* estado de UI y keybindings. *Hecho cuando:* en `flare tui`, `s` ordena por delta y `/` filtra por nombre de benchmark.
- [ ] **M5-05** Tests de `Update` — *Aprende:* testear Update como función pura (mensaje -> modelo). *Hecho cuando:* `go test ./internal/tui` -> `ok` con tests que envían `tea.KeyMsg` y comprueban el modelo resultante.

### M6 Historia y tendencias

- [ ] **M6-01** Serie temporal por benchmark — *Aprende:* agrupar datos entre runs ordenados por tiempo. *Hecho cuando:* dado un store con N runs, la función devuelve para un benchmark los N valores medianos en orden cronológico.
- [ ] **M6-02** Detección de tendencia — *Aprende:* pendiente simple y umbrales sobre series. *Hecho cuando:* serie creciente `100,105,112,120` -> tendencia de regresión; serie estable con ruido -> sin tendencia.
- [ ] **M6-03** Vista de historia en TUI — *Aprende:* sparklines con caracteres Unicode. *Hecho cuando:* `flare tui` -> vista de un benchmark con sparkline y marca de tendencia.

### M7 Segundo formato

- [ ] **M7-01** Interfaz `Importer` común — *Aprende:* extraer una interfaz a partir de una implementación concreta. *Hecho cuando:* `gobench` implementa `importer.Importer` y `flare import` lo usa solo a través de la interfaz.
- [ ] **M7-02** Registro de formatos — *Aprende:* registro por nombre con `map` y errores de formato desconocido. *Hecho cuando:* `flare import --format nope` -> error que lista los formatos disponibles.
- [ ] **M7-03** Segundo adaptador — *Aprende:* diseñar un adaptador sin tocar el núcleo. *Hecho cuando:* `flare import --format <nuevo> < fichero` -> run guardado y comparable con `flare compare`.

### M8 Release

- [ ] **M8-01** Empaquetado — *Aprende:* `go install` y/o `goreleaser`. *Hecho cuando:* `go install <módulo>/cmd/flare@latest` o el artefacto de goreleaser -> `flare --version` funciona.
- [ ] **M8-02** Docs finales — *Aprende:* documentar uso real con ejemplos. *Hecho cuando:* el README ya no marca nada como *planned* y los ejemplos se ejecutan tal cual.
- [ ] **M8-03** Tag v0.1.0 — *Aprende:* versionado semántico y tags en git. *Hecho cuando:* `git tag --list v0.1.0` -> `v0.1.0`.

## En curso

_(vacío)_

## Hecho

- [x] **M0-01** Crear repo y módulo — *Aprende:* `git init` y `go mod init`. *Hecho cuando:* `go build ./... && go list ./...` -> exit 0 y lista los 8 paquetes del esqueleto.
