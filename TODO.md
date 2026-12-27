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

- [x] Blob garbage collection with reference counting — built in Stage 8
- [x] EXIF/GPS metadata scrub for uploaded media — built in Stage 8 (scrub runs
      at upload for every format we can walk, regardless of privacy tier; the
      tier only ever prunes what an agent may *see*, it does not justify storing
      GPS at rest)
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

## Stage 5 — AI proposals + privacy (removed in Stage 34)

> Historical note: the proposal pipeline and providers from this stage were
> removed in Stage 34. Only the `AITier`/`PrivacyScope.AllowsAI` privacy
> boundary remains, shared by MCP and OpenCode chat context.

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

## Stage 8 — Blob GC + media scrub ✅ done

Purpose: close the Stage 1.5 deferred pair — stop storing what we cannot
guarantee is clean (EXIF/GPS dies at the upload boundary) and stop keeping
blob bytes forever (explicit GC with reference counting).

### Red phase (specs) → Green

- [x] Media red: `internal/media` scrub specs — JPEG with GPS/XMP/IPTC/COM
      loses all of it while Orientation=6 and JFIF survive and the output
      still decodes; PNG tEXt/eXIf/tIME dropped, output still decodes; WebP
      EXIF/XMP dropped, structural walk intact; pass-through byte-identical
      for text/mp4/RIFF-AVI/GIF/tiny/empty; `ErrMalformed` for truncated
      JPEG (mid-segment, EOF-at-marker, bad length, garbage marker), PNG
      without IEND, WebP cut mid-chunk; malformed-Exif-in-sound-JPEG →
      segment dropped, no error
- [x] Media green: streaming `Scrub` (magic-byte sniff, constant memory, no
      re-encode) — allow-lists only, JPEG Exif rebuilt down to Orientation
- [x] Domain red: `GarbageCollect` specs (live rows never freed, orphans from
      the blob listing freed, grace cutoff purges only old tombstones, shared
      key survives while any survivor references it, purged shared key freed
      once, cutoff nil = orphan-only, sorted deterministic output, snapshot
      never mutated) + `Scrubbed` flag spec
- [x] Domain green: pure `domain.GarbageCollect(rows, blobKeys, cutoff)` +
      `GCPlan`; `Attachment.Scrubbed` field
- [x] Storetest red: `ListAllAttachments` (ordered, tombstones included),
      `PurgeAttachments` (raw mechanism, idempotent, missing ids skipped),
      `BlobStore.List` (empty → non-nil, sorted, no dupes, deletions
      visible), `Scrubbed` roundtrip — storage adapters fail the interface
- [x] Storetest green: memory + SQLite implementations, `scrubbed` column
      (schemaSQL + duplicate-column-tolerant ALTER migration), all three
      adapter suites pass
- [x] Application red: scrub-on-upload integration (GPS JPEG → scrubbed,
      key/hash/size cover the *scrubbed* bytes, flag persisted; PNG private
      chunk gone and still decodable; video byte-identical and
      `scrubbed=false`; malformed JPEG → `ErrInvalidAttachment` and zero
      blobs left), `GarbageCollect` use case (purge/freeze counts, shared-key
      protection end-to-end, orphan-only mode), default grace = 30 days
- [x] Application green: `media.Scrub` wired into `Upload` before
      `blobs.Put`; `AttachmentService.GarbageCollect` + `GCReport`;
      `WithAttachmentPurgeGrace`
- [x] HTTP red: `POST /api/v1/admin/gc` (200, numeric-zero report, spares
      live attachments and their bytes), `scrubbed` in upload JSON (true for
      scrubbed PNG, present-and-false for pass-through), malformed JPEG →
      400 `invalid_attachment`
- [x] HTTP green: route + `adminGC` handler (error mapping already covered
      by the locked `errors_test` contract)
- [x] Config red/green: `ATTACHMENT_PURGE_GRACE_DAYS` — default 30, explicit
      `0` honored (orphan-only, unlike `getenvInt64` zero-rejection),
      negative/invalid → default; wired into `cmd/api`
- [x] Docs: README / PLAN / TODO updated; `make test`, `go vet`, `gofmt` clean

### Decisions (locked)

- Scrub runs **on upload** in `AttachmentService.Upload` before `blobs.Put`
  (disk Put = temp + atomic rename, so a mid-stream scrub error aborts the
  whole upload with no partial blob — streaming transform chosen over eager
  parse).
- Formats: JPEG/PNG/WebP scrubbed with stdlib only (no re-encode, no new
  deps); HEIC/video/audio pass through untouched with `scrubbed=false`.
- Allow-lists everywhere: unknown markers/chunks are dropped, never kept.
- GC: grace purge, `ATTACHMENT_PURGE_GRACE_DAYS` default 30, `0` =
  orphan-only; trigger is the explicit admin endpoint, no ticker — the
  upload-vs-GC race is documented, not engineered around.
- `scrubbed` bool in attachment metadata; no domain invariant on it.

## Stage 9 — Mind-map backend: snapshot, positions, reusable file nodes ✅ done

Purpose: give the future canvas client everything it needs in one read —
the whole graph, manual positions, reusable file nodes — without changing the
domain model of notes.

### Red phase (specs) → Green

- [x] Domain red: `CanvasNode` value object (closed kind set, non-empty id,
      finite coordinates, origin valid) + `AttachmentLink` (both endpoints
      required) + attachment `Width`/`Height` (default 0×0, negative rejected)
- [x] Domain green: `domain.CanvasNode`/`CanvasNodeKind`, `AttachmentLink`,
      `ErrInvalidCanvasNode`; dimension fields on `Attachment`
- [x] Storetest red: `CheckCanvasNodes` (empty → non-nil, upsert insert +
      overwrite, bulk ordering by `(kind, id)`, note/attachment id spaces
      distinct, invalid batch rejected and nothing written, empty no-op) +
      attachment links (link/unlink idempotent, listing ordered, linked notes
      appear in `ListAttachments`, owner dedupe, missing → `ErrNotFound`,
      deleted note → `ErrNoteDeleted`, deleted attachment → `ErrNotFound`,
      purge removes links) + dimensions roundtrip
- [x] Storetest green: memory + SQLite (`canvas_nodes`, `attachment_links`,
      `width`/`height` + tolerant ALTER migrations)
- [x] Application red: `GraphService.Snapshot` (arrays non-nil, deleted
      excluded/included, stable + write-sensitive etag), `CanvasService`
      (validation, `UpdatedAt` stamping, overwrite), `AttachmentService.Link`
      guards, upload dimension capture (PNG 5×3, video 0×0)
- [x] Application green: `GraphSnapshot` + `Snapshot`, `CanvasService`,
      `AttachmentService.Link/Unlink`, 1 MiB head probe for dimensions
- [x] HTTP red: `GET /api/v1/graph` (shape + etag), canvas GET/PUT
      (`invalid_canvas_node`), link/unlink endpoints + `invalid_canvas_node`
      in the locked error map
- [x] HTTP green: routes + handlers (`snapshot`, `canvas_handlers.go`)
- [x] Docs: README / PLAN / TODO updated; `make test`, `go vet`, `gofmt` clean

### Decisions (locked)

- Canvas positions are **user state**, persisted; a deterministic fallback
  covers nodes without one, and the read path never writes. `arrange` will be
  a client-side command that writes positions (undoable), not a server mode.
- Positions are addressed by `(kind, id)` — one id space for notes and file
  nodes; a rejected batch writes nothing.
- Attachments stay one aggregate with `note_id` as **origin** (privacy) plus
  explicit many-to-many `AttachmentLink`s for reuse. Links are not relation
  kinds; purging an attachment deletes its links in the same transaction.
- `etag` is a content fingerprint (counts + max `updated_at`), not a
  monotonic revision — a second concurrent client would need a real revision
  or SSE, deferred until that exists.
- Dimensions come from a bounded 1 MiB probe through stdlib decoders; WebP
  intentionally stays 0×0 (client thumbnails compute aspect ratio).

## Stage 10 — Mind-map client (React + Canvas 2D) ✅ done

Purpose: make the graph visible and navigable — a free canvas where every
note and file node has a place, manual placement wins, and an explicit
arrange command re-lays the map out.

### Red phase (specs) → Green

- [x] Monorepo scaffold: `client/` with Vite + React 19 + TypeScript + MUI,
      dev proxy to the Go API, `.gitignore` and Makefile targets
      (`client-install/dev/build/test`, `test-all`)
- [x] Pure-logic red (Vitest): `fallbackLayout` (deterministic, stored
      positions respected, every node placed without collisions, file nodes
      near their anchor), `arrangeLayout` (deterministic, single root centred,
      children farther out, attachments parked, cycle-safe), viewport
      (roundtrip, pan, zoom-at-cursor anchoring, clamps), graph index
      (deterministic node order, edge set = relations + owner + links deduped,
      owned+linked attachments deduped, dangling refs skipped, key roundtrip)
