# Flare: decisiones de la TUI

> Escrito el 2026-11-26. Stack: Go 1.27.4, Bubble Tea v2.2.0, Bubbles v2.2.2, Lip Gloss v2.1.1, ntcharts v2.9.0. Tamaño mínimo 80x24. Se ejecuta con `bin/flare tui` (o `flare tui`).

![Comparación](snapshots/03-compare-delta.png)
[HTML interactivo](snapshots/03-compare-delta.html)

## Qué es este documento

Cada decisión no obvia de la pasada de claridad de la TUI (comparación, Trends e History), por qué se tomó, qué se descartó y una captura del binario real. Las capturas salen de `docs/tui/scenarios/*.json` con `tui_snapshot.py` sobre los 8 runs de `.flare/runs`. `D3` es el mismo `D3` de los comentarios y commits.

## Resumen

| # | Decisión | Alternativa descartada | Motivo principal |
| --- | --- | --- | --- |
| D1 | Base y head en orden cronológico | Orden de marcado | Marcar «el más nuevo primero» invertía el signo de todo el informe |
| D2 | Cabecera de dos líneas con cuentas y umbral | Una línea con IDs y «regressions detected» | Hay que ver cuántos empeoran, cuántos mejoran y con qué umbral |
| D3 | Un solo vocabulario: `✗ worse`, `✓ better`, `· same`; `✗ worsening`, `✓ improving`, `· stable`, `? few runs` | Flechas y palabras distintas por vista | El mismo hecho se leía de tres maneras |
| D4 | Tabla a la izquierda (55 %), gráfico a la derecha | Gráfico a la izquierda | Lo que se lee primero es la tabla |
| D5 | Tres gráficos (`delta`, `distribution`, `trend`), cada uno con una línea de ayuda | Siete gráficos sin leyenda | Los otros cuatro no respondían a una pregunta que la tabla no respondiera |
| D6 | Pantalla Trends (`tab` en la lista) | Marcar dos runs para ver la historia | Ver todos los benchmarks sobre todos los runs no requiere elegir base y head |
| D7 | History en dos paneles: línea arriba, tabla de runs abajo con el mayor salto | Sparkline y lista de valores crudos | Hay que ver *dónde* cambió, no solo que cambió |
| D8 | Sparkline plana cuando el rango es menor que el umbral | Escalar siempre entre mín y máx | El ruido de un 1 % parecía una tendencia |

## Decisiones

### D1. Base es siempre el run más antiguo

**Problema.** `Model.marked` guardaba el orden de marcado: el primer run marcado era la base. Marcando el más nuevo primero, la tabla mostraba «+24…+41 % regresiones» mientras el gráfico de tendencia decía «improving».

**Opciones.**

| Opción | A favor | En contra |
| --- | --- | --- |
| Orden de marcado | Es lo que ya existía | El resultado depende de un gesto invisible |
| Ordenar por `Meta.Date` | Base/head siempre cronológicos, coherente con la tendencia | El usuario no puede comparar «hacia atrás» a propósito |

**Decisión.** `toggleMark` mantiene `marked` ordenado por fecha (luego ID); `marked[0]` es la base.

**Por qué.** Con la historia delante, comparar contra el pasado es lo único que significa «regresión». `TestMarksAreChronological` marca `c` y luego `a` y comprueba `100 → 300`.

**Compromisos.** No hay forma de invertir la comparación. Si hiciera falta, sería una tecla explícita, no el orden de marcado.

![Se marcó primero el más nuevo y luego el más antiguo](snapshots/02-list-marked.png)
[HTML](snapshots/02-list-marked.html) · escenario `scenarios/tour.json`

### D2. Cabecera con cuentas, métrica y umbral

**Problema.** La cabecera mostraba IDs crudos y solo «regressions detected».

**Decisión.** Dos líneas. La primera: `FLARE  <base> · <commit> · <fecha>  →  <head> · …`. La segunda: `✗ N worse  ✓ N better  · N same` para la métrica elegida (`compare.Classify` con el umbral), `! N only in one run` si hay benchmarks de un solo lado, `(N worse in other metrics)` si otra métrica regresiona, y `<métrica> · threshold ±X%`.

**Por qué.** Las cuentas y el umbral son lo que explica el veredicto; la métrica cambia con `m` y las cuentas con ella.

