---
name: new-package
description: Create a new Go package in clicoder following the file-layout and dependency rules. Use when adding a package under internal/.
---

# New package

1. Confirm the package has one clear job not owned by an existing package
   (see `.claude/rules/architecture.md`). If it overlaps, extend the existing one instead.
2. Place it in the dependency chain `cmd -> agent -> {llm, tool, budget, ui, config} -> model`.
   It must not import a package at its own level or above.
3. Create `internal/<name>/` with only the files that have content:
   - `types.go` for structs, `enums.go` for enums, `ports.go` for interfaces,
     `errors.go` for sentinel errors.
   - One behavior file per responsibility, named for what it does (`stream.go`, `truncate.go`),
     never `utils.go`.
4. Add a `_test.go` next to each behavior file with a table-driven test.
5. Add the package to the Layout block in `CLAUDE.md` (one line).
6. Run `go vet ./...` and `go test ./...`.