- [x] Pure-logic green: `src/layout/layout.ts`, `src/canvas/viewport.ts`,
      `src/model/graph.ts`
- [x] Canvas green: imperative renderer (nodes, typed edges with arrows,
      dashed attachment links, selection/hover, dot grid), pointer
      interaction (drag node, pan, wheel zoom), DPR-aware sizing
- [x] UI green: MUI toolbar (arrange/fit/reload + etag), read-only node drawer
      (note metadata/task/body/attachments; file node "used by"), error alert
- [x] Thumbnails green: decode + downscale + IndexedDB cache keyed by the
      content address, no server work
- [x] Keyboard router scaffold: modal > editable > canvas priority; `a`
      arrange, `f` fit, `Esc` close
- [x] Gates: `tsc --noEmit`, `vite build`, Vitest green, Go gates green;
      smoke test against the real API (note → canvas PUT 204 → snapshot)
- [x] Docs: README / PLAN / TODO updated

### Decisions (locked)

- React + MUI chosen for ready-made overlays; the graph itself is drawn
  imperatively — no per-node React reconciliation.
- Layout is computed on the client; the server stores positions only.
  `fallbackLayout` never writes; `arrange` is an explicit command whose result
  is one bulk upsert (undoable later as one operation).
- Positions are node centres in world space; `arrange` is a radial tidy tree
  over `part_of` (a DAG — first parent wins deterministically) with file nodes
  parked next to their anchor.
- Thumbnails are a client cache (IndexedDB by content address). Server-side
  derivatives stay deferred.
- Keyboard routing priority is fixed now (modal > editable > canvas) so the
  Vim engine can be dropped in without fighting MUI focus traps.

## Stage 11 — Files on the map: drop, paste, reuse ✅ done

Purpose: make capture and reuse first-class on the canvas — a file can enter
the map from the OS or the clipboard, and one stored file can serve several
notes without duplicating bytes.

### Red phase (specs) → Green

- [x] Client red: `pastedFilename` (extension map, MIME-subtype fallback, safe
      basename, deterministic timestamp) and link helpers
      (`attachmentsLinkableTo` excludes owned+linked, `notesUsingAttachment`
      splits owner/linked, `linkableNotesForAttachment` excludes owner+linked,
      unknown attachment → no candidates)
- [x] Client green: `src/attachments/paste.ts` + `src/model/links.ts`, API
      methods (`uploadAttachment` multipart, `linkAttachment`,
      `unlinkAttachment`)
- [x] Canvas: drag-over highlight + drop routed by hit-test (note targets
      only; background/file-node drops hint instead of guessing)
- [x] Paste: clipboard files upload to the selected note; unnamed blobs get
      safe generated names; priority modal > editable > canvas
- [x] Drawer actions: attach via file picker, link existing file to a note,
      link a file node to a note, per-edge unlink; owner shown as privacy
      origin (not removable)
- [x] Snapshot reload preserves on-screen positions (server positions overlay
      local; new nodes get the fallback) and selects the freshly uploaded file
- [x] Gates: `tsc`, `vite build`, Vitest (26 tests), Go gates; live smoke test
      (upload → link 204 → list on reuser → unlink 204)
- [x] Docs: README / PLAN / TODO updated

### Decisions (locked)

- A drop target must be a **note**; attachments are files, not containers.
  Guessing a target (e.g. an auto-created inbox) is postponed until the UX
  demands it.
- Clipboard blobs are renamed only when unnamed/browser-named; copied files
  keep their names. Generated names are UTC-stamped and path-safe.
- There is exactly one owner per attachment (`note_id`, privacy origin) plus
  explicit many-to-many links; the owner edge is not removable.
- After any write the client reloads the snapshot but never loses local
  positions — layout is still derived, positions are still user state.
- No backend changes in this stage: Stage 9's endpoints already cover it.

## Stage 12 — Vim engine (keyboard-first navigation) ✅ done

Purpose: the map must be fully navigable without a mouse, in the Vim muscle
memory of `hjkl`/`gg`/`/` — the feature that makes this project different from
a generic canvas.

### Red phase (specs) → Green

- [x] Engine red: key grammar tests (hjkl defaults, digit counts, leading
      zero, `gg`/stray key after `g`, `zz`, `G`, a/f/Enter/Esc, count cleared
      by Escape, unknown keys, `/` opens search, typing is literal and never
      navigates, Enter commits + remembers the query, Backspace edits, Escape
      cancels)
- [x] Engine green: pure `reduce(state, key)` → commands; modes normal/search;
      counts and prefixes; closed command union
- [x] Navigation red: nearest-in-direction, behind-the-cursor ignored,
      sideways-drift penalty, deterministic ties, missing origin, roots
      top-left order, cycle fallback, `ensureVisible` edges, `centerOn`
- [x] Navigation green: `nextInDirection`, `navNodes`, `rootNodeKeys`,
      `ensureVisible`, `centerOn`
- [x] Search red/green: case-insensitive title/tag matching, empty query, order,
      `cycleMatch` wraparound both directions
- [x] Hook: window keydown → engine → commands; modal/editable priority;
      consumed keys preventDefault; first move selects the first root;
      search preview/commit/cancel with selection restore; `n`/`N` counts
- [x] UI: persistent non-modal detail panel; Vim status line (mode, pending
      count/prefix, `/query`, match position, selection, hints)
- [x] Canvas: auto-scroll to keep selection visible; `zz`/Enter centring
- [x] Docs + gates: `tsc`, `vite build`, Vitest (60), Go gates

### Decisions (locked)

- The engine is pure and DOM-free; the hook owns the event listener and keeps
  context in refs so it registers once.
- Panel is **persistent, not modal** — navigation continues while it is open.
  Only picker dialogs (MUI modals) take the keyboard.
- `gg`/`G` traverse roots ordered **top-left first** (y, then x, then key); a
  cycle falls back to all nodes so keys never dead-end.
- `j`/`k` follow screen space (y grows downwards); sideways drift is penalised
  1.5× so direct neighbours beat diagonals.
- `Enter` and `zz` both centre the selection (discoverable vs Vim-native).
- `/` searches the **loaded snapshot** (title/tags/filename) for instant
  recall; the server's full-text search remains the content-search endpoint.
- Counts are parsed from day one even where they are trivial (`3g` is
  ignored); this keeps the grammar ready for editing commands.

## Stage 13 — Editing: create, rename, delete, move, undo + body editor ✅ done

Purpose: the map becomes writable from the keyboard — Vim's editing verbs
applied to nodes — and every operation is reversible.

### Red phase (specs) → Green

- [x] Backend red: domain `Note.Restore`; storetest restore (live again,
      `updated_at` stamped, idempotent on live, `ErrNotFound`); search test
      proving restore re-indexes; application use case; HTTP
      `POST /notes/{id}/restore`
- [x] Backend green: `Note.Restore`, `NoteRepository.Restore` (memory +
      SQLite with FTS re-add in the same transaction), `NoteService.RestoreNote`,
      route + handler
- [x] Client red: engine editing commands (`i`, `e`, `o`, `O`, `Tab`, `dd`,
      `m`, `u`; `d` pending prefix resets on a stray key) + pure edit plans
      (`siblingParents`, `movePlan` same/different/multi-parent,
      `descendantNoteIDs` subtree + cycle safety)
- [x] Client green: engine command union (`move-note` kept distinct from
      navigation `move`), `editing/plans.ts`
- [x] API client: create/update/delete/restore note, add/remove relation
- [x] UI: rename line, create flows, delete, move picker, undo stack with
      depth indicator, drawer action buttons
- [x] Body editor: CodeMirror 6 + vim + markdown; Escape owned by vim
- [x] Gates: `tsc`, `vite build`, Vitest (72), Go tests/vet/gofmt; live smoke
      of the whole edit loop
- [x] Docs: README / PLAN / TODO updated

### Decisions (locked)

- Deletion stays soft; `restore` is its explicit inverse (and the undo path).
  The stable id means surviving relations come back automatically.
- Created notes default to `info` / `Untitled`. `o` copies the selected note's
  `part_of` parents (sibling), `Tab` links under the selection (child), `O`
  creates a root. Creation immediately selects the node and opens rename.
- `m` is a **move**, not a link: all `part_of` parents are replaced by one.
  The picker hides the note and its subtree; the server still enforces DAG
  validity (409 on cycles).
- Undo is a client-side stack of inverse API operations (`u`), not event
  sourcing on the server. No redo yet; a failed undo stays on the stack.
  Attachment operations are outside undo in this stage.
