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
- Recurring instances (Stage 2.5a) and execution-history inputs (Stage 2.5b)
  feed the ranking.

## Stage 2.5a — Task instances & recurrence ✅ (done)

- Recurrence lives on the task note's `TaskAttributes` (`task.recurrence`:
  `daily`/`weekly`/`monthly` + `interval ≥ 1`) and requires a due anchor.
  Instances exist only for opted-in templates — non-recurring tasks keep
  ranking from the raw note, so existing behavior is unchanged.
- `TaskInstance` = one concrete occurrence: its own row referencing the note
  by id, a concrete `due_at`, a status, and an `override` flag for
  manually-owned occurrences (never regenerated). Terminal (done/cancelled)
  occurrences are immutable and still occupy their slot.
- `domain.Materialize` is a **pure function** returning the occurrence
  schedule (`[]time.Time`): one-off = one copy at the due anchor (unless an
  instance already exists); recurring = occurrences in
  `[now − one period, now + horizon]` with a 14-day default horizon, deduped
  against existing occurrences — idempotent by construction. Monthly series
  clamp to month-end (Jan 31 → Feb 28 → Mar 31).
- Materialization runs on **write paths only**: task create/promote with a
  recurrence, the explicit `POST .../instances/materialize` endpoint (with
  `?horizon`), completing an occurrence (the series rolls forward while the
  template is open), and any PATCH that changes the rule or its due anchor
  (stale live occurrences are dropped, the new schedule regenerated). The
  `/now` read path never materializes.
- Scheduler ranks a recurring template via its **current live occurrence**
  (earliest non-terminal); a template with none is hard-filtered
  `no_current_instance`. The template's own status gates the series —
  done/cancelled closes it regardless of open instances.

## Stage 2.5b — Execution history ✅ (done)

- `Execution` records: start/end, outcome (done/deferred/cancelled), effort
  spent, note. Note-level, one open session per note.
- Feeds the scheduler through a read-only stats port: **observed effort** (most
  recent done session replaces the template estimate for effort fit) and
  **deferral count** (urgency boost, capped at +0.2). The `/now` read path
  never writes.
- Terminal states (`done`/`cancelled`) are immutable; only `deferred` can
  reopen to `open`. Mistakes are prevented, not papered over.

## Stage 5 — AI proposals + privacy (done; legacy layer removed in Stage 34)

> Historical note: the proposal pipeline (`Proposal`, `BuildAIContext`,
> `repository.AIClient`, `/api/v1/ai/*`) and its providers were removed in
> Stage 34. Only the `AITier`/`PrivacyScope.AllowsAI` privacy boundary remains,
> and it now governs MCP and OpenCode chat context.

- AI → `Proposal` → application layer → domain validation → state.
  AI never writes state directly. Generation is read-only; applying
  (`POST /api/v1/ai/proposals/apply`) validates against the same domain
  invariants as human input before persisting — rejected proposals leave
  state untouched.
- Proposal kinds: `PlanProposal` (create a note, optionally under an existing
  `part_of` parent) and `TaskProposal` (delta merge on an existing task note,
  nil fields = untouched). Both live in `internal/domain/proposal.go`.
- Privacy-scoped context assembly (`domain.BuildAIContext`): only notes whose
  `PrivacyScope` permits the target AI tier enter the prompt. The rule is
  fail-closed: `public` → any tier, `local-ai` → local only, `cloud-forbidden`
  → no tier; deleted notes never travel. Context uses the **provider's own
  tier** — where data physically travels is the boundary.
- Provider integration behind the `repository.AIClient` port; local and cloud
  are interchangeable. `internal/ai.Stub` is the deterministic reference
  adapter; real Ollama/OpenAI clients implement the same interface. No
  provider configured → generation fails closed (`ai_unavailable`, 503).

## Stage 6 — Full-text search ✅ (done)

- Endpoint: `GET /api/v1/search?q=&type=&tag=&limit=`. Search is a derived
  projection — reading it never writes state.
- **Recall lives in the store** (which notes match), **ranking is a pure
  domain rule** (`domain.RankSearchResults`, mirroring the scheduler). The
  split keeps behavior identical across stores and the ranking rule
  centralized:
  - `repository.SearchRepository` port + `storetest.CheckSearch` conformance
    suite (memory + SQLite must behave identically). Recall: all query terms
    must match as word prefixes in title/body/tags (case-insensitive,
    `domain.Tokenize` is the single word definition), deleted notes excluded,
    `type`/exact `tag` filters applied, deterministic order (created_at asc,
    id asc). Recall is intentionally uncapped — capping belongs to ranking.
  - SQLite adapter: **FTS5 virtual table** (`notes_fts`) kept in sync on note
    create/update/soft delete inside the same transactions; pre-Stage-6
    databases are backfilled on open. Memory adapter scans the same content.
- Ranking: weighted title (1.0) > body (0.6) > tag (0.4), normalized to [0,1],
  ties broken by id, capped by `limit` (default 20). Every hit lists the
  fields that matched (`title`/`body`/`tag`). Zero-score candidates are
  dropped (recall-agreement guard).
- Validation: empty/whitespace queries → `ErrInvalidSearchQuery` →
  `invalid_search_query` (400); unknown `type=` rejected like note creation
  (`invalid_note_type`); negative/non-numeric `limit` → `bad_request` (400).

## Stage 7 — Next action per goal ✅ (done)

- Endpoint: `GET /api/v1/goals/{id}/next?limit=`. Answers "now" one level up:
  given a goal, what is the next concrete action? A derived projection —
  reading it never writes state, and both `/now` and goal depth rank the
  **identical snapshot** (shared `loadSchedulerSnapshot` builder), so a goal's
  best next action is always the top task `/now` would report for it.
- **Lineage: `domain.GoalDescendants`** — every note reachable from the goal
  going down `part_of` / `derived_from` edges (children and below),
  depth-capped at 6 and cycle-safe (visited set). Structural: the application
  intersects it with its live-task projection, so deleted targets never rank.
- **Ranking: the exact `/now` rule** — the goal's actionable descendants go
  through `domain.RankTasks` (same hard filters, same weighted scoring, same
  reasons, capped by `limit`, default 10); excluded lineage tasks are reported
  with reasons like `/now`. Goals without actionable descendants project an
  empty, non-nil result — no error.
- Guards: missing goal → `ErrNotFound` (404); soft-deleted goal →
  `ErrNoteDeleted` (`note_deleted`, 409); a note that is not a goal →
  `ErrNotGoal` (`not_goal`, 409 — new sentinel, locked in `errors_test`).
- Reuse: `SchedulerService.Now` was refactored to call the shared snapshot
  builder; `GoalService.Next` reuses it verbatim, keeping the two projections
  deterministic and consistent (no behavior change, `make test` green).

## Stage 8 — Blob GC + media scrub ✅ (done)

- **Upload-time scrub** (`internal/media`): every upload passes through
  `media.Scrub` before `blobs.Put`, so the content address (SHA-256) covers
  exactly the scrubbed bytes — dedup, checksum and key never see the original.
  JPEG/PNG/WebP are sniffed by magic bytes (never by client MIME) and walked as
  allow-listed structures: JPEG keeps structural markers, JFIF and ICC, and
  rebuilds Exif down to the Orientation tag alone (photos still rotate; GPS,
  camera make, XMP, IPTC and comments die); PNG keeps render-critical chunks
  (IHDR/PLTE/IDAT/IEND/tRNS/gAMA/cHRM/sRGB/iCCP/sBIT/bKGD/pHYs) and copies
  them verbatim — tEXt/zTXt/iTXt/eXIf/tIME and unknown chunks are dropped;
  WebP keeps VP8/VP8L/VP8X/ALPH/ANIM/ANMF/ICCP/FCRP and drops EXIF/XMP chunks.
  Everything else (HEIC, video, audio, text) passes through byte-identical with
  `scrubbed=false`.
- **Fail closed**: a file that sniffs as JPEG/PNG/WebP but cannot be walked
  safely (truncated, broken lengths, missing terminators) is rejected as
  `invalid_attachment` (400) and no partial blob survives the failed upload.
  A malformed Exif payload inside a sound JPEG is the one soft spot: its whole
  segment is dropped, which is privacy-safe and keeps the upload usable.
- **`Attachment.Scrubbed`** records whether the transform ran (domain field,
  SQLite column with ALTER migration, storetest roundtrip, `scrubbed` in JSON).
- **Garbage collection** (`POST /api/v1/admin/gc`): `domain.GarbageCollect` is
  a pure plan over read-only snapshots (all rows + all blob keys) —
  tombstones older than `ATTACHMENT_PURGE_GRACE_DAYS` (default 30) are purged,
  then every blob no surviving row references is freed. The reference-count
  invariant lives in the domain: a key shared with a surviving row is never
  freed. `0` days = orphan-only mode (rows never purged; only crash-orphans —
  blobs with no row at all — collected). The pass is a manual admin endpoint,
  never a background ticker; run it while no uploads are in flight.
- New port methods (both adapters + conformance suite):
  `AttachmentRepository.ListAllAttachments` / `PurgeAttachments`,
  `BlobStore.List`.

## Stage 9 — Mind-map backend: snapshot, canvas positions, reusable file nodes ✅ (done)

- **Whole-graph snapshot**: `GET /api/v1/graph?include_deleted=` projects every
  note, relation, attachment, reuse link and stored position in **one read**
  (arrays always non-nil). Reading never writes. `etag` fingerprints the
  snapshot (counts + max `updated_at` per mutable collection) so a client can
  skip unchanged reloads; it is deliberately not a monotonic revision.
- **Canvas positions are user state**: `domain.CanvasNode` is addressed by
  `(kind, id)` — `note` or `attachment` — so notes and file nodes share an id
  space without colliding. Coordinates must be finite (NaN/Inf rejected). The
  client owns the free placement; nodes without a stored position get a
  deterministic client-side fallback, and `PUT /api/v1/canvas/nodes` stores a
  drag as one bulk write (application stamps `updated_at`).
