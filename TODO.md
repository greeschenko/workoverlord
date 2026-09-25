# TODO.md — Current work

Legend: `[x]` done · `[ ]` open · red-phase items are the specs that must fail
before implementation.

## Stage 1 — Note core + graph API

### Red phase (specs) → Green

- [x] Domain red: note lifecycle tests (promote/demote/validate/soft delete)
- [x] Domain red: relation tests (validation, canonicalization, derived blocks)
- [x] Domain red: graph tests (DAG parents, cycles, demote guards)
- [x] Domain green: entities, value objects, pure domain services
- [x] Storage red: conformance suite (`storetest`) + memory/SQLite adapter tests
- [x] Storage green: `repository.Store` ports, memory adapter, SQLite adapter
- [x] Application red: use-case tests (create/promote/demote, guards, traversal)
- [x] Application green: `NoteService`, `GraphService`
- [x] HTTP red: handler tests (status codes, error envelope, graph queries)
- [x] HTTP green: routes, handlers, error mapping

### Shipping

- [x] `cmd/api` entrypoint, env config, graceful shutdown
- [x] Dockerfile (CGO-free static build, non-root, data volume)
- [x] Makefile, .gitignore
- [x] README.md, AGENTS.md, PLAN.md, TODO.md
- [x] `go vet` clean, `go test ./...` green, live smoke test (graph, cycle
      guard, demote guard, backlinks, persistence across restart)

## Stage 1.5 — Attachments & media ✅ (done)

### Red phase (specs) → Green

- [x] Domain red: attachment aggregate tests (field invariants, filename
      safety `ValidateFilename`, checksum/storage-key identity, privacy,
      soft delete)
- [x] Domain green: `Attachment` aggregate + `ValidateFilename` (safe
      basenames only; clients never influence on-disk paths)
- [x] Storage red: `storetest.CheckAttachments` + `storetest.CheckBlobStore`
      conformance suites
- [x] Storage green: `AttachmentRepository` + `BlobStore` ports; memory
      (repo + blob), SQLite (repo) and disk (blob) adapters
- [x] Application red: upload/list/content/delete use-case tests (privacy
      inheritance, checksum dedupe across notes, deleted note/content guards)
- [x] Application green: `AttachmentService`
- [x] HTTP red: multipart upload, list, Range/206 content, 413 cap, delete
- [x] HTTP green: attachment routes, `http.ServeContent` streaming, error map
      for `invalid_attachment` / `unsafe_filename`

### Shipping

- [x] `BLOB_DIR` + `MAX_UPLOAD_BYTES` env config; disk adapter wired in
      `cmd/api` and Docker
- [x] Content-addressed dedupe (same file attached to N notes = one blob)
- [x] README (endpoints, env vars, architecture) + AGENTS.md invariants

### Deferred (tracked, not built)

- [ ] Blob garbage collection with reference counting (deletes keep bytes)
- [ ] EXIF/GPS metadata scrub for `local-ai` / `cloud-forbidden` media
- [ ] Resumable chunked uploads for very large files
- [ ] S3-compatible `BlobStore` adapter (same port)

## Stage 2 — Scheduler ✅ (done)

### Red phase (specs) → Green

- [x] Domain red: candidate ranking tests (importance, deadline urgency,
      blockers, context filter, goal relevance, effort fit, unblocks,
      cap, determinism, reason-on-every-candidate)
- [x] Domain green: `RankTasks` / `Snapshot` / `SchedulableTask` — pure
      function over a read-only snapshot; hard filters before scoring;
      sorted, capped "now set"; exclusions carry reasons
- [x] Application red: `/now` use-case tests (blockers from `depends_on`,
      unblocks count, goal relevance via `derived_from` and `part_of`,
      deleted-task/privacy guards, never-persists projection test)
- [x] Application green: `SchedulerService.Now` loads snapshot + calls domain
- [x] HTTP red: `GET /api/v1/now` handler tests (ranking order, `limit`,
      `tags`, `available_minutes`, empty set `[]`, bad query → 400)
- [x] HTTP green: scheduler route, handler, query parsing
- [x] README / AGENTS / PLAN / TODO updated; `go vet` + `gofmt` clean;
      `go test ./...` green

### Notes

- Default weights: importance .3 · urgency .3 · unblocks .2 · goal relevance .1
  · effort fit .1; `Weights` override is supported by the domain rule.
- History + recurrence inputs arrive once Stages 3/4 exist.

## Stage 3 — Task instances & recurrence

- [ ] Red: instance materialization tests (one-off = one copy; recurrence
      generates horizon; override flag respected)
- [ ] `TaskInstance` entity + recurrence rule parsing
- [ ] Instance endpoints + scheduler consuming instances

## Stage 4 — Execution history

- [ ] Red: execution record tests (terminal immutability, re-open)
- [ ] `Execution` entity, endpoints
- [ ] Scheduler uses observed effort + deferral patterns

## Stage 5 — AI proposals + privacy

- [ ] Red: proposal validation tests (AI proposal passes same domain
      invariants as human input; rejected proposals leave state untouched)
- [ ] `PlanProposal` / `TaskProposal` types + application flow
- [ ] Privacy-scoped context assembly (per `PrivacyScope` × AI tier)
- [ ] Local-AI and cloud-AI integration behind a port

## Backlog / decisions

### Resolved

- [x] **PATCH task updates**: `task` accepted on `PATCH /api/v1/notes/{id}`
      with partial-merge semantics (see `domain.MergeTaskAttributes`, shared
      with `promote`); `UpdateTaskNote` (dead code) removed; `task` on a
      non-task note → `invalid_task`.
- [x] **Duplicate create sentinel**: `domain.ErrDuplicateNote`; the store
      contract returns it on a duplicate id (memory + SQLite adapters, covered
      by the `storetest` conformance suite); HTTP maps it to `409 duplicate_note`.

### Open

- [ ] Full-text search (needed early by graph clients — decide placement)
- [ ] gRPC alongside HTTP if a client needs it (same application services)
- [ ] Storage evolution review (Postgres / graph) — through ports only
- [ ] Desktop client (Tauri) graph view