- The body editor is CodeMirror 6 with the vim keymap; Escape belongs to vim,
  so the dialog closes via Cancel/backdrop, and Save patches `body`.
- Navigation and editing share one engine; `move` (navigation) and `move-note`
  (editing) are deliberately distinct command names.

## Stage 14 — Command palette + editor polish ✅ done

Purpose: make every feature discoverable without memorising keys, and polish
the body editor (ex commands, lazy loading).

### Red phase (specs) → Green

- [x] Engine red/green: `:` emits `command-open`; the palette input owns the
      keyboard while open (no second text mode in the state machine)
- [x] Registry red/green: prerequisite enablement (note commands disabled
      without a note), label/id/keyword filtering (case-insensitive),
      registry-order stability, empty query lists all enabled, each command
      invokes exactly its handler
- [x] UI: `CommandBar` (filtered list, highlight, ↑/↓/Tab, Enter, Esc,
      auto-focus) + `Ctrl/Cmd+P` alias for non-Latin layouts
- [x] Body editor: `:w` / `:q` / `:wq` via `Vim.defineEx` with refs to live
      callbacks; Escape still belongs to vim
- [x] Lazy-loaded editor chunk (`React.lazy` + `Suspense`) and a documented
      chunk-size limit
- [x] Docs + gates: `tsc`, `vite build`, Vitest (78), Go tests/vet/gofmt

### Decisions (locked)

- The palette is **not** a new engine mode: `:` only opens it; the input
  handles typing/filtering/selection locally. This keeps editable-field
  priority intact and avoids duplicating text state.
- Commands are pure registry data with a `CommandContext` of callbacks; the
  same handlers serve keys, buttons and palette, so behavior cannot diverge.
- `needs` is declarative (`note` / `selection`): unavailable commands are
  hidden rather than shown-disabled.
- CodeMirror is lazy-loaded; `:w`/`:q`/`:wq` are registered globally with
  ref-based handlers and cleaned up to no-ops on unmount.
- Git GC stays out of the palette for now (admin action via HTTP); revisit
  with a proper notification surface.

## Stage 15 — Visual subtree selection + group operations ✅ done

Purpose: act on a whole branch at once — the way a mind map is actually used —
without inventing a second navigation model.

### Red phase (specs) → Green

- [x] Pure red/green: `subtreeKeys` (node + descendants, nested boundaries,
      attachments self-only, unknown keys self-only) and `selectionRoots`
      (roots only, attachments/unknown keys ignored, isolated roots);
      engine `V` → `select-subtree`
- [x] Selection state: primary + key set; `selectOnly` everywhere; `V` expands
      to the subtree; `Esc` clears; palette "Select subtree"/"Clear selection"
- [x] Renderer: secondary selection ring + stronger primary ring/glow
- [x] Canvas: group drag (same delta, one bulk upsert); clicking an
      unselected node replaces the selection, clicking inside it keeps it
- [x] Group delete: every selected note soft-deleted, one undo entry restores
      all; attachments excluded with a hint
- [x] Group move: selection roots only (descendants follow), picker excludes
      all selected subtrees, undo inverts every relation change
- [x] Status bar: `N selected`
- [x] Docs + gates: `tsc`, `vite build`, Vitest (86), Go tests/vet/gofmt

### Decisions (locked)

- Visual selection is **subtree-based** (`V`), not an arbitrary toggle: it
  matches mind-map semantics and keeps the mental model small. Shift-click
  multi-select is deliberately not added yet.
- The primary node remains the single anchor (drawer, navigation, rename/body);
  the set only widens destructive/move operations.
- Dragging inside a multi-selection moves the group; clicking a node outside it
  collapses the selection to that node (predictable, no hidden additive mode).
- Delete on a multi-selection is one undo entry, but restore is per note
  (the API restores one id at a time) — failures keep the entry on the stack.
- Move operates on selection roots, so a subtree needs one relation change,
  and nested selections cannot produce duplicate re-parenting.

## Stage 16 — Panel overlay, shared pickers, search autocomplete ✅ done

Purpose: close the interaction gaps found in manual testing — the panel opened
on every selection, closing it jittered the canvas, and lists/search did not
share a keyboard contract.

### Red phase (specs) → Green

- [x] Pure list logic (`listNav`): filtering by primary/secondary/keywords,
      wraparound navigation, empty lists — Vitest red→green
- [x] `ListPicker`: search field + list above it, `Ctrl+j/k`, `Ctrl+o`/Enter,
      `Esc`, mouse hover/click; reports visible/active rows for search
