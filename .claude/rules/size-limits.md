---
paths:
  - "**/*.go"
---

# Size limits

| Measure | Aim | Hard max (lint fails) |
|---|---|---|
| Lines per file | 150 | 250 |
| Lines per func | 30 | 50 |
| Line width | 100 | 120 |
| Nesting depth | 2 | 3 |
| Params per func | 3 | 4 (more -> group in a struct in `types.go`) |
| Cognitive complexity | 10 | 15 |

Near a limit: split by responsibility, not by line count. Extract a named helper whose
name says what it does; do not create `utils.go`, `helpers.go` or `common.go`.
