# Roadmap

Hitos completados: M0–M7 y M9 (sus tarjetas están cerradas en el [tablero](https://github.com/users/RafaSG13/projects/7)). Orden: M13 empieza tras M12-02. Las tarjetas de cada hito son los issues del milestone correspondiente.

## M8 — Release
- **Objetivo:** publicar el tag v0.1.0 (módulo instalable y docs ya listos).
- **Al terminar sabrás:** versionado semántico y tags en git.
- **Criterio de salida:** `go install github.com/RafaSG13/flare/cmd/flare@v0.1.0` y `flare --version` imprime `v0.1.0`.

## M10 — Estadística fiable
- **Objetivo:** Separar ruido de cambio real: variabilidad, test de Mann-Whitney U y avisos de pocas muestras.
- **Al terminar sabrás:** estadística no paramétrica, p-valores, diseño de veredictos.
- **Criterio de salida:** `flare compare` marca regresión solo si `p < 0.05` y `|Δ| > umbral`, y avisa con `n < 5`.

## M11 — Métricas y entorno
- **Objetivo:** Dirección de mejora por métrica y metadata del entorno de ejecución.
- **Al terminar sabrás:** parseo de cabeceras, evolución compatible del schema.
- **Criterio de salida:** `MB/s` 100→200 es mejora; comparar runs de distinta CPU muestra un aviso.

## M12 — Flujo diario y CI
- **Objetivo:** Usar flare sin copiar IDs y en pull requests.
- **Al terminar sabrás:** UX de CLI, salida markdown, GitHub Actions.
- **Criterio de salida:** `flare compare latest~1 latest --format markdown` funciona en un workflow de ejemplo.

## M13 — Investigar regresiones
- **Objetivo:** Encontrar desde la CLI en qué run empezó un cambio y exportar historia.
- **Al terminar sabrás:** reutilizar dominio puro desde varias interfaces, CSV.
- **Criterio de salida:** `flare history <bench>` imprime la serie con el mayor salto. Requiere M12-02.

## M14 — Más formatos
- **Objetivo:** Importar hyperfine y Criterion.rs.
- **Al terminar sabrás:** adaptar formatos externos al schema común.
- **Criterio de salida:** `flare import --format hyperfine` y `--format criterion` sin tocar `compare`/`store`/`tui`.