- [x] Converted palette, move dialog, link pickers, search to `ListPicker`
- [x] Search: `/` opens autocomplete (title · type · #tags; files by name);
      Enter/Ctrl+o selects, opens the panel and centres; Esc restores;
      `n`/`N` cycle the stored match set
- [x] Engine: removed the hidden search mode; added `R` (reload) and Space
      (toggle panel); `/` only emits search-open; tests updated
- [x] Panel: `panelOpen` independent of selection; Space/double-click toggle;
      overlay inside the canvas (no resize, no jitter); background click keeps
      the selection; Esc closes panel first, then clears
- [x] Status bar: no mode/search clutter; hints refreshed
- [x] Docs + gates: `tsc`, `vite build`, Vitest (87), Go tests/vet/gofmt

### Decisions (locked)

- Selection never implies an open panel. One explicit gesture (Space,
  double-click, `/` confirm, palette) opens details.
- The panel is an overlay, not a flex sibling: the canvas size must not change
  when details open/close.
- There is exactly one text owner at a time; pickers and bars are inputs, so
  the engine sees keys only outside them. Ctrl-modified j/k/o are the
  navigation contract inside inputs; plain letters stay literal.
- `/` confirm is also "focus": select + open panel + centre on the map.
- `R` reloads from the server; local fallback positions are preserved (server
  positions overlay local ones).

## Stage 17 — Tags, relations UI, attachment preview, position mode ✅ done

Purpose: finish the interaction gaps from manual testing — labels, explicit
edges, media viewing and mouse-free positioning.

### Red phase (specs) → Green

- [x] Engine red/green: `t` (tags), `L` (relate), `M` (position mode) with
      `hjkl` 24 px / `HJKL` 120 px, counts, inert editing keys, `Esc`/`M` exit
- [x] Tags: comma line (shared `RenameBar` with a label), PATCH + undo; panel
      chips with `×`; palette "Edit tags"
- [x] Relations: `L` two-step picker (kind → target), part_of excludes the
      subtree client-side; panel relations list with unlink + undo; palette
      "Relate to…"
- [x] Lightbox: images (wheel zoom, drag pan, reset), videos (controls),
      other files (direct link); attachment rows gain Preview and Focus
- [x] Position mode: nudge applies to the whole selection, one bulk upsert per
      keypress; status shows `MOVE`
- [x] Docs + gates: `tsc`, `vite build`, Vitest (93), Go tests/vet/gofmt; live
      smoke of tags PATCH and relation add/remove

### Decisions (locked)

- Tags are a flat comma list; ordering is preserved, duplicates are removed
  client-side before PATCH.
- Relation creation is explicit (`L`), never inferred from dragging. `m`
  remains the one-step re-parent; `L` → `part_of` adds an additional parent.
- The client hides invalid targets for `part_of` (self/subtree) but relies on
  the domain for cycle/duplicate validation and shows its errors verbatim.
- Preview is a modal lightbox; Focus is "select + centre" (panel opens), so
  the map and the media viewer stay separate concerns.
- Position mode is a true engine mode: only movement keys are active, so a
  stray `dd` cannot delete while arranging. Group movement persists per
  keypress; batching/debouncing is not needed at personal scale.

## Stage 18 — Manual-testing fixes ✅ done

Purpose: close the nine issues found in the first real manual session before
packaging.

### Red phase (specs) → Green

- [x] Engine red/green: zoom (`+`/`=`/`-`), zoom reset (leading `0`), pan
      (arrow keys), help (`?`); move-mode tests kept green
- [x] Tags red/green: `allTags` (unique, case-insensitive order with a
      deterministic tie-break) and `suggestTags` (empty query, exclude selected,
      cap) — pure Vitest specs
- [x] Selection red/green: `subtreeWithAttachments` includes file nodes hanging
      off subtree notes
- [x] Layout red/green: attachment ring 260 px; tests assert distance from the
      anchor and between sibling files (fallback + arrange)
- [x] Body editor: root cause found (MUI Dialog mounts children after the
      parent effect, host ref nil); reworked as a callback-ref editor, starts
      in insert mode, vim status line; verified typing + saving via Chromium
- [x] Overlays: search/palette/rename/tags moved into an absolute bottom
      container; canvas dimensions verified unchanged while open
- [x] Arrange subtree around the selected root; outside positions untouched
      (verified via `/canvas/nodes` before/after)
- [x] Tags editor with chips + suggestions + Ctrl+o save; metadata chips
      relabelled `type:` / `privacy:`
- [x] Focus semantics: camera-only for attachments and relations; selection
      kept (verified in Chromium)
- [x] Help dialog grouped by topic; status bar keeps a short hint
- [x] Playwright + Chromium installed (harness for Stage 19)
- [x] Docs + gates: `tsc`, `vite build`, Vitest (101), Go tests/vet/gofmt

### Decisions (locked)

- The engine never owns text; every bar/picker is an input. `?`, `0`, arrows
  are engine keys only outside inputs.
- The viewport is owned by the app (controlled canvas). Pointer, keyboard,
  fit, focus and arrange all mutate the same camera state.
- Arrange is context-sensitive: selection → its subtree; no selection → whole
  map. Positions outside the arranged subtree are never touched.
- Focus = centre the camera, nothing else. Selecting, opening the panel and
  centring remain the explicit search-confirm gesture.
- Tags are edited as a draft set; saving is one PATCH and one undo entry.
  Type/privacy are metadata, not tags.
- Attachment layout radius is a visual contract (≥200 px from the anchor,
  ≥150 px apart) and is unit-tested.

## Stage 19 — Note properties (type & privacy) + editor theme ✅ done

Purpose: complete the note-property surface (type and privacy were read-only)
and make the body editor native to the dark UI.

### Red phase (specs) → Green

- [x] Domain red/green: `Note.ConvertType` across the full closed set —
      non-task→non-task, any→task (defaults installed), task→non-task (task
      attributes dropped), same type no-op, invalid target, deleted note
- [x] Application red/green: `NoteService.ConvertType` persists + enforces the
      demote guard (children/dependents) for task→non-task; missing/invalid/
      deleted cases
- [x] HTTP red/green: `PUT /api/v1/notes/{id}/type`; invalid → 400, missing →
      404, guarded conversion → 409 `demote_blocked`
- [x] Client: `api.convertType`; engine `P`; Properties dialog listing all
      types + privacy scopes with the current value marked; palette command;
      panel button and clickable chips; undo for both
- [x] Privacy editing via the existing PATCH (no backend change)
- [x] Custom CodeMirror theme matching the app palette + markdown highlight
      style + styled vim mode line
- [x] Verified in Chromium: info→goal, privacy→local-ai, guarded task→info,
      editor background
- [x] Docs + gates: `tsc`, `vite build`, Vitest (102), Go tests/vet/gofmt

### Decisions (locked)

- The type set stays closed (`info/task/goal/plan/intent`); the picker lists
  every allowed conversion rather than offering arbitrary strings.
- Leaving `task` is a demote-class operation and shares `CheckDemote`: a task
  with children or dependents cannot silently stop being actionable. The UI
  shows the 409 message verbatim.
- Conversion is one undo entry; privacy changes are another.
- Editor theming is ours (palette consistency, no third-party theme); the vim
  mode line follows the same colors.
- "Editing the list" is interpreted as choosing from the full type/privacy
  lists; custom note types remain out of scope (domain invariant).

## Stage 20 — Markdown bodies on the map, preview, camera and subtree arrange ✅ done

Purpose: make the map itself readable (formatted body text), keep the preview
out of the sidebar, centre in the visible area, and stop subtree arrange from
colliding with the rest of the graph.

### Red phase (specs) → Green

- [x] Markdown red/green: parser for headings/paragraphs/lists/quotes/code and
      inline bold/italic/code/links; HTML renderer with escaping and
      `javascript:` rejection
- [x] Canvas layout red/green: word wrapping, single-word hard breaks, 10-line
      cap with truncation, heading/list styling, per-run fonts
- [x] Renderer: note nodes render up to 10 markdown lines, grow with content,
      show `…` when truncated; sidebar body preview removed
- [x] Preview: `p` and the panel's Preview button open a full formatted-body
      dialog (escaped subset HTML)
- [x] Camera: `ensureVisible` right inset + focus/fit use the visible width
      (`canvas − panel`), tested
- [x] Subtree arrange red/green: root fixed, wedge opposite the parent,
      obstacle avoidance (foreign boxes), sibling repulsion, attachment fan,
      whole-block shift fallback, deterministic; root collision triggers the
      shift
- [x] Keybinding: `Ctrl+a` arranges; plain `a` is free (engine test); palette,
      help and status updated
- [x] Chromium: markdown nodes, preview dialog, `Ctrl+a` request, zero
      subtree/outside overlaps
- [x] Docs + gates: `tsc`, `vite build`, Vitest (118), Go tests/vet/gofmt

### Decisions (locked)

- Body display is a canvas-rendered subset, not a DOM overlay: consistent with
  zoom/pan and cheap at scale. The preview dialog is the full read-only view.
- The sidebar never duplicates the body; `e` edits, `p` previews.
- Visible-area centring is app-owned (camera in App), so pointer, keyboard,
  fit, focus and arrange share the same geometry.
- Subtree arrange is collision-aware and may move the whole block as a last
  resort; structure (parent→child directions, ordering) is preserved.
- `Ctrl+a` is the only arrange key; `a` is reserved for future editing verbs.

## Stage 21 — Single binary, browser launch, acceptance tests ✅ done

Purpose: ship the app as one executable that a user downloads, runs, and sees
in a browser — and guard the whole flow with real-browser tests.

### Red phase (specs) → Green

- [x] `internal/web` red/green: index, SPA fallback, hashed-asset caching,
      unknown `/api/` → 404, missing build → 503, non-GET → 405 (in-memory FS
      tests)
- [x] Embed: `//go:embed all:dist` + committed `.keep`; `.gitignore` keeps the
      placeholder trackable
- [x] Makefile: `client-build` compiles and copies the SPA into the embed
      directory; `build` → `bin/workoverlord`; `run` builds + starts; `clean`
      restores the placeholder; `acceptance` runs Playwright
- [x] Launch: explicit listener, `--no-open`, browser open per OS, health
      probe + single-instance exit, `ADDR` default `127.0.0.1:8080`
- [x] Docker: Node SPA stage + static Go build + non-root runtime with
      `--no-open`, data volume, `ADDR=0.0.0.0:8080`
- [x] Playwright: config with `webServer` on the compiled binary (temp DB,
      port 8791), API-context seeding, 13 acceptance tests (shell/help/search,
      properties, preview, editing/tags/body, create+delete+undo, move mode,
      subtree selection, focus, attachment lightbox)
- [x] Verified: `make acceptance` 13/13; single-instance exit 0; SPA/API/asset
      serving smoke test
- [x] Docs + gates: README run/acceptance sections; `tsc`, `vite build`,
      Vitest, Go tests/vet/gofmt

### Decisions (locked)

- One binary is the product: the SPA is embedded at compile time, not served
  from a directory at runtime.
- Fresh clones must compile before any client build: a tracked `.keep` and a
  503-with-instructions fallback make the failure mode explicit.
- The browser is always opened on start (unless `--no-open`); a second launch
  against a healthy instance opens the browser and exits 0.
- Localhost is the default bind; exposing the API is an explicit `ADDR`
  decision for VPS/container deployments.
- Acceptance tests run against the real embedded binary (not Vite) and seed
  through the public API, so they exercise the same paths users do.

## Stage 22 — Acceptance coverage expansion ✅ done

Purpose: before a public release, prove every key user flow through the real
binary and a real browser — not just unit-level rules.

### Red phase (specs) → Green

- [x] Fixtures: worker-scoped API context; unique per-file prefixes; API
      seeding; `afterAll` cleanup of notes + attachments
- [x] Helpers: create/relations/positions/graph reads, `expectNote` polling,
      camera-aware `worldPoint`, drag/click/double-click, search/palette picks
- [x] Testability hooks: `data-testid` on status bar, panel sections, pickers,
      tags bar, error banner and drop area; camera attributes on the canvas;
      aria-labels for lightbox zoom and attachment unlink
- [x] `shell`: SPA/health, deep links, API 404, immutable assets, overlays,
      `Ctrl+a` vs `a`, single-instance launch, initial camera
- [x] `search-palette`: title/tag/file search, no matches, Esc restore,
      `n`/`N`, palette filter/run, prerequisites, `Ctrl+P`, `Ctrl+j`
- [x] `notes-edit`: rename/empty no-op, `o`/`O`/Tab, delete + undo with
      relations, markdown save/preview, vim `:wq`, Cancel, reload, counts,
      rename undo
- [x] `tags-properties`: tag add/suggestion/×/Backspace/cancel, type
      conversions, demote guard banner, privacy + undo, panel chips
- [x] `relations`: all four kinds, canonical `related_to`, part_of target
      pruning, unlink + undo, camera-only focus
- [x] `canvas-nav`: hjkl + counts, `gg`/`G`, `zz`/Enter, arrow pan, zoom,
      fit, panel-aware centring, global vs subtree arrange (payload/foreign
      positions)
- [x] `canvas-pointer`: click/background, node drag, background pan,
      double-click panel, visual-selection drag
- [x] `move-mode`: `M`, 24/120 px steps, counts, group movement, inert keys
- [x] `files`: hidden-input upload, content-addressed dedupe, image/video/
      generic lightboxes, focus, link/unlink, drop upload
- [x] `api-contract`: snapshot/etag, validation error codes, relation errors,
      filters/soft delete/restore, search, `/now` read-only, privacy
      filtering, Range/GC, node-scoped graph endpoints
- [x] `persistence`: F5 keeps edits, client undo clears, a second process on
      the same DB serves the data
- [x] Verified: `make acceptance` **88/88** (~30 s); `tsc`, Vitest 118,
      `make test`, `go vet`, `gofmt`
- [x] Docs: README acceptance matrix, PLAN/TODO stage entries

### Decisions (locked)

- Acceptance tests assert user journeys and integration; pure math/domain
  branches stay in Vitest/Go tests (no duplication).
- Every test owns its data: unique titles, seeded positions via
  `/api/v1/canvas/nodes`, cleanup in `afterAll`; no order dependencies.
- Camera-dependent tests read the live camera from the DOM instead of
  assuming pixel positions or sleeping.
- No visual screenshot diffing: canvas output is asserted through state,
  camera and API effects, which are stable across machines.
- Product changes are limited to testability/accessibility hooks
  (`data-testid`, aria-labels, camera attributes); behaviour is unchanged.

## Stage 23 — GitHub Releases, six-platform binaries ✅ done

Purpose: make a downloadable, verifiable release for every common desktop
platform, produced only from a tested commit.

### Red phase (specs) → Green

- [x] `--version` contract: `versionText()` unit test first, then
      `version` ldflags variable and the flag; `make build` stamps
      `git describe`
- [x] Shell acceptance: `--version` prints `workoverlord <version>` and exits;
      extraction of the shared binary-spawn helper for version/single-instance
- [x] CI workflow: gofmt/vet/Go tests, client unit tests/build, and the full
      Playwright acceptance suite on pushes to `main` and PRs
- [x] Release workflow: tag `v*` → verify → acceptance → SPA artifact →
      six-target matrix (`linux/darwin/windows × amd64/arm64`) →
      `SHA256SUMS` → `gh release create` with generated notes
- [x] Local cross-build check: all six binaries produced and inspected
      (ELF, Mach-O, PE), version injected, embedded SPA intact
- [x] Actionlint: both workflows parse and lint clean
- [x] Docs: README install/verify section, PLAN/TODO Stage 23
- [x] Verified: `make acceptance` **89/89**; `tsc`, Vitest 118, `make test`,
      `go vet`, `gofmt`; release `v0.1.0` published by the workflow

### Decisions (locked)

- Tags are the only release trigger; manual uploads are not part of the flow.
- One Ubuntu runner cross-compiles every target with `CGO_ENABLED=0`; the SPA
  is built once and embedded into each binary.
- Raw binaries are the asset contract; `SHA256SUMS` is mandatory.
- Unsigned macOS/Windows binaries are documented; signing/notarization is a
  later stage, not a hidden requirement.
- The release is gated on the full acceptance suite, not just Go tests.

## Stage 24 — README audit, screenshots, AI TODO ✅ done (AI TODO removed in Stage 34)

Purpose: make the public README accurate and visual before wider sharing.

### Checklist

- [x] Audit and fix stale/inaccurate statements: duplicate `V`, Intent and
      goal examples, client/DB wording, dev commands, `make test` scope,
      `{id}` curl placeholders, note-create types, click vs double-click,
      release data-directory wording, checksum commands for macOS/Windows
- [x] `client/screenshots/`: Playwright capture config on a throwaway demo DB,
      five deterministic 1440×900@2x states
- [x] `make screenshots`: five PNGs + optional `demo.gif` via ffmpeg
- [x] README gallery: animated tour hero + collapsible static screenshots
      with alt text; `docs/screenshots/README.md` documents regeneration
- [x] README `TODO / Next`: explicit AI integration plan (providers, UI,
      tier preview, contract tests) plus signing/backup/packaging
      *(historical; superseded by MCP + OpenCode chat in Stage 34)*
- [x] Verified: `make screenshots`, `make acceptance` 89/89, `tsc`, Vitest 118,
      `make test`, `go vet`, `gofmt`

## Stage 25 — Manual-testing fixes ✅ done

Purpose: close the issues found in the first full manual pass.

### Checklist

- [x] Background click closes panel + clears selection; background drag pans
      without clearing
- [x] First `hjkl` starts from the nearest visible node (panel-aware)
- [x] Search rows: one line, title left, type/tags right; active row auto-scrolls
- [x] Node footer: type/status + tags; privacy lock badge; panel markdown;
      blank source lines preserved as paragraph gaps on the canvas
- [x] Editor command/search line light; selection bright blue + white text
- [x] Pinned positions end-to-end: domain, SQLite migration, memory adapter,
      HTTP, graph snapshot, `S`, panel button, node marker, arrange skip
- [x] Relation shortcuts `gp`/`gd`/`gr`/`gf` + help text
- [x] Tests: 97 acceptance, 132 Vitest, Go suite; screenshots regenerated
- [x] Verified: `make acceptance` 97/97, `tsc`, `go vet`, `gofmt`

## Stage 26 — Task workflow UI ✅ done

Purpose: surface the scheduler, task attributes, execution sessions, recurring
instances and goal-next projection in the client.

### Checklist

- [x] `W` / palette: Now dialog over `/now` with scores, reasons, filters and
      excluded list; selecting a candidate centres the note
- [x] Goal panel → Next action over `/goals/{id}/next`
- [x] `PUT /notes/{id}/task` full replacement (clears due/recurrence) with
      instance resync; `a` task dialog for status/importance/effort/due/
      recurrence; Convert to info with confirmation/guard and undo
- [x] Panel execution session: start, live elapsed, done/defer/cancel, reopen,
      recent history
- [x] Recurring task panel: materialize, list, complete/cancel instances
- [x] Help/palette/README/API docs; Now screenshot + six-frame demo GIF
- [x] Tests: 108 acceptance, 139 Vitest, Go replacement endpoint tests
- [x] Verified: `make acceptance` 108/108, `tsc`, `go vet`, `gofmt`

## Stage 27 — AI proposals + providers ✅ done (removed in Stage 34)

Purpose: make the existing privacy-aware proposal pipeline usable with real
models, while keeping AI read-only and human-applied.

> Historical note: the Ollama/OpenAI/stub providers, env vars, `/api/v1/ai/*`
> endpoints, UI and tests were removed in Stage 34. The `AllowsAI` privacy
> boundary remains for MCP and chat context.

### Checklist

- [x] Ollama provider (`/api/chat`, JSON mode), OpenAI-compatible provider
      (`/chat/completions`, bearer key), stub and none
- [x] Env config + `GET /ai/status`; provider errors map to `ai_unavailable`
- [x] Tier-pruned context preview and proposal apply flow in the client (`I`)
- [x] Config/timeout, prompt/schema, malformed-response handling
- [x] Provider unit tests (`httptest`), status endpoint test, Playwright AI
      acceptance with `AI_PROVIDER=stub`
- [x] README/Help/PLAN, AI screenshot + seven-frame demo GIF
- [x] Verified: `make acceptance` 111/111, `tsc`, Vitest 139,
      `go test`/`vet`/`gofmt`

## Stage 28 — One-click backup ✅ done

Purpose: let a user take a trustworthy copy of all local state before upgrades,
restores, agent experiments or machine moves.

### Checklist

- [x] `repository.DatabaseBackup` optional port; SQLite `VACUUM INTO` snapshot
- [x] `GET /api/v1/admin/backup` streams `.tar.gz` with DB, blobs and manifest
- [x] Toolbar Backup button + `B` shortcut + Help/README
- [x] Restore instructions (stop, extract, run with explicit DB/BLOB paths)
- [x] Go archive test + Playwright download tests
- [x] Verified: `make acceptance` 113/113, `tsc`, Vitest 139,
      `go test`/`vet`/`gofmt`

### Decisions (locked)

- Backups use the DB's consistent snapshot mechanism, never a raw file copy.
- Restore is a documented offline operation; no destructive import endpoint.
- The archive has no auth, matching the localhost-first app; front it with a
  proxy when exposing the server.

## Stage 29 — CI/release hygiene ✅ done

Purpose: remove toolchain warnings, keep dependency updates flowing and make
sure a published release is actually usable.

### Checklist

- [x] Actions upgraded: checkout v7, setup-go v7, setup-node v7,
      upload-artifact v7, download-artifact v8
- [x] Release smoke test: published linux asset + SHA256SUMS + `--version`
- [x] Dependabot for gomod, npm and GitHub Actions
- [x] Stale AI-provider entries resolved in the backlog (legacy layer later
      removed in Stage 34)
- [x] actionlint clean; CI green; `v0.5.1` release smoke-tested

## Stage 30 — Keyboard completeness ✅ done (AI proposal UI removed in Stage 34)

Purpose: make every important action usable keyboard-first in Vim style, with
Tab/click retained as an accessibility fallback.

> Historical note: the AI proposal list and goal/instruction form mentioned
> below were removed in Stage 34; the same listbox keyboard conventions now
> apply to the `W` now list and other pickers.

### Checklist

- [x] Execution keys: `x` start/finish, `X` defer, `C` cancel
- [x] `gi` converts task → info with confirmation + undo; `gn` opens goal next
- [x] `W` now and AI proposal lists: `j`/`k`, `g`/`G`, `Enter`, `Esc`
- [x] AI proposals: first `Enter` expands details, second applies
      (removed in Stage 34)
- [x] Task form normal mode: rows/values/large steps, `Ctrl+Enter`, local `gi`
- [x] Masked due `YYYY-MM-DDTHH:MM` with `t`/`T`/`w`/`c`
- [x] Lightbox `h/j/k/l` pan and `+`/`-`/`0` zoom
- [x] Help dialog + command registry updated
- [x] Verified: `make acceptance` 119/119, `tsc`, Vitest 142,
      `go test`/`vet`/`gofmt`

### Decisions (locked)

- Modals own the keyboard; editable fields keep their own keys, and the form
  normal mode starts only after the dialog opens.
- No new dependencies: listbox/row navigation is local React state.
- The AI goal/instruction form was left unchanged in this stage (later
  removed in Stage 34).

## Stage 31 — Portable export/import ✅ done

Purpose: move notes between instances (or into another tool) without copying
the SQLite database, and make conflicts explicit instead of silent.

### Checklist

- [x] `GET /api/v1/admin/export?format=markdown` → zip: `manifest.json`,
      `notes/*.md` raw bodies, `blobs/<sha256>`, `README.txt`
- [x] `GET /api/v1/admin/export?format=json` → graph document, no blob bytes
- [x] `POST /api/v1/admin/import?mode=merge|overwrite` auto-detects zip/JSON
- [x] Full pre-write validation: headers, ids, notes, relations/cycles,
      demote guard, canvas endpoints, blob checksums
- [x] Soft-deleted notes and attachment metadata round-trip; executions and
      task occurrences intentionally excluded (backup covers those)
- [x] Toolbar Export menu + Import dialog (file, mode, conflict report) and
      palette entries
- [x] Go application/HTTP tests + Playwright download/import acceptance
- [x] Verified: `make acceptance` 121/121, `tsc`, Vitest 142,
      `go test`/`vet`/`gofmt`

### Decisions (locked)

- Markdown zip is the complete portable format; JSON is metadata + bodies.
- Import never deletes state it did not receive and never overwrites
  attachments by id.
- `mode=merge` is the default; `mode=overwrite` is explicit and affects notes
  and canvas positions only.

## Stage 32 — Rich attachments: links, maps, drawings ✅ done

Purpose: make attachments first-class beyond local files — external links with
previews, map locations, and in-app drawings — while keeping one lifecycle
(privacy, soft delete, canvas nodes, export/import).

### Checklist

- [x] `Attachment.Kind`: file | link | drawing; link metadata + preview key;
      drawing PNG + editable strokes source; SQLite `meta` migration
- [x] `UpdateAttachment` port + memory/SQLite adapters + conformance tests
- [x] SSRF-safe link previewer (OpenGraph, size/redirect limits, raster-only
      previews); `LINK_PREVIEW=on|off|stub`; cloud-forbidden never fetches
- [x] YouTube card + click-to-load `youtube-nocookie`; generic link cards
- [x] Local Google/OSM coordinate parsing; click-to-load OSM map; Google Maps
      link; separate pin node on canvas
- [x] Keep-style drawing dialog: pen/marker/eraser, colors, sizes, undo/redo,
      clear; PNG preview + strokes JSON; create and edit
- [x] Panel UI: Add link / Draw, link detail card, drawing edit, refresh
- [x] Export/import carries preview/source blobs; GC retains them
- [x] Active content (HTML/SVG/XML) downloads instead of executing
- [x] Verified: `make acceptance` 125/125, `tsc`, Vitest 146,
      `go test`/`vet`/`gofmt`
- [x] Fix: new child/sibling placement near its anchor + persisted position
- [x] Fix: attachment delete/restore from the panel and `dd`, shared warning
- [x] Fix: `make run` bootstraps client deps and forwards `ARGS`

### Decisions (locked)

- One attachment aggregate and one canvas node kind; no parallel “resource”
  model.
- Previews are explicit add/refresh actions, never read-path fetches.
- Maps use coordinates + OSM on demand; no offline tiles or route/GPX work.
- PDF and EPUB are out of this stage.

## Stage 33 — MCP server (OpenCode) ✅ done

Purpose: let OpenCode (and any MCP client) work with WorkOverlord notes, tasks,
relations and canvas positions through a local, privacy-pruned tool surface.

### Checklist

- [x] `application.AgentService`: tier-pruned reads (public-only by default),
      write gate, visible-note checks, full note/task/graph/canvas/execution/
      instance/link-attachment use cases
- [x] `move_note` request-parent replacement with DAG/cycle validation
- [x] `internal/delivery/mcp`: Streamable HTTP `/mcp` via official Go MCP SDK,
      tool schemas, typed inputs, JSON-RPC/tool errors
- [x] Loopback-only by default; optional `MCP_TOKEN` bearer auth; non-loopback
      `ADDR` requires token; `MCP_DISABLED`; `MCP_WRITE=false`
- [x] Repo `opencode.jsonc` remote MCP config (`oauth: false`, env bearer)
- [x] Tests: AgentService privacy/privacy-writes/cycles/attachments, MCP SDK
      client tool calls + auth, HTTP route mount
- [x] Verified: `make acceptance` 125/125, `tsc`, Vitest 146,
      `go test`/`vet`/`gofmt`; manual `POST /mcp` initialize and
      `opencode mcp list` discovery

### Decisions (locked)

- MCP reads use the same `AllowsAI` tier boundary as chat context; default public.
- Deletes are soft and reversible; hidden notes are indistinguishable from
  missing notes.
- Admin/maintenance and raw blobs are not exposed through MCP.

## Stage 33.1 — Live graph sync (SSE) ✅ done

Purpose: external writes (MCP, API, background) should be visible in the UI
immediately without `R` or a page reload.

### Checklist

- [x] `application.ChangeHub` + `notifyingStore` wrapper publishing coalesced
      `graph.changed` signals on successful mutations only; backup delegation
- [x] `GET /api/v1/events` SSE endpoint (retry 1500 ms, 15 s heartbeat, clean
      shutdown via `RegisterOnShutdown`)
- [x] Client EventSource with 150 ms debounce, silent snapshot refresh,
      local-position merge, selection pruning/panel close, reconnect resync,
      visibility refresh, 2 s fallback poll while offline
- [x] Status bar `● live` / `◐ syncing` / `○ offline` indicator
- [x] Open forms keep drafts across silent refresh; TaskRuntime refetches on
      snapshot changes
- [x] Tests: hub/wrapper/SSE handler, MCP write signal, Playwright live sync
- [x] Verified: `make acceptance` 127/127, `tsc`, Vitest 146,
      `go test`/`vet`/`gofmt`

## Stage 34 — Remove legacy AI + embedded OpenCode chat ✅ done

Purpose: remove the in-app Ollama/OpenAI proposal layer completely and let the
app use OpenCode as its single agent runtime through MCP.

### Checklist

- [x] Delete old AI proposals UI, endpoints, providers, domain types, tests,
      env vars, command/shortcut, docs/screenshot; keep tier privacy helpers
- [x] `internal/opencode` manager: managed `opencode serve`, workspace config,
      MCP-focused `workoverlord` agent, loopback auth, clean child shutdown
- [x] One persistent session per workspace (reuse stored/existing session) —
      later expanded to multiple sessions in Stage 44
- [x] Model catalog + session model switching; message history; streaming
      events; stop/interrupt; permission replies
- [x] Chat HTTP API + right-side React `ChatPanel` (history, model picker,
      streaming, tool cards, Stop, Allow/Reject, disabled state; session
      selector/new chat/Retry/Always added in Stage 44)
- [x] Live sync keeps map updated after agent MCP actions
- [x] Go manager/service/handler tests + Playwright chat spec (124 acceptance,
      146 Vitest)
- [x] Verified with real OpenCode: bootstrap/models + streamed MCP tool call

## Stage 34.1 — Chat context: map point + notes/IDs ✅ done

- [x] `Ctrl/Cmd + click` captures a world coordinate, opens chat and keeps one
      replaceable map point; no selection/drag/pan side effects
- [x] Composer context chips: map point, `Attach selection`, `Add IDs…`
      (comma/space/newline), dedupe, remove, clear after Send
- [x] `/api/v1/chat/messages` accepts `context.map_point` / `context.note_ids`
- [x] `ChatService.ComposePrompt`: finite coordinate check, visible note
      resolution via `AllowsAI` tier, context block with id/title/type
- [x] Tests: ComposePrompt privacy/NaN, HTTP context payload, Playwright
      Ctrl+click + chips + captured `context` payload
- [x] Verified: `make acceptance` 125/125, `tsc`, Vitest 146,
      `go test`/`vet`/`gofmt`

## Stage 35 — Detail pseudo-children replace the side panel ✅ done

- [x] Pure `buildDetailTree` model (`src/details/tree.ts`): note sections
      (properties/task/body/relations/attachments/actions) and attachment
      sections (preview/metadata/usage/actions), with separate leaf nodes per
      state value, relation, attachment and action; stable IDs, no persistence
- [x] `layoutDetailTree`: deterministic two-sided world layout; overlap and
      off-screen extent explicitly allowed (pan/zoom instead of collision
      solving/auto-fit)
- [x] `DetailChildren` overlay: dashed magenta connectors, opaque MUI cards
      scaled/translated with the viewport, full action parity via existing
      dialogs, hidden-input attach, link pickers
- [x] Wheel zoom over cards; drag non-interactive card background to pan;
      buttons/chips/inputs keep pointer events; `#ff79c6` dashed accent and
      `STATE` section labels distinguish virtual state children
- [x] Only Space/double-click toggles; single click selects; Esc closes details
      first; search/pick/link/drawing flows open details; chat hides them
- [x] Remove `NodeDrawer` and detail right inset from centring/keyboard nav
- [x] Tests: tree/layout Vitest (8), Playwright `detail-children` spec (3),
      migrate existing node-panel selectors; regenerate screenshots/README
- [x] Verified: `make acceptance` 128/128, `tsc`, Vitest 154, Go
      tests/vet/gofmt

## Stage 36 — Copy body text (plain text) ✅ done

- [x] `renderMarkdownText`: pure plain-text projection (no Markdown syntax or
      link URLs; headings/paragraphs/lists/quotes/code preserved as text)
- [x] `copyText` clipboard helper: async Clipboard API with legacy textarea +
      `execCommand` fallback and selection restore
- [x] `CopyBodyButton` with transient Copied label; Body pseudo-child
      (`copy-body-detail`) and Preview dialog (`copy-body-preview`); disabled
      when body text is empty
- [x] Preview content explicitly selectable for partial plain-text copy; body
      editor remains the raw-Markdown copy path
- [x] `Ctrl/Cmd+y` shortcut (`copy-body` engine command) + command palette
      action **Copy body text**; success Snackbar (`copy-notice`) and
      empty-body error banner
- [x] Tests: Markdown plain-text + engine/registry Vitest (157 total);
      Playwright `copy-body` spec (clipboard permissions, partial selection,
      shortcut, empty guard) → acceptance 131, 20 specs
- [x] Verified: `make acceptance` 131/131, `tsc`, Vitest 157, Go
      tests/vet/gofmt; screenshots regenerated

## Stage 37 — Wider free-standing Body wing + focus retention ✅ done

- [x] Body leaf width 300 → 600 (2×), section `STATE · BODY` stacked above it
- [x] Obstacle-aware Body wing layout: real node boxes + other pseudo cards,
      24 px margin, free side chosen by nearest clear edge, push beyond blockers
      when both sides are occupied; deterministic
- [x] Measure rendered Body height with ResizeObserver and feed sizes/rootSize
      into `layoutDetailTree`; keep compact cards unchanged
- [x] Stop selecting attachments after creation: uploadFiles (Attach file,
      paste, drop), LinkDialog onAdded, DrawingDialog onSaved keep current note
      selected/details live-updated
- [x] Tests: 4 layout Vitest cases (body width/stacking, side selection,
      blocked both sides, measured size); Playwright body width/no-overlap and
      updated files/rich-attachments focus assertions (Vitest 161, acceptance
      132, 20 specs)
- [x] Verified: `make acceptance` 132/132, `tsc`, Vitest 161, Go
      tests/vet/gofmt; screenshots regenerated

## Stage 38 — Measured all-card four-side layout ✅ done

- [x] `DetailChildren`: ResizeObserver over every `[data-detail-node]`;
      measured `Map<id,{w,h}>` passed to layout (Body + all previews/cards)
- [x] `layoutDetailTree`: section groups packed via free-axis interval search;
      measured sizes used for heights/widths, rows wrap at 720 px; no
      pseudo-card overlaps (compact cards may still overlap real nodes)
- [x] Place sections on `right`, `left`, `bottom`, `top`; greedy lowest axis
      shift with right/left/bottom/top priority; vertical sides wrap items
- [x] Body wing evaluates all four clear sides (obstacles + other virtual
      cards); top side orders section closest to root, body outward
- [x] Regression: focused YouTube link preview with long title keeps
      Play/Open buttons clear and no detail cards intersect; Play loads iframe
- [x] Vitest layout tests (six cases incl. four sides, no overlap, measured
      link preview 420 px, top/bottom fallback, all-side obstacles);
      Playwright detail-children specs; acceptance 133, Vitest 161, 20 specs
- [x] Verified: `make acceptance` 133/133, `tsc`, Vitest 161, Go
      tests/vet/gofmt; screenshots regenerated

## Stage 39 — Fix YouTube embed Error 153 ✅ done

- [x] Change YouTube iframe `referrerPolicy` from `no-referrer` to
      `strict-origin-when-cross-origin` (origin-only Referer accepted by
      YouTube; path/query never sent)
- [x] Keep `youtube-nocookie.com`, Play gating and OSM iframe `no-referrer`
- [x] Playwright regression intercepts embed request and verifies origin-only
      Referer header + iframe referrerpolicy attribute
- [x] Update README/PLAN/TODO; verified acceptance 133/133, tsc, Vitest 161,
      Go tests/vet/gofmt

## Stage 40 — Trash + automatic rolling backups ✅ done

- [x] Trash read projection `GET /api/v1/trash` + `GraphService.Trash`:
      deleted notes/attachments newest-first, owner title/deleted marker
- [x] `TrashDialog` with Notes/Attachments tabs, counts, empty states,
      Restore buttons, owner metadata, GC action/report, T + palette shortcut
- [x] Restore reuses existing endpoints (relations/IDs/bytes survive); notes
      remain soft-delete only
- [x] Config `BACKUP_DIR` / `BACKUP_INTERVAL_HOURS` / `BACKUP_KEEP`
      (24h default; 0 interval disables; 0 keep retains all)
- [x] `BackupService` rolling archives: temp-file + atomic rename, scan
      existing archives, immediate-if-due scheduler, prune, clean stop/join;
      `GET /api/v1/admin/backup/status` + Backup tooltip
- [x] Tests: config, Go trash/HTTP, auto-backup scheduler/prune/status,
      Playwright trash-backup spec (138 acceptance, 21 specs, Vitest 162)
- [x] Verified: `make acceptance` 138/138, `tsc`, Vitest 162, Go
      tests/vet/gofmt

## Stage 41 — Inline PDF + audio preview ✅ done

- [x] Lightbox: PDF via browser viewer iframe, audio via native controls,
      generic files keep Open file fallback; Escape closes
- [x] Attachment detail action Preview (`preview-attachment`) for non-link
      files; existing note attachment row Preview continues to work
- [x] Go inline MIME/header test for PDF + audio; Playwright PDF/audio/selected
      file Preview test (acceptance 139, 21 specs, Vitest 162)
- [x] Verified: `make acceptance` 139/139, `tsc`, Vitest 162, Go
      tests/vet/gofmt

## Stage 42 — Backup management UI + archive verification ✅ done

- [x] BackupService list/delete/file-path (traversal-safe)/verify archive:
      gzip/tar, manifest, SQLite header, blob SHA-256 checks, corrupt report
- [x] HTTP admin backups list/create-now/verify/download/delete endpoints
- [x] BackupManagerDialog (toolbar folder icon + `:` Manage backups): status
      summary, archive rows, Create now, Verify result, Download, confirmed
      Delete, empty state, offline-restore note
- [x] Tests: Go list/verify/tamper/delete/traversal + HTTP lifecycle;
      Playwright backup manager lifecycle (acceptance 140, 21 specs, Vitest 162)
- [x] Verified: `make acceptance` 140/140, `tsc`, Vitest 162, Go
      tests/vet/gofmt

## Stage 43 — Search filters and query operators ✅ done

- [x] Domain parser: inline type:/tag:/status:/privacy: operators with comma
      lists, merge with explicit filters, filters-only queries, clear errors
- [x] SearchQuery/store/API recall for multiple tags (AND), status/privacy
      filters, empty terms; filter-only ranking; storetest conformance
- [x] Client search query parser + metadata extraction; controlled ListPicker
      query/filter/aboveInput; removable operator chips, recent searches,
      operator hint, invalid query error
- [x] Tests: domain + HTTP + storetest + Vitest query.ts (166 total) +
      Playwright search operator/chips/recent/error (142 acceptance, 21 specs)
- [x] Verified: `make acceptance` 142/142, `tsc`, Vitest 166, Go
      tests/vet/gofmt

## Stage 44 — OpenCode chat: sessions and UX ✅ done

- [x] ChatBackend/OpenCode Manager: list workspace sessions, create new
      active session, select existing workspace session (agent adoption,
      persisted active id, foreign/missing rejected)
- [x] ChatService + HTTP `/chat/sessions` GET/POST, `/chat/sessions/{id}/select`,
      bootstrap sessions array, status active session
- [x] ChatPanel: session selector, New chat, approximate msgs/~tokens stats,
      Retry last user message, permission Always + Allow + Reject (persist
      pending permission after stream end)
- [x] Tests: Go manager/service/HTTP; Playwright chat spec sessions/stats and
      retry/Always permission (144 acceptance, 21 specs, Vitest 166)
- [x] Verified: `make acceptance` 144/144, `tsc`, Vitest 166, Go
      tests/vet/gofmt

## Stage 45 — Large-map canvas performance ✅ done

- [x] Renderer pure helpers: `visibleWorldBounds` (screen margin in world
      units) and `renderLod` (body below 35%, footer below 30% zoom)
- [x] `drawGraph`: viewport culling for nodes/edges, exact hit-test rects for
      all nodes, broad-phase skip of offscreen markdown layout, bounded
      layoutCache keyed by node+body, LOD body/footer rendering
- [x] `CanvasView`: shared layout cache across frames; lazy thumbnail loading
      for visible/near attachment cards via pure `thumbnailRequestsInBounds`
      with repaint on decode
- [x] Detail pseudo-children: open/selection pan centres the selected node so
      added attachment actions remain clickable
- [x] Tests: Vitest renderer visibility/LOD/culling/lazy layout/cache + lazy
      thumbnails (172 total); Playwright full acceptance 144/144, 21 specs
- [x] Verified: `make acceptance` 144/144, `tsc`, Vitest 172, Go
      tests/vet/gofmt

## Stage 46 — Reminders and browser notifications ✅ done

- [x] Domain: `DueReminders` pure projection over scheduler snapshot
      (overdue + within horizon, open one-off/recurring-live tasks, stable
      key, minutes until due, overdue/blocked, sorted deterministic, tags
      copied, non-nil empty)
- [x] Application/HTTP: `SchedulerService.Reminders`, `GET /api/v1/reminders`
      (`within` minutes default 1440, 400 bad query, `[]` empty)
- [x] Client pure state: persist snooze/dedupe (`localStorage`), defensive
      parse, prune expired/stale, visible/due selection, tick dedupe only
      when permission granted, snooze expiry re-notifies, copy/due labels
- [x] Client UI: toolbar bell + count badge + RemindersDialog (permission
      enable/blocked/unsupported, rows due chip/blocked/tags/Focus/Snooze,
      empty state), `:` Reminders command, 30s poll + SSE refresh, durable
      snooze on reload, browser Notification while app open
- [x] Tests: Go domain/app/HTTP; Vitest state (178 total); Playwright
      reminders spec SSE/notify/snooze reload/horizon/Focus (146 acceptance,
      22 specs)
- [x] Verified: `make acceptance` 146/146, `tsc`, Vitest 178, Go
      tests/vet/gofmt

## Stage 47 — Wiki links ✅ done

- [x] Domain parser/resolver/rewriter with spans, aliases, case rules,
      code-block exclusion, non-nil sorted projection
- [x] Auto-create missing targets on note create/patch body (info notes,
      inherited privacy, dedupe within body, skip ambiguous/self/existing;
      soft-deleted target recreated as new)
- [x] Rename rewrites links resolving to renamed note across all notes + self,
      preserves aliases/code, duplicate-title exact-case safe
- [x] Snapshot `wiki_links` projection + ETag; no new relation kind/table
- [x] Markdown renderer + MarkdownBody clickable wiki links in detail Body /
      Preview only; resolved/missing/ambiguous styling; ambiguous picker
- [x] Detail LINKS section with outgoing links and incoming backlinks
- [x] CodeMirror `[[` autocomplete + Insert link picker in body editor
- [x] Tests: Go domain/application/HTTP (189 Vitest; 149 acceptance, 23 specs)
- [x] Verified: `make acceptance` 149/149, `tsc`, Vitest 189, Go
      tests/vet/gofmt

## Stage 47.1 — Wiki-link mention edges on the canvas ✅ done

- [x] Pure `wikiCanvasEdges`: resolved directed note-only pairs, dedupe,
      skip self/missing/ambiguous/non-node targets and explicit-relation
      pairs; mutual links kept as opposite arcs; deterministic order
- [x] Renderer `wikiEdges` drawn under relations: muted dashed line + arrow,
      viewport endpoint culling, shared curve geometry
- [x] CanvasView passes memoised derived edges; SSE snapshot updates refresh
      lines automatically without touching RELATIONS/arrange/persistence
- [x] Tests: Vitest wikiEdges + renderer dashed/culling (192 total);
      acceptance 149/149, 23 specs
- [x] Verified: `make acceptance` 149/149, `tsc`, Vitest 192, Go
      tests/vet/gofmt

## Stage 47.2 — Smoother progressive zoom LOD ✅ done

- [x] Tune `renderLod`: body hidden below zoom `0.35`, footer below `0.30`
      (moderate zoom keeps full cards; progressive title-only far overview)
- [x] Update renderer boundary/progressive frame tests and docs
- [x] Verified: Vitest 192, acceptance 149/149 (23 specs), `tsc`, Go
      tests/vet/gofmt

## Backlog / decisions

### Resolved

- [x] **PATCH task updates**: `task` accepted on `PATCH /api/v1/notes/{id}`
      with partial-merge semantics (see `domain.MergeTaskAttributes`, shared
      with `promote`); `UpdateTaskNote` (dead code) removed; `task` on a
      non-task note → `invalid_task`.
- [x] **Duplicate create sentinel**: `domain.ErrDuplicateNote`; the store
      contract returns it on a duplicate id (memory + SQLite adapters, covered
      by the `storetest` conformance suite); HTTP maps it to `409 duplicate_note`.
- [x] **MCP/chat privacy boundary**: legacy in-app AI proposals and providers
      were removed in Stage 34. `AITier` / `PrivacyScope.AllowsAI` remains as
      the fail-closed tier rule shared by MCP and chat context:
      `public` → any tier, `local-ai` → local only, `cloud-forbidden` → no
      tier; unknown scope or deleted notes are pruned.

### Possible future stages (not scheduled yet)

- [ ] **Background Web Push** — requires a service worker + push service;
      deliberately deferred (Stage 46 notifications work while the app/PWA is
      open).

- [x] **Portable Markdown/JSON export + import** — shipped in Stage 31:
      human-readable zip with bodies/blobs, JSON graph, merge/overwrite import
      with pre-write conflict validation (raw DB backup remains Stage 28).
- [ ] **gRPC alongside HTTP** if a client needs it — same application services,
      new delivery facade
- [ ] **Storage evolution review** (Postgres / graph) — through ports only
- [ ] **Desktop client (Tauri) graph view** (Canvas/WebGPU)
- [x] **PDF viewer** — shipped as Stage 41 (inline Lightbox iframe + audio preview)
- [ ] **EPUB/e-books** — deferred concept; reader vs metadata-only is open
- [x] **Wiki links** — shipped in Stage 47 (auto-created targets, clickable
      detail/preview links, LINKS/backlinks, rename rewrite, autocomplete)
- [ ] **Code signing / notarization**; packaging intentionally low priority
- [ ] **OpenCode chat follow-ups** — context depth/token budgeting,
      conversation UX, model presets, driven by real-world use
- [x] **Blob GC + EXIF/GPS media scrub** — shipped as Stage 8 (`domain.
      GarbageCollect` + admin endpoint + upload-time `media.Scrub`; attachments
      can enter agent/MCP context without carrying GPS)