- **Reusable file nodes**: the attachment's own `note_id` stays its origin
  (privacy inheritance); `AttachmentLink` adds explicit many-to-many reuse, so
  one file node appears on several notes without duplicating rows or bytes.
  `ListAttachments(note)` returns owned **and** linked attachments (deduped).
  Links are not relation kinds — attachments are not notes. Linking is
  idempotent, rejects missing endpoints (`ErrNotFound`) and deleted
  notes/attachments (`ErrNoteDeleted`/`ErrNotFound`); purging an attachment
  removes its links in the same transaction.
- **Image dimensions** (`width`/`height`, 0 = unknown/non-image) are captured
  at upload from a bounded 1 MiB head probe (stdlib JPEG/PNG/GIF decoders; WebP
  stays 0×0 and the client derives aspect ratio from its thumbnail), so the
  canvas reserves the right shape before thumbnails load.
- Ports + conformance: `CanvasNodeRepository` (`UpsertCanvasNodes` bulk,
  `ListCanvasNodes` ordered by `(kind, id)`) and three attachment-link methods;
  memory + SQLite adapters share the suite. SQLite: `canvas_nodes` and
  `attachment_links` tables, `width`/`height` columns with tolerant ALTER
  migrations.
- Delivery: `GET /api/v1/graph`, `GET|PUT /api/v1/canvas/nodes`,
  `POST /api/v1/attachments/{id}/links`,
  `DELETE /api/v1/attachments/{id}/links/{noteID}` +
  `invalid_canvas_node` (400) in the locked error map.

## Stage 10 — Mind-map client: React + Canvas 2D ✅ (done)

- **Monorepo**: `client/` (Vite + React 19 + TypeScript + MUI), a pure API
  consumer — the Go binary, ports and domain are untouched. Dev proxy
  `/api` → `:8080`, so the browser sees one origin; the same SPA runs inside
  Tauri's webview later.
- **Imperative canvas**: Canvas 2D draws the graph; React never reconciles
  individual nodes (the shell only renders overlays). Node positions are
  centres in world space; pan/zoom is a pure viewport transform.
- **Pure, deterministic layout**: `fallbackLayout` places only nodes without a
  stored position (golden-angle spiral from the centre; manual positions
  always win, reading never writes) and parks file nodes around their anchor
  note. `arrangeLayout` is an explicit radial tidy tree over `part_of` — a
  single root is centred, children sit on outer rings with parent sectors,
  cycles can only defer to the spiral fallback. Both are unit-tested.
- **Interaction**: dragging a node moves it optimistically and persists one
  bulk `PUT /api/v1/canvas/nodes` on drop; background drag pans; wheel zooms
  at the cursor; clicking selects and opens a read-only MUI drawer (note
  metadata, task attributes, body preview, owned + linked attachments; a file
  node lists the notes that reuse it). `a` = arrange, `f` = fit, `Esc` =
  close — the keyboard router fixes the priority **modal/drawer > editable
  field > canvas** that the Vim engine will keep.
- **Client thumbnails**: images are decoded once, downscaled to 192 px and
  cached in IndexedDB by content address; other media render an extension
  glyph. Server-side thumbnails stay deferred until they prove necessary.
- Gates: `make client-build` (tsc + Vite), `make client-test` (Vitest) and
  `make test-all`; Go gates unchanged.

## Stage 11 — Files on the map: drop, paste, reuse ✅ (done)

- **Drop onto a note**: files dropped on the canvas upload to the note under
  the cursor (one multipart POST per file). Dropping on empty space or on a
  file node is rejected with a hint — only notes own attachments; file nodes
  are attachments themselves. Duplicate drops dedupe at the blob layer.
- **Paste from the clipboard**: with a note selected, pasted files upload to
  it. Browser-named blobs (`image.png`) get deterministic safe basenames
  (`pasted-YYYYMMDD-HHMMSS.ext`); copied files keep their own name. The paste
  handler respects the same priority as the keyboard router (modal > editable
  field > canvas).
