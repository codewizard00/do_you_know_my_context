---
name: load_particular_docs
description: Use this skill when the user runs /load_particular_docs or asks to load documentation for a specific package area with auto-discovery of related packages via the Go import graph.
---

Load documentation for a specific area plus auto-discovered related packages from the Go import graph.

Arguments: $ARGUMENTS

---

**Step 1 — Parse arguments**

- First word = area name (e.g. `store`)
- If second word is `deep` → depth = 2, else depth = 1
- If no area given → print the list of available areas below and stop (do not read any files):

  Available areas:
  - `store`       → internal/store/
  - `mcp`         → internal/mcp/
  - `config`      → internal/config/
  - `model`       → internal/model/
  - `embedding`   → internal/embedding/
  - `ranking`     → internal/ranking/
  - `middleware`  → internal/middleware/
  - `server`      → cmd/server/
  - `architecture` / `arch` → docs/architecture.md
  - `setup`       → docs/setup.md
  - `claude`      → CLAUDE.md

---

**Step 2 — Map area name to package path**

| Area name(s)            | Path                    | Go package? |
|-------------------------|-------------------------|-------------|
| `architecture`, `arch`  | `docs/architecture.md`  | No          |
| `setup`                 | `docs/setup.md`         | No          |
| `store`                 | `internal/store/`       | Yes         |
| `mcp`                   | `internal/mcp/`         | Yes         |
| `config`                | `internal/config/`      | Yes         |
| `model`                 | `internal/model/`       | Yes         |
| `embedding`             | `internal/embedding/`   | Yes         |
| `ranking`               | `internal/ranking/`     | Yes         |
| `middleware`, `auth`    | `internal/middleware/`  | Yes         |
| `server`, `cmd`         | `cmd/server/`           | Yes         |
| `claude`                | `CLAUDE.md`             | No          |

If the area has no Go package, skip Steps 3–4 and jump straight to Step 5.

---

**Step 3 — Auto-discover related packages** (Go packages only)

a. **Forward deps**: Grep the `.go` files inside the requested package directory for import paths matching `github.com/shared-context/mcp-server/internal/` or `github.com/shared-context/mcp-server/cmd/`. Extract each imported package name (e.g. `internal/store`, `internal/model`).

b. **Reverse deps**: Grep ALL `.go` files in the project for an import of the requested package path (e.g. search for `"mcp-server/internal/store"`). Collect the directory of each matching file — that directory is a reverse-dependent package.

c. **Combine**: start with the requested package + all forward deps + all reverse deps = discovered set (depth 1).

d. **If depth = 2**: for each package in the discovered set (excluding the originally requested one), repeat steps a+b to find their neighbours. Add any newly discovered packages to the set.

---

**Step 4 — Map each discovered package to its README**

| Package path        | Doc file                        |
|---------------------|---------------------------------|
| `internal/store`    | `internal/store/README.md`      |
| `internal/mcp`      | `internal/mcp/README.md`        |
| `internal/config`   | `internal/config/README.md`     |
| `internal/model`    | `internal/model/README.md`      |
| `internal/embedding`| `internal/embedding/README.md`  |
| `internal/ranking`  | `internal/ranking/README.md`    |
| `internal/middleware`| `internal/middleware/README.md`|
| `cmd/server`        | `cmd/server/README.md`          |

---

**Step 5 — Read all mapped doc files**

Read the README (or doc file) for the requested area and every discovered package.

---

**Step 6 — Report**

After reading, output a summary such as:

> Loaded docs for: **store** (requested) + **model**, **mcp**, **ranking**, **cmd/server** (auto-discovered)

For each auto-discovered package, briefly explain why it was included:
- "imports store" (forward dep of the requested package)
- "imported by store" (reverse dep — something that imports store)
- "depth-2 via cmd/server" (found by expanding a depth-1 neighbour)
