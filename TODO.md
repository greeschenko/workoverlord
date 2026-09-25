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

## Stage 2.5a — Task instances & recurrence ✅ (done)

### Red phase (specs) → Green

- [x] Domain red: recurrence validation tests (frequency/interval invariants)
- [x] Domain red: `TaskInstance` entity tests (defaults, status transitions,
      terminal immutability, override) + `Materialize` occurrence-schedule
      tests (one-off = one copy, recurring window, missed-occurrence
      back-window, idempotence, override-slot respect, interval, monthly
      month-end clamping)
- [x] Domain green: `Recurrence` value object (`recurrence.go`),
      `TaskInstance` aggregate + `Materialize` pure function (`instance.go`);
      `Recurrence *Recurrence` on `TaskAttributes` (validate + merge) —
      recurrence requires a due anchor
- [x] Domain green: scheduler consumes instances — `SchedulableTask.Recurring`
      + `HasActionableInstance`, hard filter `no_current_instance`
- [x] Storage red: `storetest.CheckInstances` (roundtrip, missing → NotFound,
      due-asc ordering, terminal kept in series, active-only list, update
      persists, delete)
- [x] Storage green: `InstanceRepository` port (`Create/Get/List/ListActive/
      Update/Delete`); `task_instances` table + `notes.task_recurrence` column
      (fresh schema + `ALTER TABLE` migration tolerating duplicate column);
      memory + SQLite adapters
- [x] Application red: `InstanceService` tests (auto-materialize on create,
      series roll-forward on complete, one-off copy, idempotence, resync on
      rule/anchor change, deleted/non-task guards)
- [x] Application green: `InstanceService` (Materialize/List/Update/Complete/
      Cancel), `NoteService` auto-materialize + resync when wired,
      `SchedulerService.Now` ranks recurring templates via their current
      live instance (template status gates the series)
- [x] HTTP red: instance endpoint tests (materialize/list/patch/complete/
      cancel, `?horizon`, error codes incl. `instance_terminal` 409)
- [x] HTTP green: routes + handlers (`instance_handlers.go`), promote carries
      `recurrence`, error map entries (`invalid_recurrence` /
      `invalid_instance` → 400, `instance_terminal` → 409)
- [x] Docs: README / PLAN / TODO updated; `make test`, `go vet`, `gofmt` clean

### Decisions (locked)

- **Uniform-instances model rejected** (would have broken every existing
  scheduler/HTTP test): instances exist only for opted-in templates
  (`task.recurrence` set). Non-recurring tasks keep ranking from raw notes —
  unchanged behavior.
- `Materialize` is a **pure domain function** returning `[]time.Time`
  (occurrence schedule), never entities; application persists the results.
  One-off = one copy at the due anchor (only when no instance exists yet);
  recurring = occurrences in `[now − period, now + horizon]`, deduped against
  existing instances by `(note, due)` — an occupied slot (any status,
  including override) is never regenerated; horizon ≤ 0 → 14 days.
- Recurrence lives on `TaskAttributes` (`frequency` daily/weekly/monthly,
  `interval ≥ 1`); PATCH merge replaces when non-nil (cannot clear via merge —
  documented limitation, like clearing a deadline). Requires a due anchor.
- Template status gates the series: done/cancelled template = series over →
  `not_actionable` even with open instances. Completing an occurrence rolls
  the series forward only while the template is open.
- Changing `recurrence` or `due_at` on a template resyncs: stale **live**
  instances are hard-deleted (derivative artifacts; terminal history kept),
  then the new schedule is materialized. This avoids cancelled-but-still-
  occupying stale slots silently suppressing new occurrences.
- Scheduler stays a derived projection: instances are read via
  `ListActiveInstances`, never written on the `/now` path.

## Stage 2.5b — Execution history ✅ (done)

### Red phase (specs) → Green

- [x] Domain red: `Execution` entity tests (open default, time defaults,
      validation, close→done/cancelled/deferred records effort + end,
      terminal immutability, deferred→reopenable, reopen guards) +
      `FoldExecutionStats` (deferral count, most-recent-done effort,
      order-independent, open sessions contribute nothing)
- [x] Domain red: scheduler stats — observed effort replaces the template
      estimate for effort fit when > 0; deferral boost raises urgency
      (`clamp01(base + 0.1*min(defers,2))`, caps at 0.2); new reasons
      `observed_effort` / `deferred_pattern` (deferred_pattern only when the
      boost actually moved the score — an overdue task keeps `overdue` only)
- [x] Domain green: `Execution` entity + 4 sentinels
      (`ErrInvalidExecution`/`ErrExecutionTerminal`/`ErrExecutionOpen`/
      `ErrNoOpenExecution`); `SchedulableTask.ObservedEffortMin` +
      `DeferralCount`; `urgencyWithDeferrals`; reasons use *base* urgency for
      deadline labels so a boosted score never mislabels a task overdue