- **Reuse and unlink**: the note drawer links an existing stored file
  ("Link existing"), the file node links itself to another note ("Link to
  note"), and both list their usage with per-edge unlink buttons. The owner
  stays the privacy origin and cannot be unlinked from itself.
- **Data flow**: upload/link/unlink are client write paths against the
  existing API (`POST /notes/{id}/attachments`, `POST|DELETE
  /attachments/{id}/links`). After a write the client reloads the snapshot
  and **preserves on-screen positions** (server positions overlay local ones,
  new nodes get the deterministic fallback), then selects the uploaded file
  node so it is immediately visible.
- Pure helpers are unit-tested: link candidates (owned/linked excluded),
  owner-vs-linked usage, pasted filename safety (extension mapping, MIME
  fallback, no separators). Unknown attachments offer no link candidates
  (fail-closed rather than a server 404).

## Stage 12 — Vim engine: keyboard-first navigation ✅ (done)

- **Pure engine** (`client/src/keyboard/engine.ts`): a state machine mapping
  keystrokes to commands — no DOM, no React. Supports counts (`3j`), multi-key
  prefixes (`gg`, `zz`), and a search mode where every printable key is
  literal text. Commands are a closed union (`move`, `first-root`,
  `last-root`, `center`, `arrange`, `fit`, `open`, `close`, `search:*`), so the
  editing modes of the next stage extend the union without reshaping the hook.
- **Spatial navigation** (`navigate.ts`): `hjkl` picks the nearest node in a
  direction, penalising sideways drift (straight-right beats a closer
  diagonal); nodes behind the cursor never move backwards. `gg`/`G` jump to
  the first/last **root** in top-left order (`part_of` lineage); a cycle or
  missing roots fall back to all nodes so navigation never dead-ends. With
  nothing selected, the first movement selects the first root.
- **Search** (`search.ts`): `/` filters the loaded snapshot by title, tags and
  filename (case-insensitive), previews the first match live, `Enter` commits,
  `Esc` restores the previous selection, `n`/`N` cycle with counts. Pure
  filter/cycle functions, unit-tested.
- **Viewport**: selection is auto-kept on screen (`ensureVisible`, 48 px
  margin); `zz`/`Enter` centre it (`centerOn`). Panning/zoom stay untouched by
  selection changes.
- **Keyboard priority** unchanged and explicit: open MUI modal (picker
  dialogs) > editable field > Vim engine. Consumed keys always
  `preventDefault`.
- **UI**: the node panel became **persistent and non-modal** — navigation
  keeps working while it is open, and only picker dialogs take the keyboard.
  A Vim-style status line shows mode (`NORMAL`/`SEARCH`), pending keys/count,
  live `/query`, match position (`3/7`), the selected title and the
  discoverable shortcuts.
- Tests: 60 client specs (engine grammar, navigation geometry, roots,
  viewport helpers, search) plus the existing layout/index suites.

## Stage 13 — Editing: create, rename, delete, move, undo + body editor ✅ (done)

- **Reversible soft delete (backend)**: `POST /api/v1/notes/{id}/restore`
  clears the tombstone and re-adds the note to the FTS index in one
  transaction. The stable id never changes, so every relation that survived
  deletion is live again with it. Port + conformance suite extended
  (`NoteRepository.Restore`, idempotent on live notes, `ErrNotFound` when
  absent); search tests prove a restored note becomes searchable again.
- **Vim editing commands** (pure engine additions, unit-tested): `i` rename,
  `o` sibling, `O` root, `Tab` child, `dd` delete, `m` move, `e` body,
  `u` undo. `d` is a real pending prefix (`dd`), and a stray key resets it.
- **Rename** opens a Vim-style line above the status bar (input owns the
  keyboard while focused); Enter saves, Esc cancels.
- **Create** makes an `info` note titled *Untitled*, copies the selected
  note's `part_of` parents for a sibling, links a child under the selection,
  then selects the new node and opens rename immediately.
- **Move** replaces all `part_of` parents with one chosen parent through a
  picker that excludes the note itself and its whole subtree (cycle-safe
  `descendantNoteIDs`); self/cycle checks remain server-side.
- **Undo** is a client stack of inverse operations (`u`, depth shown in the
  status line): create → delete, rename/body → patch back, delete → restore,
  move → remove the new edge and re-add the old ones. A failed undo is kept on
  the stack.
- **Body editor**: CodeMirror 6 + `@replit/codemirror-vim` + markdown in a
  dialog; Escape stays with vim (the dialog ignores the escape-close reason),
  Save patches `body`. Body edits are undoable like everything else.
- **Drawer actions** mirror the keys (Rename / Body / Move / Delete) so the
  features are discoverable without a cheat sheet.
- Tests: 72 client specs; live smoke: rename → relation → body → delete →
  search excludes → restore → search matches → move.

## Stage 14 — Command palette + editor polish ✅ (done)

- **Palette** (`:` or `Ctrl/Cmd+P`; the alias matters on non-Latin layouts):
  a Vim-style line above the status bar with a filtered command list — label,
  id and keywords are matched case-insensitively, prerequisites hide commands
  that cannot run (rename/move/delete need a note selection). `↑`/`↓`/`Tab`
  move the highlight, `Enter` runs, `Esc` closes.
- **Registry** (`client/src/commands/registry.ts`): pure data — id, label,
  shortcut, keywords, `needs` prerequisite and a handler invoked through a
  `CommandContext`. Enablement and filtering are pure functions, unit-tested;
  the UI stays dumb. Commands cover navigation (arrange/fit/center/reload),
  creation (child/sibling/root), editing (rename/body/move/delete/undo) and
  search.
- **Engine**: one new command (`:` → `command-open`); the palette input owns
  the keyboard while open, exactly like rename, so editable-field priority is
  preserved without a second text mode in the state machine.
- **Ex commands in the body editor**: `:w` saves, `:q` closes, `:wq` does both
  — registered through `Vim.defineEx` with refs so the handlers always point at
  the live dialog. Escape stays owned by vim.
- **Lazy editor**: the CodeMirror dialog is `React.lazy`-loaded into its own
  chunk; the initial shell no longer carries the editor. The Vite warning
  limit is raised to 800 kB because the remaining size (MUI shell) is expected
  for a desktop app.

## Stage 15 — Visual subtree selection + group operations ✅ (done)

- **Selection model**: the primary node stays the navigation anchor and the
  detail panel, while a `Set` of keys carries the visual selection. `V`
  selects the primary and its entire `part_of` subtree (attachments select
  themselves); `Esc` clears everything.
- **Rendering**: every selected node gets an accent ring, the primary a
  stronger one with a glow; the status line shows `N selected`.
- **Group drag**: dragging any selected node moves the whole selection by the
  same delta; on drop all positions persist in one bulk upsert (the canvas
  never marks nodes individually).
- **Group delete**: `dd` soft-deletes every selected note, with **one** undo
  entry that restores them all. Files are attachments and are never deleted by
  this command.
- **Group move**: `m` re-parents only the selection **roots** — descendants
  follow their parent automatically, so a subtree moves with one relation
  change per root. The target picker excludes every selected subtree.
- **Pure helpers**: `subtreeKeys` (node + descendants, cycle-safe via the
  existing descendant walk) and `selectionRoots` (selected notes without a
  selected ancestor), both unit-tested; no cycles or duplicate work when a
  selection is nested.
- Command palette gains "Select subtree" (`V`) and "Clear selection" (`Esc`).

## Stage 16 — Panel overlay, shared pickers, search autocomplete ✅ (done)

- **Selection and panel are independent**: picking a node no longer opens the
  detail panel. `Space` toggles it for the primary selection, a **double-click**
  toggles it for the clicked node, and `/` + Enter opens it after confirming a
  search. The panel is an **overlay** (`position: absolute`) inside the canvas
  area, so opening/closing it never changes the canvas width — this removes the
  layout jitter. Background clicks pan and **keep** the selection; `Esc` closes
  the panel, then clears the selection.
- **`R` reload** joins `a`/`f` as a first-class Vim bind (and a palette entry).
- **One list contract everywhere** (`ListPicker` + pure `listNav`): type to
  filter, `Ctrl+j`/`Ctrl+k` (or ↑/↓/Tab) move, `Ctrl+o` or `Enter` confirm,
  `Esc` cancel. Plain `j/k/o` remain literal text — the search field is the
  only text owner. Converted: command palette, move picker, "Link existing" /
  "Link to note" pickers, and `/` search.
- **Search rework**: `/` now opens an input-driven overlay with an
  autocomplete list above the line, each row showing **title · type · #tags**
  (files show their filename). Confirm selects the node, opens the panel and
  centres it; `Esc` restores the previous selection. `n`/`N` keep cycling the
  last match set (matches are stored when the list closes).
- **Engine simplified**: the hidden search mode is gone. The state machine now
  only tracks count/prefix; all text entry lives in inputs (rename, palette,
  search, pickers), so there is exactly one keyboard owner at a time and the
  editable-field priority can never fight a hidden mode.
- Tests: pure list filtering/wraparound (`listNav`), engine grammar updated
  (`R`, Space, `/`, palette, subtree), 87 client specs total.

## Stage 17 — Tags, relations UI, attachment preview, position mode ✅ (done)

- **Tags**: `t` opens a Vim-style comma-separated line; the panel shows chips
  with `×` for single-tag removal. Both paths PATCH `tags` and push an undo
  entry; the tags line is the same `RenameBar` component with a label.
- **Relations UI**: `L` opens a two-step picker — relation kind
  (`part_of`, `depends_on`, `derived_from`, `related_to`) then target note
  (self and, for `part_of`, the whole subtree are excluded client-side; cycles
  remain server-enforced). The panel lists incoming/outgoing edges with kind
  and an unlink button (undo re-adds the edge). Palette entries mirror both.
- **Attachment preview**: a full-screen lightbox for images (wheel zoom at the
  cursor, drag to pan, double-click reset, +/−/reset buttons) and videos
  (native controls); other files offer a direct link. Attachment rows now have
  **Preview** and **Focus on map** actions — focus selects the file node and
  centres it.
- **Position mode (`M`)**: the engine gains a real mode: `hjkl` nudges the
  selection by 24 px, `HJKL` by 120 px, counts multiply the step
  (`3j` = 72 px). Edits/deletes are inert in this mode, `Esc`/`M` exits, and
  the status line shows `MOVE`. The whole selection moves together and
  persists through the usual bulk upsert.
- Tests: engine grammar for tags/relate/move mode (24 engine specs), registry
  entries for the new commands; 93 client specs total.

## Stage 18 — Manual-testing fixes: editor, overlays, tags, help ✅ (done)

- **Body editor actually renders**: the CodeMirror view is now created from a
  **callback ref**, because MUI Dialog mounts its children through the
  transition *after* the parent's effects, so the old `useEffect` always saw a
  nil host ref. The editor focuses itself and starts in **insert mode**
  (`Vim.handleKey(cm, "i")`), with the vim mode line enabled; `:w`/`:q`/`:wq`
  work, and Save was verified against the API in a real Chromium.
- **No more map jitter from bottom bars**: search, palette, rename and tags are
  absolute overlays inside the canvas area, like the detail panel. Opening any
  of them no longer changes the canvas size (verified by comparing the canvas
  box before/after in Playwright).
- **Arrange respects the selection**: `a` lays out only the selected subtree,
  centred on the root's current position; all other nodes keep their
  positions. With no selection it still arranges the whole map. Attachments
  hanging off subtree notes are included.
- **Keyboard camera**: `+`/`=` zoom in, `-` zoom out, leading `0` resets zoom,
  arrow keys pan. The viewport is lifted into the app so keyboard, pointer,
  fit, focus and arrange share one source of truth.
- **Tags editor redesign**: chips for the current tags with `×`, a suggestion
  list of tags already used in the graph while typing, `Ctrl+j/k` and
  `Enter` to add, Backspace on an empty field to remove the last chip,
  `Ctrl+o`/Save to apply (one PATCH + undo), `Esc` to cancel.
- **Metadata vs tags clarified**: the panel labels `type: …` and
  `privacy: …` separately; the TAGS section shows only real tags and its own
  edit affordance.
- **Focus is camera-only**: attachment and relation "focus" buttons centre the
  node without changing the selection or opening the panel (verified in
  Chromium). Search confirm remains select + panel + centre.
- **Help**: `?` opens a grouped shortcut cheatsheet (navigation, camera,
  panel/search, editing, selection/position, lists); the status bar keeps a
  short always-visible hint (`hjkl · / · : · ?`).
- **Attachment layout**: ring radius raised to 260 px with the existing angular
  fan; tests now assert ≥200 px from the anchor and ≥150 px between files (the
  old 130 px overlapped the 210 px note and 132 px file nodes).
- Playwright + Chromium installed as the acceptance harness for the next stage.

## Stage 19 — Note properties (type & privacy) + editor theme ✅ (done)

- **Full type conversion (backend)**: `Note.ConvertType` moves between any two
  types in the closed set. A `task` target installs default task attributes;
  leaving `task` drops them. `NoteService.ConvertType` enforces the graph guard
  (no children, no dependents) exactly like demote, and
  `PUT /api/v1/notes/{id}/type` exposes it. Domain, application and HTTP tests
  cover the whole matrix, invalid targets, deleted/missing notes and the
  guarded task→non-task path (`409 demote_blocked`).
- **Properties dialog (`P`)**: a searchable list of all types and privacy
  scopes with the current value marked; selecting applies immediately, with
  undo entries for both type and privacy (`PATCH` reuses the existing privacy
  field). Also reachable from the panel (Properties button, clickable
  type/privacy chips) and the command palette.
- **Privacy editing** needed no backend change — the PATCH path already
  supported `privacy`; the client now exposes it with undo.
- **Custom CodeMirror theme**: app palette (dark background `#0f131a`, text
  `#d5deeb`, accent `#7aa2f7`, zebra gutters) plus a markdown-aware highlight
  style (headings, bold/italic, links, code, lists, quotes) and styled vim
  mode line. No third-party theme dependency.
- Tests: 102 client specs; Go suite extended with conversion tests at every
  layer. Verified in Chromium: info→goal, privacy→local-ai, guarded
  task→info with children, and the dark editor background.

## Stage 20 — Markdown bodies on the map, preview, panel-aware camera ✅ (done)

- **Markdown in nodes**: notes render up to 10 formatted lines of their body —
  headings, **bold**, *italic*, inline `code`, bullet/numbered lists, quotes
  and fenced code. A small parser + canvas layout module (both pure,
  unit-tested) feeds the renderer; nodes grow with their content and show `…`
  when truncated. The sidebar no longer duplicates the body (the editor and
  preview own it).
- **Full-body preview**: `p` or the panel's **Preview** button opens a
  read-only dialog with the whole body rendered as escaped HTML (our own
  subset renderer — no raw HTML passthrough, `javascript:` links rejected).
- **Panel-aware camera**: focus, ensure-visible and fit now centre in the
  **visible** area (`canvas width − panel width` when the panel is open), so a
  focused node is not hidden behind the overlay. `ensureVisible` takes a right
  inset; the inset is unit-tested.
- **Collision-safe subtree arrange**: `Ctrl+a` (plain `a` freed) arranges the
  selected subtree with a dedicated layout: the root stays, descendants fan
  out in the wedge opposite its parent, every foreign node box is an obstacle,
  siblings repel each other, attachments park near their anchor, and if the
  block still cannot fit it shifts as a whole. Verified in Chromium: zero
  subtree/outside overlaps after arranging a nested task.
- Camera math, subtree layout, markdown parsing/HTML and canvas layout are all
  pure and covered by Vitest (118 specs total).

## Stage 21 — Single binary, browser launch, acceptance tests ✅ (done)

- **Embedded client**: a new `internal/web` package embeds the compiled SPA
  (`//go:embed all:dist`) and serves it with SPA fallback for client routes.
  API paths are never swallowed (`/api/…` unknown → 404); hashed assets get
  `immutable` caching, the shell is `no-cache`; a missing build answers 503
  with “run make build”. Handler rules are unit-tested with an in-memory FS,
  and a committed `.keep` keeps fresh clones compiling before the first build.
- **One binary**: `make build` compiles the client, copies it into
  `internal/web/dist`, then builds `bin/workoverlord`. The client is no longer
  a separate deployment; `make run` builds, starts and opens the browser.
- **Launch behaviour**: `--no-open` for headless/containers; by default the
  binary opens the default browser (xdg-open/open/rundll32). If the address is
  already in use **and `/healthz` answers**, the new process just opens the
  browser and exits successfully (single-instance). `ADDR` now defaults to
  `127.0.0.1:8080` (safer for a personal app; use `0.0.0.0:8080` on a VPS).
- **Packaging**: multi-stage Dockerfile builds the SPA in Node, embeds it in a
  static Go binary, and runs it non-root with `--no-open` and a data volume.
- **Playwright acceptance** (`make acceptance`): 13 tests against the compiled
  binary on a throwaway DB — SPA/health, help, overlay bars not resizing the
  canvas, search + panel + markdown preview, properties (type/privacy),
  `Ctrl+a` vs plain `a`, rename/tags/body, create + delete + undo, position
  mode 24 px, subtree selection, camera-only focus, attachment lightbox.

## Stage 22 — Acceptance coverage expansion ✅ (done)

- **Scope**: the Playwright suite grew from 13 to **88 tests** in eleven specs,
  all running against the embedded single binary on a throwaway DB.
- **Infrastructure**: a worker-scoped `APIRequestContext` fixture (`fixtures.ts`)
  seeds state through the public API; each spec uses a unique title prefix and
  deletes its notes/attachments in `afterAll`, so files cannot pollute each
  other. Assertions use `expect.poll`, `waitForRequest` and response checks —
  no arbitrary sleeps, no screenshot diffs.
- **Deterministic canvas**: the map exposes `data-camera-x/y/zoom`; a helper
  converts seeded world positions into screen coordinates
  (`box + world × zoom + camera`). Pointer, drag, pan, zoom, fit, focus and
  group-move tests therefore exercise real mouse input instead of test-only
  hooks in the domain.
- **Spec matrix**: shell/SPA/single-instance, search + palette, notes editing
  (create/rename/delete/undo/body/vim/reload), tags + properties (type,
  demote guard, privacy), all relation kinds + target pruning + unlink/focus,
  camera navigation + whole/subtree arrange, pointer interaction, position
  mode, attachments (upload/dedupe/lightbox/link/drop), the HTTP contract
  (snapshot/etag, error codes, filters/restore, search, `/now`, privacy
  filtering, Range/GC) and persistence across reload/process.
- **Testability hooks** (no UX change): `data-testid` on status segments,
  panel title/type/privacy/tags/relations, picker list/rows/input, tags bar,
  error banner and map/drop area; camera attributes on the canvas; accessible
  labels for lightbox zoom and attachment unlink.
- **Verified**: `make acceptance` 88/88 in ~30 s; `tsc`, 118 Vitest specs,
  `make test`, `go vet` and `gofmt` clean.

## Stage 23 — GitHub Releases, six-platform binaries ✅ (done)

- **CI** (`.github/workflows/ci.yml`): every push to `main` and every PR runs
  Go formatting/vet/tests, client typecheck/unit tests/build, then the full
  **89-test Playwright acceptance suite** against the compiled binary with
  Chromium.
- **Release** (`.github/workflows/release.yml`): pushing a `v*` tag verifies
  the tree, runs acceptance, builds the SPA once, cross-compiles with
  `CGO_ENABLED=0` for **linux/darwin/windows × amd64/arm64**, embeds the SPA
  into each binary, and publishes a GitHub Release with generated notes and a
  `SHA256SUMS` file.
- **Versioned binary**: `main.version` is injected with
  `-ldflags "-X main.version=vX.Y.Z"`; `--version` prints it. `make build`
  stamps `git describe` locally so development builds are identifiable.
- **Assets**: raw single binaries (no installer yet):
  `workoverlord-vX.Y.Z-<os>-<arch>[.exe]`, produced and verified locally for
  all six targets (ELF/Mach-O/PE), 13–14 MB each including the SPA.
- **Install docs**: README explains asset choice, checksum verification,
  first-run data files (`workoverlord.db`, `blobs/`), and the unsigned-binary
  caveat (Gatekeeper/SmartScreen).
- **First release**: `v0.1.0` created from the Stage 23 commit; the workflow
  gates the release on the same tests as CI.

### Decisions (locked)

- Releases are tag-driven and reproducible from a clean checkout; no local
  build artifacts are uploaded by hand.
- Cross-compilation is pure Go (`modernc.org/sqlite`, `CGO_ENABLED=0`), so one
  Ubuntu runner builds all six targets.
- Binaries are raw executables keyed by OS/arch; archives and installers can
  be added later without changing the asset contract.
- Builds are not code-signed/notarized yet — documented explicitly rather
  than silently shipping an unsigned surprise.
- A release never bypasses tests: formatting, vet, Go tests, client units and
  browser acceptance must all pass before the build matrix starts.

## Stage 24 — README audit, screenshots, AI TODO ✅ (done; AI TODO removed in Stage 34)

- **Accuracy pass**: fixed duplicated `V` copy, the wrong “Intent” example and
  goal “target date”, the Tauri/mobile claim, `make test` vs `make test-all`,
  the broken `{id}` curl examples (now shell variables), `POST /notes` types,
  single-click vs double-click panel behaviour, and the release data-directory
  wording; added macOS/Windows checksum commands.
- **Screenshots**: a separate Playwright capture config
  (`client/screenshots/`) seeds a throwaway demo graph through the API and
  writes five 1440×900@2x PNGs — overview, search, command palette, properties,
  body editor — plus an animated `demo.gif` (ffmpeg, optional) under
  `docs/screenshots/`. `make screenshots` regenerates them; the acceptance
  suite is untouched.
- **AI TODO** *(historical; superseded in Stage 34)*: README had a `TODO / Next`
  section spelling out the missing AI integration work (real Ollama/OpenAI-
  compatible providers, proposal review UI, tier/context preview, contract
  tests) alongside signing, backup/export and packaging. Stage 34 removed that
  legacy pipeline and replaced it with MCP + embedded OpenCode chat.
- **Verified**: `make screenshots`, `make acceptance` 89/89, `tsc`, Vitest 118,
  Go tests/vet/gofmt.

### Decisions (locked)

- Screenshots are reproducible artifacts from demo data, never captured from a
  personal database.
- Static PNGs remain the accessible fallback; the GIF is a convenience and
  must not be required to understand the README.
- The screenshot run stays out of CI acceptance so it cannot slow or flake the
  release gate.

## Stage 25 — Manual-testing fixes ✅ (done)

- **Pointer/selection**: a background click (no drag) closes the panel and
  clears the selection; a background drag still pans without clearing.
- **Navigation**: the first `hjkl` on a large map starts from the visible node
  nearest the centre of the panel-free viewport, with a nearest-node fallback.
- **Search**: rows are one line (title left; type + tags right) and keyboard
  navigation scrolls the active row into view.
- **Rendering**: type/status and tags moved to the node footer (tags on their
  own line); non-public privacy draws a lock (amber local-ai, red
  cloud-forbidden); the detail panel renders formatted markdown instead of a
  raw `<pre>`; blank source lines are preserved as paragraph gaps on the map.
- **Editor**: the vim command/search line is light; selected text gets a bright
  blue background and white glyphs.
- **Pinned positions**: `canvas_nodes.pinned` (SQLite migration, memory
  adapter, HTTP `PUT`, graph snapshot); `S` toggles pin, panel control, pin
  marker on nodes; arrange keeps pinned positions while still moving the rest.
- **Relation shortcuts**: `gp`/`gd`/`gr`/`gf` open the target picker directly
  for part_of/depends_on/related_to/derived_from; `L` remains the full picker.
- **Tests**: unit coverage for navigation, engine commands, picker tags,
  privacy badges and pinned layout; acceptance additions for every item
  (**97 tests**).
- **Verified**: `make acceptance` 97/97, `tsc`, Vitest 132, Go tests/vet/gofmt,
  regenerated screenshots + animated tour.

## Stage 26 — Task workflow UI ✅ (done)

- **What now?** (`W`): a dialog over `GET /api/v1/now` renders ranked candidates
  with score, type/status and humanized reasons; context-tag / available-minute
  filters, refresh, and an expandable excluded list. Picking a candidate
  selects and centres the note.
- **Goal next action**: a goal's panel button opens the same projection over
  `GET /api/v1/goals/{id}/next`.
- **Task attributes** (`a`): status, importance, effort, due and recurrence via
  a full-replacement endpoint (`PUT /api/v1/notes/{id}/task`) so optional fields
  can be cleared; PATCH merge semantics remain unchanged for compatibility.
  The dialog also offers **Convert to info** (with confirmation and the same
  children/dependents guard as demote) and undo restores the task attributes.
- **Executions**: the task panel starts a session, shows a live elapsed timer,
  finishes it as done/deferred/cancelled, reopens deferred sessions and lists
  recent history. Execution stats then feed the scheduler ranking.
- **Recurring tasks**: the panel materializes occurrences and lists/completes/
  cancels recent instances.
- **Keyboard/docs**: `W`, `a`, palette entries, HelpDialog; README/API and
  screenshots (including a `now.png` tour frame).
- **Tests**: 11 new Playwright scenarios (**108 total**), task form/scheduler
  display unit tests (**139 Vitest**), Go tests for wholesale task replacement.
- **Verified**: `make acceptance` 108/108, `tsc`, Vitest, Go tests/vet/gofmt.

## Stage 27 — AI proposals + providers ✅ (done; removed in Stage 34)

> Historical note: all providers, env vars, endpoints, UI and tests in this
> stage were removed in Stage 34. The `AllowsAI` privacy boundary remains for
> MCP and chat context.

- **Providers** behind the existing `repository.AIClient`:
  - Ollama (`/api/chat`, JSON mode) for local-first use;
  - OpenAI-compatible `/chat/completions` (API key, configurable base URL);
  - deterministic `stub` for demos/acceptance; `none` is the default.
- **Config**: `AI_PROVIDER`, optional `AI_TIER`, `OLLAMA_URL/MODEL`,
  `OPENAI_BASE_URL/MODEL/API_KEY`, `AI_TIMEOUT`. Invalid configuration logs a
  warning and runs with AI disabled; no secrets are exposed.
- **Status**: `GET /api/v1/ai/status` reports configured provider + tier;
  provider failures map to `ai_unavailable` (503).
- **Context boundary**: generation only receives the provider tier's pruned
  context; `cloud-forbidden` never leaves, `local-ai` only goes local. The
  client can preview exactly that list with privacy badges.
- **UI** (`I`): goal/instruction input, provider/tier status, context preview,
  generated task/plan proposals with reasons/deltas, per-proposal Apply, and
  success/error feedback. AI remains proposal-only; apply uses the existing
  validated proposal endpoints.
- **Tests**: provider contract tests with `httptest` (request shape, auth,
  errors, malformed JSON), status endpoint, and Playwright acceptance against
  `AI_PROVIDER=stub` — context pruning + apply task/plan.
- **Docs**: README env/API/AI section, HelpDialog, AI screenshot + seven-frame
  demo GIF.
- **Verified**: `make acceptance` 111/111, `tsc`, Vitest 139, Go tests/vet/gofmt.

## Stage 28 — One-click backup ✅ (done)

- **Consistent archive**: `GET /api/v1/admin/backup` streams a `.tar.gz`
  containing `workoverlord.db` (taken with SQLite `VACUUM INTO`, WAL-safe),
  every content-addressed blob under `blobs/`, and a `manifest.json`
  (format/created_at/blob_count).
- **Ports**: `repository.DatabaseBackup` is optional; the SQLite adapter
  implements it, memory stores do not. The application `BackupService` streams
  the archive without mutating state.
- **UI**: toolbar **Backup** button and `B` shortcut trigger a browser download
  with a timestamped filename; Help/README document it.
- **Restore**: documented stop-server → extract → run with `DB_PATH`/`BLOB_DIR`;
  the previous data directory is kept until verified. No destructive in-app
  import endpoint.
- **Security**: localhost-by-default app; the archive endpoint is unauthenticated
  like the rest of the local app, and README warns to put auth in front when
  exposing `ADDR`.
- **Tests**: Go archive test (SQLite header, manifest, blob bytes), Playwright
  download tests for toolbar and `B`, full acceptance **113**.
- **Verified**: `make acceptance` 113/113, `tsc`, Vitest 139, Go tests/vet/gofmt.

## Stage 29 — CI/release hygiene ✅ (done)

- **Actions**: upgraded to the current majors — `checkout@v7`,
  `setup-go@v7`, `setup-node@v7`, `upload-artifact@v7`,
  `download-artifact@v8` (all Node 24 based, no more Node 20 deprecation
  annotations).
- **Release smoke test**: after `gh release create`, the publish job downloads
  the published `linux-amd64` asset plus `SHA256SUMS`, verifies the checksum,
  runs `--version`, and asserts it equals the tag. A broken release now fails
  the workflow itself.
- **Dependabot**: weekly Go modules, client npm and GitHub Actions updates.
- **Backlog cleanup**: stale “real AI providers” entries marked resolved
  (Stage 27; the legacy AI layer was removed in Stage 34); remaining work
  explicitly listed portable export/import, signing and packaging.
- **Verified**: actionlint clean, CI green on the new action majors, release
  `v0.5.1` published through the smoke-tested workflow.

## Stage 30 — Keyboard completeness ✅ (done; AI proposal UI removed in Stage 34)

> Historical note: the AI proposal list and goal/instruction form referenced
> below were removed in Stage 34; the keyboard list conventions now apply to
> the `W` now list and other pickers.

- **Execution actions**: `x` starts an open work session or finishes it, `X`
  defers and `C` cancels; `executionVersion` refreshes the panel history
  without reloading the graph. `gi` demotes a selected task to info behind a
  reusable asynchronous `ConfirmDialog` (with undo), `gn` opens the selected
  goal's ranked next action.
- **Ranked lists**: `W` now and AI proposals (the latter removed in Stage 34)
  were real listboxes focused on open — `j`/`k` (or arrows) move, `g`/`G`
  jump, `Enter` picks/applies, `Esc` closes. AI proposals required `Enter`
  for details and a second `Enter` to apply, so a read-only preview always
  preceded a write.
- **Task form**: form-normal mode (`j`/`k` rows, `h`/`l` values, `H`/`L` larger
  steps, `Ctrl+Enter` save, local `gi` confirmation), masked due input
  (`YYYY-MM-DDTHH:MM`) with `t`/`T`/`w`/`c` quick actions. Native fields remain
  tabbable/clickable as an accessibility fallback.
- **Lightbox**: `h`/`j`/`k`/`l` pan the image, `+`/`-` zoom and `0` resets.
- **Help/palette**: every new key is discoverable in the cheatsheet and the
  command registry.
- **Tests**: new acceptance coverage for the now list, task form keys, masked
  due, `gi` + undo, `x/X/C` lifecycle and the two-Enter AI flow; Vitest engine
  and registry tests. Full acceptance **119**, Vitest **142**.
- **Verified**: `make acceptance` 119/119, `tsc`, Vitest 142, Go
  tests/vet/gofmt.

## Stage 31 — Portable export/import ✅ (done)

- **Markdown archive**: `GET /api/v1/admin/export?format=markdown` streams a
  zip with `manifest.json`, one raw `notes/*.md` body per note,
  `blobs/<sha256>` for every referenced attachment and a `README.txt`. Note
  titles appear in filenames; bodies round-trip byte-for-byte.
- **JSON graph**: `?format=json` returns one indented document with notes
  (including tombstones), relations, attachment metadata/links and canvas
  positions, but no blob bytes (`blobs_included: false`).
- **Import**: `POST /api/v1/admin/import?mode=merge|overwrite` auto-detects zip
  vs JSON. Merge keeps existing ids/positions and adds missing state; overwrite
  replaces notes and positions. Attachments are immutable by id.
- **Validation before writes**: format/version, duplicate ids, note/attachment
  validation, relation endpoints, DAG cycles, demote guards, canvas endpoints
  and blob checksums are all checked first. Failures map to `invalid_import`
  (400) or `import_conflict` (409); blobs are written first, so a later failure
  leaves only GC-able orphans.
- **Faithful state**: soft-deleted notes and attachment metadata survive;
  execution history and task occurrences are explicitly out of scope (use the
  Stage 28 database backup).
- **UI**: toolbar **Export** menu (Markdown/JSON) and **Import** dialog with
  file picker, mode radio and a conflict report; palette entries for both.
- **Tests**: application roundtrips (JSON metadata-only, Markdown full copy,
  merge idempotence, overwrite, cycle rejection before any write, bad checksum),
  HTTP handler tests, and a Playwright export/import flow. Full acceptance
  **121**, Vitest **142**.
- **Verified**: `make acceptance` 121/121, `tsc`, Vitest 142, Go
  tests/vet/gofmt. Released as `v0.7.0`; the release workflow published and
  smoke-tested all six platform binaries.

## Stage 32 — Rich attachments: links, maps, drawings ✅ (done)

- **Typed aggregate**: `Attachment.Kind` is `file`, `link` or `drawing`.
  File/drawing rows keep the content-addressed blob invariant; links carry
  URL/provider/title/description/site/geo and an optional cached preview key.
  SQLite gains one JSON `meta` column (idempotent migration); the store
  conformance suite covers link/drawing roundtrips and `UpdateAttachment`.
- **Web links**: `POST /api/v1/notes/{id}/links` classifies YouTube, Google
  Maps and generic pages. `LINK_PREVIEW=on|off|stub` selects the fetcher;
  OpenGraph title/description/image is cached, preview failures never block
  creation, and `cloud-forbidden` notes never trigger a fetch. `POST
  /attachments/{id}/refresh` re-fetches metadata; `GET .../preview` serves the
  cached raster image.
- **Privacy/security**: the fetcher is SSRF-safe (private/loopback targets,
  redirect + size limits, no script execution), preview MIME is restricted to
  raster images, titles render as text, and active content downloads instead
  of executing in the app origin. No YouTube/OSM iframe loads until the user
  clicks Play/Show map.
- **Maps**: coordinates are parsed locally from Google/OSM URL shapes, so they
  survive preview failures and offline/cloud-forbidden notes. The card shows
  coordinates, a click-to-load OSM embed and a Google Maps link.
- **Drawings**: `POST /notes/{id}/drawings` and `PUT /attachments/{id}/drawing`
  store a rendered PNG + editable strokes JSON (pen/marker/eraser, colors,
  sizes, undo/redo, clear). `GET .../source` reopens the strokes; the PNG is
  the canvas/panel preview.
- **Client**: link cards in the panel with Play/Show map/Open/Refresh, canvas
  nodes with preview thumbnails or provider glyphs, Add link / Draw buttons,
  and a Keep-style drawing dialog.
- **Tests**: domain kind validation + GC keys, storage roundtrips, previewer
  parser/SSRF tests with a local server, application create/refresh/drawing
  tests, HTTP handler tests, and a Playwright rich-attachments spec.
  Acceptance **125**, Vitest **146**.
- **Verified**: `make acceptance` 125/125, `tsc`, Vitest 146, Go
  tests/vet/gofmt.

### Stage 32.1 — Manual-testing fixes ✅ (done)

- **Create placement**: new child/sibling/root notes are placed with the pure
  `placeNear` helper next to their anchor (parent/selection/visible centre),
  persisted through `PUT /canvas/nodes`, selected and centred. Previously an
  unpositioned note fell into the world-origin spiral.
- **Attachment delete**: panel Delete + `dd` on a file node, soft delete with
  `u` restore (`POST /attachments/{id}/restore`); shared files warn that they
  disappear everywhere, reused copies still use Unlink. Note/subtree deletion
  keeps the old rule: it never deletes shared media.
- **Local run**: `make run` installs client deps on first use and forwards
  `ARGS` (`make run ARGS=--no-open`).
- **Verified**: acceptance 125/125, Vitest 146, Go tests/vet/gofmt.

## Stage 33 — MCP server (OpenCode) ✅ (done)

- **Application boundary**: `application.AgentService` wraps the existing
  services with the AI privacy tier (`PrivacyScope.AllowsAI`). Default
  `MCP_TIER=cloud` exposes public notes only; `local-ai` requires explicit
  `MCP_TIER=local`; `cloud-forbidden` and soft-deleted notes never appear.
  Writes to hidden notes look like `not_found`; new notes default to `public`.
- **Read tools**: search, list, get (note + visible relations + attachment
  metadata), now, goal next, positions, executions, instances, attachments.
- **Write tools**: create/update/append/delete/restore notes, type conversion,
  promote/demote, replace/merge task attributes, relations, `move_note` with
  DAG validation, canvas `set_position(s)`, execution sessions, task occurrence
  actions, link attachments and link/delete/restore. Admin/GC/backup/export,
  raw blob access and interactive drawings remain outside MCP.
- **Transport/security**: MCP Streamable HTTP at `/mcp` using the official Go
  SDK; loopback-only with no token by default, optional `MCP_TOKEN` bearer
  header, non-loopback `ADDR` requires the token, `MCP_DISABLED` and
  `MCP_WRITE=false` switches. JSON-RPC/tool errors become MCP tool errors.
- **OpenCode**: repo-level `opencode.jsonc` configures the remote server with
  `oauth: false` and the env-substituted bearer header; manual binary smoke
  verified initialize/tools and `opencode mcp list` discovery.
- **Tests**: AgentService privacy/read/write/move/cycle/attachment tests, MCP
  SDK client tool calls + auth tests, HTTP route mount test. Acceptance **125**,
  Vitest **146**, Go tests include `internal/delivery/mcp`.
- **Verified**: `make acceptance` 125/125, `tsc`, Vitest 146, Go
  tests/vet/gofmt, `make run` + `POST /mcp` initialize smoke.

### Stage 33.1 — Live graph sync (SSE) ✅ (done)

- **Change hub**: `application.ChangeHub` + `notifyingStore` wrapper publish a
  coalesced `graph.changed` signal after every successful mutation (notes,
  relations, attachments, canvas positions, instances, executions). Reads never
  publish; backup delegation is preserved.
- **SSE endpoint**: `GET /api/v1/events` streams `retry: 1500`, `: connected`,
  `event: graph.changed`, 15 s heartbeats and exits cleanly on hub shutdown
  (`srv.RegisterOnShutdown`). Works for HTTP, MCP and background writes alike.
- **Client**: one `EventSource` per tab; 150 ms debounce; silent
  `refreshSnapshot` (no loading bar) that merges local/stored positions; selection
  and multi-selection pruned when nodes disappear externally (panel closes);
  open forms keep their drafts (TaskDialog resets only on open/note change);
  `TaskRuntime` refreshes when snapshots change; reconnects resync on `onopen`;
  returning to the tab triggers a refresh; 2 s fallback poll while offline.
- **Indicator**: status bar shows `● live`, `◐ syncing` or `○ offline`.
- **Tests**: hub coalescing/close, notifying-store write-only publishing +
  backup fallback, SSE stream test, MCP write publishes signal, and a Playwright
  live-sync spec (external edit without reload, external delete clears
  selection, open task form keeps unsaved input). Acceptance **127**, Vitest
  **146**.
- **Verified**: `make acceptance` 127/127, `tsc`, Vitest 146, Go
  tests/vet/gofmt.

## Stage 34 — Remove legacy AI + embedded OpenCode chat ✅ (done)

- **Removed legacy proposals**: deleted `AIDialog`, `/api/v1/ai/*`,
  `ProposalService`, `internal/ai`, proposal domain/tests, AI env vars, AI
  command/shortcut and screenshot. Kept `AITier`/`PrivacyScope.AllowsAI` for
  MCP privacy.
- **OpenCode bridge**: `internal/opencode` starts a managed
  `opencode serve` child on loopback in a dedicated chat workspace
  (`CHAT_DIR`, default `<DB dir>/.workoverlord-chat`), generates
  `.opencode/opencode.jsonc` with the WorkOverlord MCP server, a `workoverlord`
  primary agent and workspace-scoped permissions (MCP + websearch/webfetch
  allowed; read/edit/glob/grep/shell limited to workspace; external directories
  denied; `.env*` denied; shell remains host-authority with the documented
  OpenCode caveat).
- **One session per workspace**: stored session id is reused; existing sessions
  for the directory are adopted and switched to the `workoverlord` agent; a new
  session is created only when none exists. Chat is clearly disabled when
  `opencode` is missing from PATH. *(Stage 44 later expanded this to multiple
  workspace sessions managed from the session selector.)*
- **Chat API/UI**: `/api/v1/chat/{status,bootstrap,messages,stop,model,permissions}`
  proxy OpenCode session/message/event/model/permission APIs. The React
  right-side `ChatPanel` loads history, switches models, streams replies with
  tool cards, supports Stop and permission Allow/Reject. Live graph sync keeps
  the map current while the agent uses MCP tools.
- **Shutdown**: the managed child is stopped before `http.Server.Shutdown` so
  its MCP connection cannot delay shutdown.
- **Tests**: OpenCode manager fake-server tests (session reuse, models,
  messages, prompt stream, permissions), ChatService/HTTP handler tests and a
  Playwright chat spec (unavailable state, model picker, streaming tool cards).
  Acceptance **124**, Vitest **146**; legacy AI tests removed.
- **Verified**: Go tests/vet/gofmt, `tsc`, Vitest 146, `make acceptance`
  124/124, plus real OpenCode smoke: bootstrap/model list and a streamed MCP
  tool call (`workoverlord_search_notes`).

### Stage 34.1 — Chat context: map point + notes/IDs ✅ (done)

- **Ctrl/Cmd + click map**: CanvasView captures world coordinates before
  selection/drag logic, always opens the chat and stores exactly one map point
  (a later Ctrl+click replaces it); the map's own selection/drag behavior is
  unchanged.
- **Context chips**: composer shows `📍 Map point (x, y)` and `Note: title`
  chips with remove buttons; **Attach selection** adds selected note nodes
  (including `V` subtree), **Add IDs…** accepts comma/space/newline-separated
  ids, deduped.
- **Prompt context**: `/api/v1/chat/messages` accepts `context.map_point` and
  `context.note_ids`; `ChatService.ComposePrompt` validates finite coordinates,
  resolves note ids and formats a server-authored context block
  (`id/title/type`) before the user message, so the agent fetches details via
  MCP `get_note`.
- **Privacy**: note ids are pruned with `AllowsAI` on the same tier as MCP
  (default public); private/unknown notes are silently omitted. Chips clear
  after Send.
- **Tests**: ComposePrompt context/privacy/NaN + HTTP context test + Playwright
  Ctrl+click/one-point/chips/payload test. Acceptance **125**, Vitest **146**.
- **Verified**: `make acceptance` 125/125, `tsc`, Vitest 146, Go
  tests/vet/gofmt.

## Stage 35 — Detail pseudo-children replace the side panel ✅ (done)

- **Pure projection**: `client/src/details/tree.ts` builds a deterministic
  two-level virtual tree (`sections` -> individual state/relation/attachment/
  action children) from the selected note or attachment; IDs are stable and
  never enter `GraphIndex`, snapshots, API/MCP or canvas persistence.
- **Deterministic layout**: `client/src/details/layout.ts` places sections and
  items in two balanced columns around the selected world position. No
  collision solver and no auto-fit: pseudo-children may overlap real nodes and
  extend past the viewport — the map pans/zooms like usual.
- **Virtual rendering**: `DetailChildren` draws dashed magenta connectors
  (SVG) and renders opaque DOM/MUI cards anchored in world coordinates, scaled
  and translated with the viewport. Wheel zoom and dragging non-interactive
  card backgrounds pan the map even when cards cover the screen; buttons,
  chips, pickers and existing dialogs keep full parity with the old panel.
- **Accent**: dedicated `#ff79c6` magenta + `1.5px dashed` border + `STATE`
  section headers distinguish pseudo-children from note types/relation colors;
  leaf cards use a slightly darker tinted fill.
- **Behaviour**: only `Space` or double-click toggles details (single click
  selects); `Esc` closes details first; search confirm/pick-now/link/drawing
  flows still open them; opening chat hides them. `NodeDrawer` and all detail
  right-inset centring were removed (chat keeps its inset).
- **Tests**: 8 Vitest tests for tree construction/layout; 3 Playwright tests
  for toggle semantics, nested tree/accent/no-persistence and wheel/pan over
  cards; existing acceptance selectors migrated from `node-panel` to
  `detail-children`. Acceptance **128**, Vitest **154**, 19 specs.
- **Verified**: `make acceptance` 128/128, `tsc`, Vitest 154, Go
  tests/vet/gofmt; screenshots regenerated.

## Stage 36 — Copy body text (plain text) ✅ (done)

- **Plain-text projection**: `renderMarkdownText` in `src/markdown/markdown.ts`
  strips the supported Markdown syntax (headings, emphasis, inline code, links,
  list bullets/numbering, blockquotes, fenced code) into readable plain text;
  raw Markdown stays available in the body editor (`e`).
- **Copy actions**: `CopyBodyButton` uses `copyText` (`navigator.clipboard`
  with a hidden-textarea `execCommand` fallback) and shows a transient
  `Copied` label. Added to the Body pseudo-child (`copy-body-detail`) and
  `MarkdownPreviewDialog` (`copy-body-preview`); empty bodies disable it.
- **Partial copy**: Preview dialog content is explicitly selectable
  (`preview-body`), so mouse/keyboard selection + `Ctrl/Cmd+C` copies plain
  text; the editor remains selectable for raw Markdown.
- **Shortcut/palette**: `Ctrl/Cmd+y` maps to `copy-body` in the Vim engine and
  hook, copies the selected note's plain-text body, shows a `Body copied as
  plain text` Snackbar, and reports an error for empty bodies; `:` palette
  lists **Copy body text** with `Ctrl+y` (requires a note selection).
- **Tests**: Vitest plain-text projection + `ctrl-y` engine + registry context
  (157 total); Playwright `copy-body` spec with clipboard permissions (detail
  and preview buttons, partial selection + Ctrl+C, Ctrl+Y notice, empty-body
  guard). Acceptance **131**, 20 specs.
- **Verified**: `make acceptance` 131/131, `tsc`, Vitest 157, Go
  tests/vet/gofmt; screenshots regenerated (Body child shows Copy text).

## Stage 37 — Wider free-standing Body wing + keep focus when adding attachments ✅ (done)

- **Body width**: Body detail leaf changes from 300 to **600 world px** (2×),
  rendered as a vertical wing: `STATE · BODY` section stacked above the Body
  card.
- **Obstacle-aware placement**: `layoutDetailTree` accepts real map obstacles
  (`buildDetailObstacles` from snapshot positions + conservative node boxes),
  measured sizes and root size. The Body wing computes free horizontal edges
  on both sides of the root across its vertical band (real nodes, other pseudo
  cards, 24 px margin) and picks the nearer clear side; if both sides are
  blocked it pushes beyond the blocker. Deterministic, no collision solver for
  compact cards, map still pans/zooms.
- **Measured height**: `DetailChildren` observes the rendered Body card with
  `ResizeObserver` and feeds its actual height into layout so the collision
  band covers the whole rendered card.
- **Attachment focus**: `uploadFiles` (Attach file/paste/drop), `LinkDialog`
  onAdded (Add link) and `DrawingDialog` onSaved (Draw/edit) only reload the
  snapshot; they no longer select the new attachment or reopen details.
  Current note selection/details stay in place and update with the new child.
- **Tests**: 4 new layout Vitest cases (body width 600 + stacking, clear-side
  move, both-sides push, measured size override; 161 Vitest total); Playwright
  detail-children body width/no-overlap test + updated files/rich-attachments
  focus expectations. Acceptance **132**, 20 specs.
- **Verified**: `make acceptance` 132/132, `tsc`, Vitest 161, Go
  tests/vet/gofmt; screenshots regenerated.

## Stage 38 — Measured all-card layout on four sides ✅ (done)

- **Measure every pseudo card**: `DetailChildren` observes every
  `[data-detail-node]` card with `ResizeObserver` and feeds actual `w/h` into
  `layoutDetailTree` (Body was no longer the only measured box). Tall link
  `PREVIEW` cards with image/title/description/URL/Play-Open-Refresh buttons
  reserve their real height, so `USED BY (n)`, metadata and action cards shift
  instead of overlapping buttons.
- **No pseudo-card overlap**: section + items form a measured group; items
  stack/row-wrap (720 px max row width on top/bottom); groups are placed on a
  free axis interval against root + already placed virtual cards. Compact
  cards may overlap real nodes (map pans/zooms), but not each other; the Body
  wing also clears real nodes.
- **Four sides**: `right`, `left`, `bottom`, `top` around the focused node.
  Horizontal sides stack sections vertically; vertical sides wrap items in
  rows along x with sections closest to root. Deterministic greedy side
  choice: lowest axis shift from root, priority right → left → bottom → top,
  so the first four sections fill all four sides.
- **Body wing**: evaluates all four clear edges (obstacles + other virtual
  cards, 24 px margin), picks nearest free side; on top the `STATE · BODY`
  section is nearest root with the body card outward.
- **Tests**: layout Vitest (6 cases: 4 sides + no overlaps, deterministic
  boxes, Body width/wing clear, top/bottom fallback, all-side obstacles,
  measured 420 px link preview); Playwright focused YouTube preview with long
  title asserting zero card overlaps + Play iframe. Acceptance **133**,
  20 specs; Vitest **161**.
- **Verified**: `make acceptance` 133/133, `tsc`, Vitest 161, Go
  tests/vet/gofmt; screenshots regenerated.

## Stage 39 — Fix YouTube embed Error 153 ✅ (done)

- **Cause**: the YouTube preview iframe used `referrerPolicy="no-referrer"`,
  so the browser sent no `Referer`; YouTube's player now returns
  **Error 153 — Video player configuration error** for embed requests without
  a referrer.
- **Fix**: video iframe uses `referrerPolicy="strict-origin-when-cross-origin"`;
  the browser sends only the app origin (`http://127.0.0.1:<port>/`), never
  path/query or note state. `youtube-nocookie.com` URL and lazy Play click
  remain unchanged. OpenStreetMap iframe keeps `no-referrer`.
- **Regression test**: Playwright `rich-attachments` intercepts the
  `youtube-nocookie.com/**` embed request, fulfills a local stub and asserts
  the iframe attribute plus captured `Referer` (non-empty, origin-only, path
  `/`, no query).
- **Verified**: `make acceptance` 133/133 (20 specs), `tsc`, Vitest 161, Go
  tests/vet/gofmt.

## Stage 40 — Trash + automatic rolling backups ✅ (done)

- **Trash read projection**: `GET /api/v1/trash` (`GraphService.Trash`) lists
  only soft-deleted notes + attachments, newest deletion first; attachments
  embed owner title/deleted marker; restoring reuses existing `/restore`
  endpoints so stable IDs, relations and bytes survive. Notes stay soft-only
  (no hard delete).
- **Trash UI**: `TrashDialog` opened by `T` or `:` → **Open trash**, with
  Notes/Attachments tabs, counts, empty states, Restore buttons, owner/kind
  metadata, a **Purge expired attachments** GC action with report, and Escape
  closing even after the focused restore row disappears.
- **Automatic rolling backups**: `BackupService` configured with
  `BACKUP_DIR` (default `<DB dir>/backups`), `BACKUP_INTERVAL_HOURS` (default
  24; `0` disables) and `BACKUP_KEEP` (default 14; `0` keeps all). Start
  creates an archive immediately when due, writes via temp file + atomic
  rename, prunes old `workoverlord-backup-*.tar.gz`, and stops/waits cleanly
  before store close. Existing archives are scanned on config/restart.
- **Status API/UI**: `GET /api/v1/admin/backup/status` reports enabled,
  directory, interval/keep, last/next timestamps, file/size and last error;
  the Backup toolbar tooltip includes automatic-backup status.
- **Tests**: config defaults/zero/invalid; Go trash + HTTP restore/owner;
  Go archive/status/scheduler immediate run/prune/keep=0/snapshot-less error;
  HTTP status enabled/disabled; Playwright `trash-backup` spec (T + palette,
  restore note/relations, attachment bytes/owner, empty states, GC report,
  Backup tooltip). Acceptance **138**, 21 specs; Vitest **162**.
- **Verified**: `make acceptance` 138/138, `tsc`, Vitest 162, Go
  tests/vet/gofmt.

## Stage 41 — Inline PDF + audio preview ✅ (done)

- **Lightbox media matrix**: `application/pdf` renders in a full-size
  `<iframe data-testid="pdf-preview">` (browser PDF viewer, served inline from
  the Range-capable content endpoint); `audio/*` renders native
  `<audio controls>` (no autoplay dependency); existing image zoom/pan, video
  and generic **Open file** fallback remain unchanged.
- **Selected file action**: non-link attachment detail trees expose
  **Preview** (`preview-attachment`), wired to the existing Lightbox; link
  cards keep their Open/Play/Refresh controls.
- **Server compatibility**: confirmed inline `Content-Disposition` absence and
  correct `Content-Type` for PDF/audio in Go HTTP tests; HTML/SVG/XML stay
  download-only.
- **Tests**: Go `TestAttachmentContentInlinePDFAndAudio`; Playwright files spec
  verifies audio controls/src, PDF iframe/src, Escape close, and selected-file
  Preview action. Acceptance **139**, 21 specs; Vitest **162**.
- **Verified**: `make acceptance` 139/139, `tsc`, Vitest 162, Go
  tests/vet/gofmt.

## Stage 42 — Backup management UI + archive verification ✅ (done)

- **Application APIs**: `BackupService.ListBackups`, `BackupFilePath` (safe
  basename validation against traversal), `DeleteBackup` (removes + rescans
  status), `VerifyBackup` (`BackupVerification`: gzip/tar framing, manifest
  format/blob_count, SQLite header, each blob SHA-256 vs its key, gzip
  trailer; corrupt bodies return a report with `valid=false`).
- **HTTP**: `GET/POST /api/v1/admin/backups`,
  `GET/DELETE /api/v1/admin/backups/{name}`,
  `POST /api/v1/admin/backups/{name}/verify`; 404 for missing/invalid names.
- **UI**: toolbar folder icon (`backups`) + `:` → **Manage backups** opens
  `BackupManagerDialog`: automatic-backup status, archive list (name/size/
  time), **Create backup now**, **Verify** with per-archive result alert,
  **Download**, confirmed **Delete**, empty state, and an explicit note that
  DB restore stays offline. Toolbar status/tooltip refreshes after changes.
- **Tests**: Go list/verify/delete/path-traversal plus crafted tampered-blob
  checksum test; HTTP create/list/verify/download/delete flow; Playwright
  backup.spec exercise create → verify → download → delete. Acceptance
  **140**, 21 specs; Vitest **162**.
- **Verified**: `make acceptance` 140/140, `tsc`, Vitest 162, Go
  tests/vet/gofmt.

## Stage 43 — Search filters and query operators ✅ (done)

- **Domain parser**: `ParseSearchQueryWithFilters` parses inline whitespace
  operators `type:task,goal`, `tag:release` (repeatable; ALL tags required),
  `status:in_progress`, `privacy:local-ai`; comma lists, dedupe, explicit API
  filter merge, filters-only queries allowed; unknown operators/invalid
  values return clear `ErrInvalid*` sentinels. Legacy `ParseSearchQuery`
  signature kept.
- **Store/API/service**: `SearchQuery` gains `Tags`/`Statuses`/`Privacies`
  (+ `RequiredTags`), memory + SQLite recall apply AND tags/OR statuses/OR
  privacies and support empty terms for filter-only recall; `RankSearchResults`
  returns filter-only candidates deterministically. HTTP `/api/v1/search`
  accepts repeated `tag/type/status/privacy` params; storetest conformance
  covers status/privacy/multi-tag/filter-only.
- **Client UI**: pure `src/search/query.ts` mirrors operators; search overlay
  filters locally with metadata (note type/status/privacy, attachment privacy,
  body keywords), shows removable filter chips, the five most recent searches
  (localStorage), operator hint and clear invalid-query errors; ListPicker
  supports controlled query/custom filter/aboveInput while preserving the
  keyboard contract for palette/other pickers.
- **Tests**: domain operator/error/ranking tests; HTTP inline + explicit
  filter tests; storetest conformance; Vitest query/filter/remove tests (166
  total); Playwright operator/chips/recent/error tests. Acceptance **142**,
  21 specs.
- **Verified**: `make acceptance` 142/142, `tsc`, Vitest 166, Go
  tests/vet/gofmt.

## Stage 44 — OpenCode chat: sessions and UX ✅ (done)

- **Backend**: `ChatBackend` gains `Sessions(ctx)`, `NewSession(ctx,title)` and
  `SelectSession(ctx,id)`; OpenCode Manager lists workspace sessions newest
  first (excludes other directories), creates a fresh session and persists the
  active id, selects existing workspace sessions (adopting the workoverlord
  agent, rejecting foreign ids); `ChatSession` carries created/updated times.
  `ChatService`/HTTP add `GET /api/v1/chat/sessions`,
  `POST /api/v1/chat/sessions` and `POST /api/v1/chat/sessions/{id}/select`;
  bootstrap returns a non-nil `sessions` list.
- **Client ChatPanel**: Session selector + **New chat** button; switching
  reloads that session's history; approximate stats chip (`N msgs · ~N tok`
  from loaded text chars/4, honest tooltip); **Retry** resends the last user
  message; permission alert adds **Always** along with Allow/Reject and
  survives stream completion; existing model picker/context chips/streaming
  preserved.
