# PLAN.md — Roadmap

The system answers **"What should I do now?"** in stages. Each stage ships
green with its own TDD red phase before the next begins.

## Stage 1 — Note core + graph API ✅ (done)

- Domain: universal `Note`, task promotion (`promote`/`demote`), relations
  (`part_of` DAG · `depends_on` acyclic · `related_to` undirected ·
  `derived_from` · derived `blocks`), privacy scope, soft delete.
- Ports + adapters: `repository.Store` interface, in-memory + SQLite adapters
  sharing one conformance suite.
- Application: note use cases, relation validation with graph guards
  (cycle / duplicate / self), neighborhood graph traversal, roots /
  children / parents / backlinks.
- Delivery: HTTP/JSON under `/api/v1`, stable error envelope.
- Run anywhere: local process, Docker (CGO-free static binary), VPS via env.
- Docs: README / AGENTS / PLAN / TODO.

## Stage 1.5 — Attachments & media ✅ (done)

- `Attachment` aggregate (own root, references a note by id): filename is a
  validated safe basename, privacy inherited from the note at upload time,
  soft delete.
- Two ports: `AttachmentRepository` (metadata rows) + `BlobStore` (bytes).
  Adapters: SQLite + memory for metadata; disk + memory for blobs, all
  sharing the conformance suites.
- Blobs are **content-addressed** by SHA-256: identical files dedupe to one
  blob across notes; a client-supplied filename can never determine the
  on-disk path.
- Delivery: multipart upload with a size cap, list, streamed content with
  `Range` → `206`, soft delete. Streaming via `http.ServeContent`.
- Media bytes never touch SQLite; `BLOB_DIR` is outside the database.

## Stage 2 — Scheduler ✅ (done)

- `GET /api/v1/now` is a **derived projection** computed by a pure domain
  function (`domain.RankTasks`) over a read-only snapshot — the store is only
  queried, never written; task state is never mutated on the read path.
- **Hard filters run first**: not-actionable (done/cancelled → `not_actionable`),
  tasks with open blocking dependencies (`blocked`), tasks outside the requested
  context tags (`wrong_context`). Exclusions carry their reason too.
- **Deterministic weighted scoring** (defaults): importance .3 · urgency .3
  (linear over a 7-day horizon, overdue = 1) · unblocks .2 (open dependents,
  normalized by 3) · goal relevance .1 (`derived_from`/`part_of` lineage reaching
  a goal note, depth-capped and cycle-safe) · effort fit .1 (estimate vs the
  `available_minutes` window). Ties break by note id.
- **Explainable**: every candidate carries ≥1 reason (`high_importance`,
  `overdue`, `near_deadline`, `unblocks`, `goal_relevance`, `effort_fit`, or
  `no_priority_signals`).
- **Capped "now set"**: `limit` (default 10), optionally narrowed by `tags`
  (context) and `available_minutes`.
- Recurrence pressure and execution-history inputs arrive with Stages 3 + 4.

## Stage 3 — Task instances & recurrence

- `TaskInstance` = a scheduled occurrence of a task note (always create dated
  copies for uniformity; one-off tasks get exactly one).
- Recurrence rule lives on the task note; instances are materialized over a
  horizon.
- Instance dates match the rule unless explicitly overridden (flagged).
- Scheduler consumes instances instead of raw task notes.

## Stage 4 — Execution history

- `Execution` records: start/end, outcome (done/deferred/cancelled/partial),
  effort spent, note, context snapshot.
- Feeds the scheduler: observed duration, deferral patterns, context
  tendencies.
- Immutable-after-terminal transitions (explicit re-open only).

## Stage 5 — AI proposals + privacy

- AI → `Proposal` → application layer → domain validation → state.
  AI never writes state directly.
- Proposal kinds: `PlanProposal`, `TaskProposal`, suggestions.
- Privacy-scoped context assembly: only notes whose `PrivacyScope` permits the
  target AI tier enter the prompt. Local-AI-only and cloud-forbidden notes
  are pruned for the wrong tier.

## Cross-cutting concerns (deferred until needed)

- Full-text search (graph clients need it early — reconsider placement).
- Graph rendering on Canvas/WebGPU in the Tauri/desktop client.
- Sync / multi-device (deliberately undecided).
- Storage evolution (Postgres, document, graph) — only through ports.

## Principles

1. Domain model and business rules first; storage/UI/sync last.
2. Red phase first for every feature.
3. AI is an assistant, not the domain.
4. Same binary runs locally, in Docker, on a VPS, later in the cloud.