- [x] Storage red: `storetest.CheckExecutions` (roundtrip, missing →
      ErrNotFound, started-asc ordering incl. tie-break by id, terminal kept
      in history, list-all across notes, update persists incl. deferred →
      reopen clears `ended_at`)
- [x] Storage green: `ExecutionRepository` (`Create/Get/List/Update`) +
      `EffortStatsRepository.ListAllExecutions` ports on the combined
      `Store`; `executions` table (fresh schema; no migration needed —
      table-only addition like `task_instances`); memory + SQLite adapters
- [x] Application red: `ExecutionService` tests (start opens a session with
      the injected clock, one open per note `ErrExecutionOpen`, non-task /
      missing-note guards, end records outcome + effort, end with no open
      `ErrNoOpenExecution`, defer→reopen→end again, terminal reopen rejected,
      list oldest-first)
- [x] Application green: `ExecutionService` (Start/End/Reopen/List) wired
      into `Services` + `WithClock`; `SchedulerService.Now` folds the
      read-only stats port into the snapshot — the `/now` path still never
      writes task state
- [x] HTTP red: execution endpoint tests (start/list/end lifecycle, start on
      non-task → `invalid_execution` 400, second start → `execution_open`
      409, end without session → `no_open_execution` 409, bogus outcome →
      `invalid_execution` 400, defer→reopen, terminal reopen →
      `execution_terminal` 409)
- [x] HTTP green: routes + handlers (`execution_handlers.go`);
      `mapError` entries (`invalid_execution` → 400, `execution_terminal` /
      `execution_open` / `no_open_execution` → 409); `mapError` table test
      extended
- [x] Docs: README / PLAN / TODO updated; `make test`, `go vet`, `gofmt` clean

### Decisions (locked)

- **Executions are note-level** (`note_id`), not instance-level. The same
  history feeds every view of the task, and the bounded scope keeps this
  stage small; instance-level attribution arrives later if the stats demand
  it.
- Statuses: `open` / `done` / `cancelled` / `deferred`. `done` and
  `cancelled` are **terminal and immutable** (`execution_terminal` 409);
  same-status close on a terminal record is a harmless no-op.
- `deferred` is the only way back to `open` (reopen), and reopening clears
  `ended_at` — the reopened session is a fresh one.
- One open session per note: `Start` fails with `execution_open` 409 while
  one is open; `End` with no open session fails `no_open_execution` 409.
- **Effort** is recorded when a session closes (`effort_min`, must be ≥ 0).
  The scheduler's `ObservedEffortMin` is the most recent *done* session's
  effort (0 = no history → template estimate still rules); `DeferralCount`
  is the number of deferred sessions. Both enter the snapshot through the
  read-only `EffortStatsRepository` — the `/now` read path never writes.
- Deferral urgency boost caps at two defers (max +0.2) and clamps to 1;
  deadline labels (`overdue`/`near_deadline`) derive from *base* urgency so a
  boosted score never mislabels a not-yet-due task. Existing scheduler
  scores/tests are untouched: new inputs default to 0.
- API: `POST/GET /api/v1/notes/{id}/executions`, `POST
  /api/v1/notes/{id}/executions/end` (body `{status, effort_min}`), `POST
  /api/v1/executions/{id}/reopen`.

## Stage 5 — AI proposals + privacy

- [x] Red: proposal validation tests (AI proposal passes same domain
      invariants as human input; rejected proposals leave state untouched)
- [x] `PlanProposal` / `TaskProposal` types + application flow
- [x] Privacy-scoped context assembly (per `PrivacyScope` × AI tier)
- [x] Local-AI and cloud-AI integration behind a port

## Stage 6 — Full-text search ✅ (done)

Purpose: the missing "find" primitive — graph clients and capture need instant
lookup by title/body/tags that the exact-list filters cannot give.

### Red phase (specs) → Green

- [x] Domain red: search-query parsing + relevance ranking tests (token &
      prefix match, title > body > tags weighting, type/tag filters,
      deterministic tie-break, empty/whitespace query rejected)
- [x] Domain green: pure `RankSearchResults` over a read-only candidate set; a
      `SearchQuery` value object with the same invariants as a human query
- [x] Storage red: `storetest.CheckSearch` conformance suite (recall matching,
      prefix + case-insensitivity, deterministic ordering, deleted excluded,
      type/tag filter support, index sync on update) — memory and SQLite
      adapters behave identically
- [x] Storage green: `SearchRepository` port; SQLite FTS5 virtual table
      (`notes_fts`) kept in sync on note create/update/soft-delete, legacy
      databases backfilled on open; memory adapter mirrors the semantics
      in-process
- [x] Application red: search use-case tests (query + type/tag filters, deleted
      notes excluded, ranked hits with fields, empty query → sentinel
      `invalid_search_query`, cap)
- [x] Application green: `SearchService` (parse → store recall → domain rank)
- [x] HTTP red: `GET /api/v1/search?q=&type=&tag=&limit=` handler tests + error
      envelope (`invalid_search_query`, `invalid_note_type`, `bad_request`) + cap