- **Tests**: Manager sessions test (workspace scoping, create, active file,
  select, missing/foreign rejection); service/HTTP tests; Playwright chat spec
  adds session switch/new-chat/stats and retry/permission-Always tests.
  Acceptance **144**, 21 specs; Vitest **166**.
- **Verified**: `make acceptance` 144/144, `tsc`, Vitest 166, Go
  tests/vet/gofmt.

## Stage 45 — Large-map canvas performance ✅ (done)

- **Pure renderer controls** (`client/src/canvas/renderer.ts`):
  `visibleWorldBounds(viewport, width, height, margin)` converts the viewport
  to a world-space rectangle (margin in screen pixels scales with zoom);
  `renderLod(zoom)` progressively hides note markdown body below 35% zoom
  and type/tags footer below 30%, keeping titles and stable card geometry.
- **Culling + cache**: `drawGraph` computes exact rects for hit-testing (all
  nodes returned as before) but broad-phase culls nodes/edges before drawing;
  only cards near the viewport compute markdown layout, cached across frames
  by node key + body (bounded); offscreen bodies are never laid out.
- **Lazy thumbnails**: pure `thumbnailRequestsInBounds` selects image/link
  attachments near the viewport; `CanvasView` loads only those as the camera
  pans (cache/in-flight/failed handling unchanged), and repaints on decode.