**Compromisos.** Una fila más de cromo (`chromeRows = 3`). A 80 columnas la segunda línea de History se recorta; es un solo recorte con `MaxWidth`, nunca desborda.

![Cabecera de dos líneas](snapshots/03-compare-delta.png)
[HTML](snapshots/03-compare-delta.html) · escenario `scenarios/tour.json`

### D3. Vocabulario único

**Problema.** `↑` era regresión en la tabla, `▲ regression` en History y `↓ improving` en el gráfico de tendencia: tres símbolos para tres lecturas de «peor».

**Decisión.** `charts.VerdictLabel` y `charts.TrendLabel` son la única fuente de textos; `charts.TrendColor` la de colores. La tabla además muestra el veredicto **de la métrica elegida** (antes era el global del benchmark) y el nombre sin el prefijo `Benchmark` (`charts.DisplayName`), con lo que `Scan/100` y `Scan/1000` ya no se truncan al mismo texto.

**Por qué.** El color no basta (daltonismo, terminales monocromos): cada veredicto lleva símbolo y palabra.

**Compromisos.** Los textos son inglés fijo (regla del repo).

![Tabla con CHANGE y VERDICT](snapshots/03-compare-delta.png)
[HTML](snapshots/03-compare-delta.html) · escenario `scenarios/tour.json`

### D4. Tabla a la izquierda

**Decisión.** `layout` da el 55 % del ancho al panel izquierdo (tabla) y el resto al gráfico. A menos de `2 + 12 + 2·9 + 9 + 13 = 54` columnas útiles la tabla pierde BASE y HEAD y conserva CHANGE y VERDICT.

**Por qué.** CHANGE y VERDICT son la respuesta; BASE y HEAD son su evidencia y se sacrifican primero.

![Mínimo 80x24: BASE/HEAD se retiran](snapshots/80x24/03-compare-delta.png)
[HTML](snapshots/80x24/03-compare-delta.html) · escenario `scenarios/tour.json`

### D5. Tres gráficos con ayuda

**Problema.** Siete gráficos, ninguno con leyenda; `bars` usaba una escala lineal única (solo se veía el mayor) y `distribution` escalaba cada fila contra la mediana del head (todas las cajas idénticas).

**Decisión.** Se quedan `delta`, `distribution` (reescrito) y `trend`; `bars`, `heatmap`, `scatter` y `sparklines` se eliminan. `Chart` gana `Hint(d) string`, una línea fija bajo el título. `delta` marca con `┆` dónde cae ±umbral y colorea en apagado lo que queda dentro. `distribution` dibuja base arriba y head abajo en una escala común por benchmark (solapadas = probable ruido). `trend` marca con `●` los dos runs comparados.

**Por qué.** Cada gráfico responde una pregunta: ¿cuánto cambió? (`delta`), ¿es más que el ruido? (`distribution`), ¿cómo llegamos aquí? (`trend`).

**Compromisos.** Un `default_chart` guardado con un gráfico eliminado cae al primero (`selectDefaultChart`), sin migración. Las ayudas son cortas para caber en el panel a 80x24.

![distribution](snapshots/04-compare-distribution.png)
[HTML](snapshots/04-compare-distribution.html) · escenario `scenarios/tour.json`

![trend](snapshots/05-compare-trend.png)
[HTML](snapshots/05-compare-trend.html) · escenario `scenarios/tour.json`

### D6. Pantalla Trends

**Decisión.** `tab` en la lista abre Trends: una fila por benchmark presente en cualquier run, con HISTORY (sparkline), LATEST, TOTAL (último vs primero), LAST RUN (último paso), TREND y BIGGEST STEP (`-31.3% at batch-writes`). Orden «worst first» por TOTAL descendente; `s` alterna con nombre; `/` filtra; `m` cambia de métrica; `enter` abre History.

**Por qué.** Antes la historia solo era alcanzable marcando dos runs, abriendo la comparación y pulsando `h`. Compare resume dos runs; Trends resume todos.

**Compromisos.** La columna BIGGEST STEP se retira por debajo de 89 columnas (`trendFixed + 34`), y a 80 queda sin ella.

![Trends](snapshots/07-trends.png)
[HTML](snapshots/07-trends.html) · escenario `scenarios/tour.json`

### D7. History en dos paneles

