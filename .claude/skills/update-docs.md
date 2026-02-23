# /update-docs skill

When the user runs `/update-docs`, perform the following steps in order.

---

## Step 1 — Read current state

Read every documentation file in the project:
- `CLAUDE.md`
- `docs/setup.md`
- `docs/architecture.md`
- `cmd/server/README.md`
- `internal/config/README.md`
- `internal/model/README.md`
- `internal/store/README.md`
- `internal/embedding/README.md`
- `internal/ranking/README.md`
- `internal/mcp/README.md`
- `internal/middleware/README.md`

Also read the source files that each doc describes, so you can detect drift:
- `cmd/server/main.go`
- `internal/config/config.go`
- `internal/model/context.go`
- `internal/store/postgres.go`, `qdrant.go`, `redis.go`
- `internal/embedding/embedding.go`
- `internal/ranking/ranking.go`
- `internal/mcp/server.go`, `protocol.go`
- `internal/middleware/auth.go`
- `go.mod`
- `docker-compose.yml`

---

## Step 2 — Diff doc against code

For each package README, check:
1. Are all exported functions/methods listed?
2. Are struct field names and types still accurate?
3. Are env variable names, defaults, and descriptions still correct?
4. Are file names still accurate?
5. Are any sections now outdated or missing?

For `docs/architecture.md`, check:
- Does the system diagram still reflect the actual HTTP routes?
- Are the data-flow descriptions accurate?
- Are the Design Decisions still valid?

For `docs/setup.md`, check:
- Do the Docker service port mappings match `docker-compose.yml`?
- Are all env variables in the config still documented?

For `CLAUDE.md`, check:
- Is the Documentation Map still complete?
- Are the tool names still correct?
- Is the architecture summary still accurate?

---

## Step 3 — Apply updates

For each file that has drift, use the Edit tool to apply the minimal change needed to bring the doc in sync with the code. Do not rewrite sections that are still accurate.

If a new exported symbol was added that isn't documented yet, add it.
If something was removed from code, remove it from the docs.
If an env variable default changed in `config.go`, update `docs/setup.md` and the relevant package README.

---

## Step 4 — Report

After updating, output a concise summary:

```
Updated files:
- docs/setup.md: updated Redis port default (6380 → 6379)
- internal/store/README.md: added GetByTags method

No changes needed:
- CLAUDE.md
- docs/architecture.md
- internal/config/README.md
- ... (list remaining unchanged files)
```

If no files needed updating, say so explicitly.

---

## Usage notes

- Only update what has actually changed. Do not cosmetically reformat unchanged sections.
- Preserve the existing heading structure and table style of each file.
- If you are unsure whether something changed, keep the existing docs and note it in the report.