- **Detail reachability**: opening pseudo-children (Space or double-click
  another node) centres the selected node; the files delete test previously
  left the extra Preview action row clipped above the map.
- **Tests**: Vitest renderer visibility/LOD/culling/lazy-layout/cache (5) +
  lazy thumbnail selection (1) → **172** total; unrelated files spec cleanup
  keeps preview media on its own note. Acceptance **144**, 21 specs.
- **Verified**: `make acceptance` 144/144, `tsc`, Vitest 172, Go
  tests/vet/gofmt.

## Stage 46 — Reminders and browser notifications ✅ (done)

- **Domain projection** (`internal/domain/reminder.go`): pure
  `DueReminders(snapshot, ReminderOptions{Now, Within})` returns open
  (pending/in_progress) one-off tasks and recurring templates with an active
  occurrence whose due date is overdue or within the horizon (default 24h),
  excludes done/cancelled/no-due/idle recurring and future-beyond-horizon
  tasks, sorts by due time then note id, and emits a stable `key`
  (`noteID|dueAt`), `overdue`, `minutes_until_due`, `importance`, tags and
  `blocked`. Never persisted; snapshot tags copied.
- **Application + HTTP**: `SchedulerService.Reminders(ctx, ReminderInput)`
  reuses `loadSchedulerSnapshot`; `GET /api/v1/reminders?within=<minutes>`
  returns `generated_at`, `within_minutes`, `reminders` (always `[]` when
  empty); negative/non-numeric `within` → 400 `bad_request`. No notification
  state lives server-side.