**Decisión.** Arriba, el gráfico `trend` con las etiquetas de los runs en el eje X (y `●` en base/head cuando se llega desde Compare). Abajo, una tabla RUN | COMMIT | DATE | VALUE | VS PREV, del más nuevo al más antiguo, con `← biggest step` en la fila donde cambió. La cabecera resume tendencia, total desde el primer run y el mayor salto con su commit. `esc` vuelve a la pantalla de origen (`historyBack`).

**Por qué.** «Empeoró un 14 %» no sirve sin «en qué run».

**Compromisos.** Con más runs que filas solo se ven los más recientes y el salto puede quedar fuera; el gráfico de arriba sigue mostrándolo.

![History](snapshots/06-history-from-compare.png)
[HTML](snapshots/06-history-from-compare.html) · escenario `scenarios/tour.json`

### D8. Sparkline plana bajo el umbral

**Decisión.** `sparkFor` dibuja una línea constante cuando `(máx−mín)/mediana·100 < umbral`; si no, `charts.Sparkline` escala entre mín y máx.

**Por qué.** Un sparkline siempre se estira a las 8 alturas: un 1 % de ruido parecía una escalera. Con el umbral de la cabecera, plano significa «no hay cambio que mirar». `TestSparkFor` fija ambos casos.

![B/op: valores constantes, línea plana](snapshots/08-trends-bytes.png)
[HTML](snapshots/08-trends-bytes.html) · escenario `scenarios/tour.json`

## Componentes

| Componente | Fuente / versión | Uso | Motivo |
| --- | --- | --- | --- |
| Bubble Tea | `charm.land/bubbletea/v2` v2.2.0 | Bucle Model/Update/View | Ya era el framework del proyecto |
| Bubbles | `charm.land/bubbles/v2` v2.2.2 | `list`, `help`, `key`, `textinput` | Lista de runs, barra de atajos y filtro |
| Lip Gloss | `charm.land/lipgloss/v2` v2.1.1 | Paneles, estilos, recortes | Layout y color por tema |
| ntcharts | `github.com/NimbleMarkets/ntcharts/v2` v2.9.0 | `linechart` del gráfico `trend` | Ejes y etiquetas de línea sin código propio |

Componentes propios: `internal/tui/charts` (delta, distribution), porque ntcharts no ofrece barras divergentes con marca de umbral ni boxplots pareados.

## Mapa de teclas

| Modo | Tecla | Acción |
| --- | --- | --- |
| Lista | `space` | Marcar run (máximo dos) |
| Lista | `enter` | Comparar los dos marcados |
| Lista | `tab` | Trends |
| Compare | `enter` / `h` | History del benchmark seleccionado |
| Compare | `[` `]` | Gráfico anterior / siguiente |
| Compare | `s` | Orden: peor primero / nombre (solo en la ayuda `?`) |
| Trends | `enter` | History de la fila |
| Trends | `tab` / `esc` | Volver a la lista |
| Compare, Trends | `/` | Filtrar por nombre |
| Compare, Trends, History | `m` | Siguiente métrica |
| Todas | `t` `w` `?` `q` | Tema, guardar ajustes, ayuda, salir |
| History | `esc` | Volver a Compare o Trends |

## Tamaños, color y recortes

| Tamaño | Qué ocurre | Captura |
| --- | --- | --- |
| 120x32 | Todo visible, incluida BIGGEST STEP | `snapshots/07-trends.png` |
| 80x24 | Sin BASE/HEAD en la tabla, sin BIGGEST STEP en Trends; la barra de atajos de Compare omite `s sort` para caber | `snapshots/80x24/` |
| < 80x24 | Aviso «Terminal too small» | `snapshots/60x20/02-too-small.png` |

![60x20](snapshots/60x20/02-too-small.png)

Los colores salen del tema (`internal/tui/theme`); ningún veredicto depende solo del color.

## Escenarios

- `scenarios/tour.json`: lista → marcar → Compare (3 gráficos) → History → Trends → History desde Trends.
- `scenarios/too-small.json`: Compare a 80x24 y redimensionado a 60x20.

Regenerar: `python3 ~/.omp/agent/skills/tui-builder/scripts/tui_snapshot.py --cmd "bin/flare tui" --size 120x32 --steps docs/tui/scenarios/tour.json --out docs/tui/snapshots --cwd .` (requiere `make build` y los runs de `.flare/runs`).