- [x] HTTP green: route + handler
- [x] Docs: README / PLAN / TODO updated; `make test`, `go vet`, `gofmt` clean

### Decisions (locked)

- **Placement**: backend SQLite FTS5 (storage behind ports, nothing
  client-side). The `SearchRepository` port keeps a future graph store able to
  index. Note: the store owns **recall** (which notes match); ranking/capping
  stay in the domain — `q.Limit` is deliberately NOT a recall cap.
- **Index sync shape**: eager on write paths (create/update/soft-delete), same
  transactions as the note writes; legacy databases backfilled once on open.
- Recall contract: all query terms must match as word prefixes in
  title/body/tags, case-insensitive, `domain.Tokenize` is the single word
  definition, deterministic order (created_at asc, id asc).

## Stage 7 — Next action per goal (scheduler depth) ✅ done

Purpose: answer "now" one level up — given a goal/plan, what is the next
concrete action? A derived projection, same discipline as `/now`.

### Red phase (specs) → Green

- [x] Domain red: goal → next-action projection tests (`GoalDescendants`
      walking `derived_from` / `part_of` lineage to actionable descendants,
      rank via the `/now` scoring rule, cycle-safe, depth-capped/bounds-
      checked, goal with no actionable descendant → empty projection, goal
      guards: nil/deleted/non-goal)
- [x] Domain green: pure `NextAction` projection (`RankNextActions`) over a
      read-only snapshot — derived, never persisted
- [x] Application red: `GET /api/v1/goals/{id}/next` use-case tests (missing /
      non-goal / deleted goal guards, never-writes assertion, deleted
      descendants excluded, cap)
- [x] Application green: `GoalService.Next` loads snapshot + calls the domain
      (shared `loadSchedulerSnapshot` builder extracted from `/now` so both
      projections rank identical data)
- [x] HTTP red: handler tests (shape, cap, error envelope) + `not_goal` in the
      error-map contract
- [x] HTTP green: route + handler
- [ ] Optional synergy (deferred — not part of this stage's commit): draft a
      `PlanProposal` for a goal with no actionable next step (Stage 5
      pipeline) — a separate small red/green cycle, revisit when the proposal
      pipeline gains a real provider
- [x] Docs: README / PLAN / TODO updated; `make test`, `go vet`, `gofmt` clean

Note: "deleted targets excluded" is enforced at the application boundary —
the snapshot only projects live notes, so soft-deleted descendants never
reach the ranking. The domain cannot see deleted state in `SchedulableTask`
(by design, same as the scheduler).

## Backlog / decisions

### Resolved

- [x] **PATCH task updates**: `task` accepted on `PATCH /api/v1/notes/{id}`
      with partial-merge semantics (see `domain.MergeTaskAttributes`, shared
      with `promote`); `UpdateTaskNote` (dead code) removed; `task` on a
      non-task note → `invalid_task`.
- [x] **Duplicate create sentinel**: `domain.ErrDuplicateNote`; the store
      contract returns it on a duplicate id (memory + SQLite adapters, covered
      by the `storetest` conformance suite); HTTP maps it to `409 duplicate_note`.
- [x] **AI proposal kinds**: `task` proposals are delta merges on an existing
      task note (nil = leave untouched, exact PATCH semantics); `plan`
      proposals create a new note, optionally under an existing `part_of`
      parent. Both validate first; rejected proposals never touch state.
      Sentinels: `invalid_proposal` → 400, `invalid_ai_tier` → 400,
      `ai_unavailable` → 503.
- [x] **AI tier boundary**: the pruning rule is fail-closed —
      `public` → any tier, `local-ai` → local only, `cloud-forbidden` → no
      tier, unknown scope → no tier. Context assembly uses the **provider's
      own tier** (where data physically travels); deleted notes are pruned
      unconditionally. `GET /api/v1/ai/context?tier=` exposes the pruning.
- [x] **AI provider port**: `repository.AIClient` (local or cloud, swappable);
      the deterministic `internal/ai.Stub` is the reference adapter. Real
      Ollama/OpenAI clients can implement the same interface later. No
      provider configured → generation fails closed; applying never depends
      on a provider.

### Possible future stages (not scheduled yet)

- [ ] **Real AI providers** — Ollama (local) + OpenAI (cloud) adapters behind
      `repository.AIClient`, env-configured, JSON-schema-guided proposal
      extraction (completes Stage 5 end-to-end)
- [ ] **gRPC alongside HTTP** if a client needs it — same application services,
      new delivery facade
- [ ] **Storage evolution review** (Postgres / graph) — through ports only
- [ ] **Desktop client (Tauri) graph view** (Canvas/WebGPU)
- [ ] **Blob GC + EXIF/GPS media scrub** (tracked under Stage 1.5 "Deferred";
      prerequisite if attachments ever enter AI context)