- **Client state** (`src/reminders/state.ts`): pure parse/load/save,
  prune (drop expired snoozes + stale keys), visible reminders, due-window
  selection (overdue or within 15m), one tick function that notifies once and
  marks notified only when permission is granted, snooze 15m clears notified
  so expiry re-notifies, notification copy and due-label formatting.
- **Client UI**: toolbar bell with count badge (opens `RemindersDialog`, also
  `:` → **Reminders**), permission status + **Enable notifications**, rows
  with due chip/blocked/tags/status/Focus/Snooze, empty state, and honest
  note that notifications require the app to be open. App polls every 30s,
  refreshes on snapshot etag (SSE `graph.changed`) and on open; notification
  effect skips pruning before the first server projection so localStorage
  snoozes survive reload.
- **Tests**: domain tests (filter/order/key/tags copy/defaults/empty);
  application/HTTP tests; Vitest reminder state tests (6) → **178** total;
  Playwright `reminders` spec (SSE-created due task, enable permission,
  Notification recorder, snooze survives reload, 24h horizon, Focus) →
  acceptance **146**, 22 specs.
- **Verified**: `make acceptance` 146/146, `tsc`, Vitest 178, Go
  tests/vet/gofmt.

## Stage 47 — Wiki links ✅ (done)

- **Domain** (`internal/domain/wikilink.go`): pure `ParseWikiLinks` (with
  byte spans, `[[Title]]` / `[[Title|Alias]]`, whitespace normalization,
  ignoring fenced code and inline code), `ResolveWikiTarget` (live notes only;
  exact-case priority, case-insensitive fallback, duplicate → ambiguous),
  `ResolveWikiLinks` projection (deduped/sorted, stable statuses) and
  `RewriteWikiLinks` (span replacement preserving aliases).
