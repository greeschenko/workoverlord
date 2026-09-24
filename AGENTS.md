# AGENTS.md — Operating rules for AI agents in this repo

Everyone (human or AI) that changes code here must follow these rules.

## 1. Architecture (DDD, strict dependency direction)

```
delivery/http   →  application  →  domain
                ↘                ↘
application     →  repository (ports)  ←  storage/* (adapters)
```

- **domain** — entities, value objects, invariants, pure domain services. It has
  **zero external dependencies** and must never import `repository`, `storage`,
  or `delivery`. Cycle/rule checks are pure functions over snapshots
  (e.g. `domain.ValidateNewRelation(rels, r)`); the application layer loads the
  snapshot and calls them.
- **application** — use cases. Orchestrates domain + ports. No HTTP knowledge,
  no SQL knowledge.
- **delivery/http** — thin handlers: parse → call service → respond. Business
  rules never live here.
- **repository** — interfaces only (the ports). Storage choice is deliberately
  NOT decided long-term; SQLite is a stage-1 adapter, not the architecture.
- **storage/** — adapters. Each adapter must pass the shared conformance suite
  in `internal/repository/storetest` so behavior is identical across stores.

If you import `domain` into `delivery` directly, you broke the direction.

## 2. TDD — red first. Every feature.

1. Write the failing test that encodes the business rule (the spec).
2. Run `go test` — see it fail (red).
3. Implement the smallest thing that makes it pass (green).
4. Refactor.

Do not skip the red phase. Tests are the specification; the code implements it.
When a test and the code disagree, decide which encodes the *correct* rule and
fix the other explicitly — never silently tune a test to match behavior you
haven't reasoned about.

## 3. The domain rules (do not regress)

- `Note` is the universal block; a note is a task **iff** `Type == task` and
  `Task != nil` (validated on every write).
- Promote: info → task only. Demote: task → info, blocked while the note has
  children (`part_of`) or dependents (`depends_on`).
- `part_of` is a **DAG** — multiple parents allowed (Obsidian-style), cycles
  rejected.
- `depends_on` and `derived_from` are acyclic. `blocks` is **derived** from
  `depends_on` and must never be stored (`RelationKind.Storable()`).
- `related_to` is undirected and canonicalized (a→b is the only form).
- Deletion is **soft**; relations to a deleted note survive (stable IDs keep
  graph clients intact).
- Statuses/errors are surfaced as domain sentinels (`domain.Err*`) and mapped
  to HTTP codes **only** in `delivery/http/errors.go`. Client codes are part of
  the public contract.
- **Attachments**: `Attachment` is its own aggregate referencing a note by id.
  Filenames must pass `domain.ValidateFilename` (safe basename only — never
  use a client-supplied filename in a filesystem path). Blobs are
  **content-addressed** by SHA-256 (`StorageKey` must equal `Checksum`), so
  identical files dedupe. Metadata lives in SQLite via `AttachmentRepository`;
  bytes live in a `BlobStore` (disk now, object storage later behind the same
  port). Privacy is **inherited from the note at upload time**; soft-deleted
  attachments' bytes are never served.
- **Scheduler**: `GET /api/v1/now` is a **derived projection, never persisted**.
  `domain.RankTasks` is a pure function over a read-only snapshot; the
  application builds the snapshot from ports and never writes task state on the
  read path. Hard filters (not-actionable, blocked deps, wrong context) run
  before weighted scoring; every candidate and every exclusion carries a
  reason; ordering is deterministic (ties break by note id).

## 4. Privacy discipline

`PrivacyScope` (`public` / `local-ai` / `cloud-forbidden`) lives on notes from
day one. When AI features are added, context assembly must prune anything not
explicitly allowed for the target AI tier. AI proposes; it never writes state
directly.

## 5. Go conventions

- stdlib `net/http` routing; no frameworks unless discussed.
- `internal/repository/storetest` is the behavioral contract for storage — any
  new adapter must pass it.
- Keep packages small and single-purpose; names are self-explanatory.
- `gofmt` + `go vet` clean before finishing; run `make test`.
- Config arrives via env vars (`config` package); the binary is deployment-agnostic.

## 6. Don't do this (yet)

- No premature storage sync, CRDT, event sourcing, or cloud architecture.
- Don't hardcode storage beyond the repository ports.
- Don't invent new relation kinds without updating `domain/relation.go`,
  `graph.go` checks, the error map, and the conformance tests.
- Don't mutate the graph in the read path: candidate/scheduler output is a
  derived projection, never task state.