- **Application**: note create/update body saves auto-create live-missing
  targets as `info` notes inheriting source privacy (one per unique title;
  ambiguous/self/existing skipped; removing links never deletes notes).
  Renaming a note rewrites references resolving to it across all notes and
  self-links, preserving aliases/code, using the pre-rename snapshot so
  duplicate-title exact-case links are handled correctly. `GraphSnapshot` adds
  derived `wiki_links` (non-nil; ETag includes count).
- **Client markdown/UI**: `MdRun`/parser/renderer/plain-text support wiki
  links; `MarkdownBody` renders anchor classes (`resolved` / `missing` /
  `ambiguous`) and delegates clicks only on note-body surfaces (detail Body and
  Preview; map text stays non-clickable). App resolver navigates resolved
  targets and opens `WikiLinkPickerDialog` for ambiguous candidates. Detail
  tree adds optional LINKS section with outgoing links + incoming backlinks
  and focus/open actions.
- **Editor**: CodeMirror `[[` autocomplete from live note titles with pure
  completion helpers, plus **Insert link** picker inserting `[[Title]]` at the
  cursor.
- **Tests**: Go domain parser/resolver/rewrite, application auto-create/
  privacy/ambiguous/soft-delete/rename (aliases, self, case, duplicates),
  HTTP snapshot/rename; Vitest resolve/completion/markdown/tree/wiki state
  → **189** total; Playwright `wiki-links` spec (3 tests) → acceptance
  **149**, 23 specs.
- **Verified**: `make acceptance` 149/149, `tsc`, Vitest 189, Go
  tests/vet/gofmt.

## Stage 47.1 — Wiki-link mention edges on the canvas ✅ (done)

- **Derived edge adapter** (`client/src/canvas/wikiEdges.ts`): pure
  `wikiCanvasEdges(index)` maps `GraphIndex.wikiLinks` to directed canvas
  edges (`kind: "wiki_link"`) for resolved links with both notes present;
  skips self-links, missing/ambiguous/ghost targets, dedupes repeated
  source→target links, skips pairs already connected by any explicit stored
  relation (either direction), keeps mutual links as two opposite arcs and
  returns a deterministic sorted list. Never mutates `GraphIndex.edges`.
- **Renderer**: `DrawParams.wikiEdges`; draws mention edges before stored
  relations with a muted cyan/blue dashed line (`WIKI_DASH`) and a smaller
  arrow source→target, using the same viewport culling (both endpoints must
  be visible). Shared `edgeCurve` geometry keeps relation curves unchanged.
- **CanvasView**: memoised `wikiCanvasEdges(index)` passed into `drawGraph`;
  SSE snapshot updates automatically refresh lines.
- **Tests**: Vitest `wikiCanvasEdges` filtering/dedupe/relation-skip/mutual
  ordering + renderer fake-context dashed/culling test → **192** total;
  acceptance **149**, 23 specs (no new spec; existing `wiki-links` spec
  exercises the canvas with derived edges present).
- **Verified**: `make acceptance` 149/149, `tsc`, Vitest 192, Go
  tests/vet/gofmt.

## Stage 47.2 — Smoother progressive zoom LOD ✅ (done)

- **Thresholds**: `LOD_BODY_MIN_ZOOM = 0.35`, `LOD_FOOTER_MIN_ZOOM = 0.30`
  (was a single 0.50 cutoff for both). Moderate zoom keeps full cards; below
  35% body markdown drops while the compact footer remains; below 30% only
  titles remain (stable geometry, layout cache and culling unchanged).
- **Tests**: renderLod boundaries (`0.4`, `0.35`, `0.34`, `0.3`, `0.29`,
  `0.2`) and renderer progressive frame checks at `0.30` (footer visible) and
  `0.25` (title only); Vitest stays **192**, acceptance **149** / 23 specs.
- **Verified**: `make acceptance` 149/149, `tsc`, Vitest 192, Go
  tests/vet/gofmt.

## Next stage candidates (after v0.11.0 — not scheduled)

- **EPUB/e-books** — deliberately deferred; metadata/cover or a full reader is
  a separate design decision.
- **Markdown/Obsidian interop** — folder import and frontmatter (wiki links
  shipped in Stage 47).
- **Portable export completeness** — execution history, recurring task
  occurrences and a fully self-contained JSON format.
- **Background Web Push** — service worker + push service; reminders currently
  notify while the app/PWA is open.
- **OpenCode chat / MCP follow-ups** — context depth/token budgeting, model
  presets and agent workflow polish, driven by real-world use.
- **Packaging** — explicitly not a priority: the single downloaded binary with
  data in its directory is the intended workflow.
- Code signing/notarization and the Tauri desktop wrapper remain deferred.

## Cross-cutting concerns (deferred until needed)

- Graph rendering on Canvas/WebGPU in the Tauri/desktop client.
- Sync / multi-device (deliberately undecided).
- Storage evolution (Postgres, document, graph) — only through ports.

## Principles

1. Domain model and business rules first; storage/UI/sync last.
2. Red phase first for every feature.
3. Agents (MCP / OpenCode chat) are assistants, not the domain.
4. Same binary runs locally, in Docker, on a VPS, later in the cloud.
