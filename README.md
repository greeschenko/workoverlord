# WorkOverlord

> **"What should I do now?"** — a personal knowledge + task system where everything is a note, and a task is just a note you've decided to act on.

## Concept

```
            EVERYTHING IS A NOTE  (knowledge)
            ├─ informational note   → idea, reference, captured thought
            ├─ goal note            → outcome grouping actionable descendants
            ├─ plan note            → groups tasks toward a goal
            └─ task note            → a note marked ACTIONABLE
                  └─ relations      → part_of · depends_on · related_to · derived_from
```

- **Notes are the universal block.** Pure information has no task baggage.
- **Promote / demote** turns an info note into a task note (gains status, importance, effort, due date) and back — blocked while the note has children or dependents.
- **Obsidian-style graph.** Any note links to any note; `part_of` is a DAG (multiple parents allowed). `depends_on` is acyclic; its inverse **`blocks` is derived, never stored**. Backlinks are first-class.
- **Mind-map-first.** The API is built around neighborhood graph queries (roots, expand-at-depth, children, parents, backlinks). Today the bundled web UI renders the graph with Canvas 2D; the API is client-agnostic, so future desktop/mobile clients need no domain changes.

## Screenshots

<p align="center">
  <img src="docs/screenshots/demo.gif" width="920" alt="WorkOverlord demo: mind map with detail pseudo-children, search, command palette, properties and the markdown body editor">
</p>
<p align="center"><em>Demo data: overview → what now → search → command palette → properties → body editor.</em></p>

<details>
<summary>Static screenshots</summary>

| Overview | What should I do now? |
|:--:|:--:|
| <img src="docs/screenshots/overview.png" width="620" alt="Mind map with a task selected and its magenta detail pseudo-children showing state, relations, attachments and a work session"> | <img src="docs/screenshots/now.png" width="620" alt="Scheduler overlay ranking actionable tasks with reasons and scores"> |
| **Search** | **Command palette** |
| <img src="docs/screenshots/search.png" width="620" alt="Search overlay listing notes by title, type and tags"> | <img src="docs/screenshots/palette.png" width="620" alt="Command palette filtered to creation commands with their Vim shortcuts"> |
| **Properties** | **Body editor** |
| <img src="docs/screenshots/properties.png" width="620" alt="Properties dialog for changing note type and privacy scope"> | <img src="docs/screenshots/editor.png" width="620" alt="CodeMirror markdown body editor with vim status line"> |

</details>

These are generated from a throwaway demo database by `make screenshots`
(`client/screenshots/`), so there is no personal data and the tour is
reproducible.

## Run from source

One binary — the compiled client is embedded:

```sh
make build                  # builds the SPA, embeds it, compiles ./bin/workoverlord
./bin/workoverlord          # serves the app and opens your browser
./bin/workoverlord --no-open  # headless / server use
```

Or during development: `make run` (installs client deps on first use, builds +
starts, opens the browser). `make run ARGS=--no-open` skips the browser.
`http://127.0.0.1:8080` serves both the API and the UI. Launching a second
copy detects the running instance and simply opens the browser again. Stopping
the server (Ctrl+C) leaves the browser window open; only `--no-open` skips the
launch entirely.

Docker:

```sh
make docker && make docker-run
```

VPS / systemd — the same binary, configured by env vars:

```
ADDR=127.0.0.1:8080                   # use 0.0.0.0:8080 on a VPS/container
DB_PATH=/path/to/workoverlord.db      # or :memory: for a transient DB
BLOB_DIR=/path/to/blobs               # attachment bytes (content-addressed)
MAX_UPLOAD_BYTES=536870912            # per-file cap in bytes (default 512 MiB)
ATTACHMENT_PURGE_GRACE_DAYS=30        # delete-to-GC window; 0 = orphan-only mode
LINK_PREVIEW=on                       # on | off | stub
MCP_TOKEN=                            # optional bearer for /mcp; empty = loopback-only
MCP_TIER=cloud                        # cloud = public notes only | local = also local-ai
MCP_WRITE=true                        # false disables MCP write tools
MCP_DISABLED=false                    # true turns /mcp off
OPENCODE_BIN=                         # opencode CLI path; empty = discover in PATH
CHAT_DIR=                             # chat workspace (default: <DB dir>/.workoverlord-chat)
CHAT_DISABLED=false                   # true disables the embedded chat
BACKUP_DIR=                           # rolling backups (default: <DB dir>/backups)
BACKUP_INTERVAL_HOURS=24              # automatic backup interval; 0 disables the scheduler
BACKUP_KEEP=14                        # newest archives to retain; 0 keeps all
```

## Install a release

Download the binary for your OS/architecture from
[GitHub Releases](https://github.com/greeschenko/workoverlord/releases):

| Platform | Asset |
|---|---|
| Linux x86-64 / ARM64 | `workoverlord-vX.Y.Z-linux-amd64` / `-arm64` |
| macOS Intel / Apple Silicon | `workoverlord-vX.Y.Z-darwin-amd64` / `-arm64` |
| Windows x86-64 / ARM64 | `workoverlord-vX.Y.Z-windows-amd64.exe` / `-arm64.exe` |

Every release ships a `SHA256SUMS` file. Verify the downloaded asset, then
run it:

```sh
# Linux
sha256sum --check SHA256SUMS --ignore-missing
# macOS — compare with the matching line in SHA256SUMS
shasum -a 256 workoverlord-vX.Y.Z-darwin-arm64
# Windows (PowerShell)
# Get-FileHash .\workoverlord-vX.Y.Z-windows-amd64.exe -Algorithm SHA256

chmod +x workoverlord-v*-linux-amd64
./workoverlord-v*-linux-amd64          # opens http://127.0.0.1:8080
./workoverlord-v*-linux-amd64 --version
```

The first run creates `workoverlord.db` and `blobs/` **in the directory you
launch it from**; override with `DB_PATH`/`BLOB_DIR`. The binaries are not
code-signed yet, so macOS Gatekeeper may require
`xattr -d com.apple.quarantine <binary>` and Windows SmartScreen may ask for
confirmation.

## Backup & restore

Download a backup from the toolbar **Backup** button, with `B`, or directly:

```sh
curl -OJ http://127.0.0.1:8080/api/v1/admin/backup
```

The `.tar.gz` contains a **consistent SQLite snapshot** (`VACUUM INTO`, WAL-safe),
every content-addressed blob and a `manifest.json`:

```
workoverlord.db
blobs/<sha256>
manifest.json
```

To restore, stop the server first and extract into a clean data directory:

```sh
mkdir -p ~/workoverlord-restore
tar -xzf workoverlord-backup-*.tar.gz -C ~/workoverlord-restore
DB_PATH=~/workoverlord-restore/workoverlord.db \
BLOB_DIR=~/workoverlord-restore/blobs \
./workoverlord --no-open
```

Keep the previous data directory until the restored instance is verified. The
backup endpoint has no authentication (the app binds to localhost by default);
if you expose `ADDR=0.0.0.0:8080`, put a reverse proxy with auth in front.

**Automatic rolling backups:** when `BACKUP_INTERVAL_HOURS > 0` (default 24),
the server writes the same archive to `BACKUP_DIR` (default `<DB dir>/backups`)
as `workoverlord-backup-YYYYMMDD-HHMMSS.tar.gz` on startup when due and then
on schedule; the temp file is renamed atomically and the newest `BACKUP_KEEP`
archives are kept (`0` keeps all). The Backup toolbar tooltip shows the
automatic-backup status, also available at
`GET /api/v1/admin/backup/status`. Graceful shutdown stops and waits for any
in-flight archive before closing the store. Note that `BACKUP_INTERVAL_HOURS=0`
is used by the acceptance/screenshot servers to avoid background writes.

**Backup manager:** the folder icon next to **Backup** (or `:` → **Manage
backups**) opens a dialog listing rolling archives with size/time, **Create
backup now**, **Verify** (gzip/tar framing, manifest, SQLite header and every
blob's SHA-256 against its key), **Download** and confirmed **Delete**. The
manager uses `GET/POST /api/v1/admin/backups`, `GET/DELETE
/api/v1/admin/backups/{name}` and `POST /api/v1/admin/backups/{name}/verify`;
names are validated to stay inside `BACKUP_DIR`. Restoring a backup remains a
documented offline operation (swapping a live SQLite database under a running
server is deliberately not attempted).

**Reminders:** the bell icon in the toolbar (or `:` → **Reminders**) opens the
reminder center listing open task occurrences that are overdue or due within
the next 24 hours (recurring templates resolve to their active occurrence,
consistent with `/now`). The bell badge counts active reminders; each row has
a due chip, **Focus** (selects and centres the task) and **Snooze 15m**.
**Enable notifications** requests the browser `Notification` permission;
while the app/PWA is open, due reminders (within 15 minutes or overdue) pop up
once each. Snoozes, snooze expiry and notification dedupe keys are stored in
`localStorage`; changing a deadline creates a new key and can notify again.
Reminders refresh on the 30s timer, when the bell opens, and on SSE
`graph.changed` snapshot refreshes. True background Web Push / a service
worker is deliberately deferred (notifications require the app to be open).

**Trash:** soft-deleted notes and attachments are listed at
`GET /api/v1/trash` and in the **Trash** dialog (press `T`, or `:` →
**Open trash**). Restore uses the existing `/restore` endpoints, so relations
and stable IDs survive; **Purge expired attachments** runs the explicit GC
pass (tombstoned attachment rows past the grace period and unreferenced blobs).
Notes are never hard-deleted — deletion stays reversible by design.

## Portable export & import

A backup is a binary snapshot for restoring the same instance. A portable
export is for moving your notes into another instance or another tool:

| Format | Contents | Use |
|---|---|---|
| Markdown archive (`.zip`) | `manifest.json`, `notes/*.md` (raw bodies), `blobs/<sha256>`, `README.txt` | complete, human-readable copy |
| JSON graph (`.json`) | notes + bodies + relations + canvas + attachment metadata (no bytes) | text interchange / scripting |

Download from the toolbar **Export** menu or directly:

```sh
curl -OJ "http://127.0.0.1:8080/api/v1/admin/export?format=markdown"
curl -OJ "http://127.0.0.1:8080/api/v1/admin/export?format=json"
```

Import the same files from the toolbar **Import** dialog, or:

```sh
curl -X POST --data-binary @workoverlord-export-*.zip \
  "http://127.0.0.1:8080/api/v1/admin/import?mode=merge"
```

`mode=merge` (default) keeps existing ids and adds only what is missing; new
relations may connect imported notes to existing ones. `mode=overwrite`
replaces existing notes and canvas positions with the archive's version.
Attachment rows are immutable: an existing id is skipped even in overwrite
mode, because content-addressed bytes are shared.

Import validates the **whole bundle before writing**: unknown format/version,
missing relation or attachment endpoints, cycles, demote violations and
checksum mismatches are rejected (`400 invalid_import` / `409
import_conflict`). Blobs are written first, so a failed metadata write can only
leave harmless orphan blobs for GC. Soft-deleted notes and their tombstones are
preserved. Execution history and recurring task occurrences are not part of
the portable format — use the database backup for a byte-for-byte copy.

JSON imports restore attachment rows only when the blob already exists in the
target instance (for example, re-importing into the same instance). Any
attachment positions whose bytes are unavailable are skipped and reported in
the import result.

Export and import are unauthenticated like the rest of the local app; put a
reverse proxy with auth in front when exposing `ADDR` beyond localhost.

## Live sync

The UI no longer needs a manual `R`/reload to see external changes. Every
successful write (HTTP API, MCP tools or background work) wakes an in-process
change hub; `GET /api/v1/events` streams `event: graph.changed` over SSE and the
client refetches `/api/v1/graph` after a short 150 ms debounce. The refresh is
silent (no loading bar, no toolbar flash), preserves local drags/positions and
open forms, and clears the selection/details if the selected node was removed
externally.

The status line shows `● live` while the stream is connected, `◐ syncing`
during a refresh and `○ offline` while reconnecting; while offline a 2 s
fallback poll keeps changes flowing, and returning to the tab triggers a
resync. When the server shuts down the hub closes with it, so SSE connections
never delay Ctrl+C.

## MCP server (OpenCode)

WorkOverlord exposes its application surface as a **Model Context Protocol**
server at `/mcp` (Streamable HTTP). The repo ships `opencode.jsonc` configured
for it:

```sh
make run
opencode mcp list                     # workoverlord connected
```

- Default: loopback-only, **no token required**.
- Optional `MCP_TOKEN`: when set, `/mcp` requires
  `Authorization: Bearer <token>` (the repo config passes `{env:MCP_TOKEN}`).
- A non-loopback `ADDR` disables `/mcp` unless `MCP_TOKEN` is set.
- `MCP_DISABLED=true` turns the endpoint off.
- `MCP_TIER=cloud` (default) exposes **public notes only** — `local-ai` and
  `cloud-forbidden` never reach the agent; `MCP_TIER=local` also exposes
  `local-ai`. Soft-deleted notes are hidden.
- `MCP_WRITE=true` (default) enables write tools; set `false` for read-only.
  New notes default to `public`; writes to hidden notes are rejected as
  `not_found`.

Read tools: `search_notes`, `get_note`, `list_notes`, `now`, `goal_next`,
`list_positions`, `list_executions`, `list_instances`, `list_attachments`.

Write tools: `create_note`, `update_note`, `append_body`, `delete_note`,
`restore_note`, `convert_type`, `promote_note`, `demote_note`, `replace_task`,
`add_relation`, `remove_relation`, `move_note`, `set_position`,
`set_positions`, `start_execution`, `end_execution`, `reopen_execution`,
`materialize_instances`, `update_instance`, `complete_instance`,
`cancel_instance`, `add_link`, `refresh_link`, `link_attachment`,
`unlink_attachment`, `delete_attachment`, `restore_attachment`.

Admin/maintenance endpoints (GC, backup, export/import), raw blob downloads
and interactive drawing creation stay outside MCP. All writes go through the
same application services and domain invariants as the HTTP API; deletes are
soft and reversible.

## Acceptance tests

`make acceptance` builds the binary and runs Playwright + Chromium against it
(the embedded SPA, a throwaway database, port 8791). The suite is now **149
tests** across twenty-three specs:

| Spec | Covers |
|---|---|
| `shell` | one binary/health, SPA deep links, API 404s, immutable assets, overlay bars, `Ctrl+a` vs `a`, single-instance launch, first camera placement, `--version` |
| `search-palette` | title/tag/file search, `type:/tag:/status:/privacy:` operators with removable chips + recent searches + invalid-operator error, no matches, Esc restore, `n`/`N`, palette filtering, hidden commands, `Ctrl+P`, `Ctrl+j` navigation |
| `notes-edit` | rename (incl. empty no-op), `o`/`O`/Tab creation, delete + undo, markdown save/preview, vim `:wq`, Cancel, reload, counts, rename undo |
| `tags-properties` | tag add/suggestion/remove/Backspace/cancel, type conversion, demote guard, privacy + undo, detail-state chips |
| `relations` | all four kinds, canonical `related_to`, target pruning, unlink + undo, camera-only focus |
| `canvas-nav` | `hjkl`/counts, `gg`/`G`, `zz`/Enter, arrow pan, zoom, fit, no detail right inset, whole-map vs subtree arrange |
| `canvas-pointer` | click/background click, node drag, background pan, double-click detail pseudo-children, visual-selection drag |
| `detail-children` | Space/double-click-only opening, nested virtual state/action nodes, magenta dashed accent, four-side measured layout, double-width obstacle-aware Body wing, focused link preview buttons stay clear, wheel zoom + drag pan over cards, no persistence |
| `copy-body` | detail and preview Copy text buttons copy plain text, preview partial selection + Ctrl+C, Ctrl+Y full-body shortcut and notice, empty-body guard |
| `move-mode` | `M`, 24 px and 120 px nudge steps, counts, group moves, inert editing keys |
| `task-workflow` | `W` now keyboard list, blocked explanations, task attributes/full replacement, keyboard form (`j/k`, `h/l`, `t/T/w/c`), `gi` + undo, `x/X/C` sessions, materialized instances, goal next action |
| `chat` | disabled state when OpenCode is absent, right-side panel, session list/switch/new chat, history, approximate message/token stats, model picker, streaming reply/tool cards, Retry, Always/Allow/Reject permissions, Ctrl+click map point and selected/ID note context |
| `backup` | toolbar and `B` download a gzip archive; filename + gzip magic; Backups manager create/list/verify/download/delete rolling archives |
| `reminders` | SSE-driven due task reminder, bell badge/dialog, permission-gated browser Notification with dedupe, local snooze surviving reload, 24h horizon, Focus selects/centres task |
| `wiki-links` | `[[Title]]` / `[[Title|Alias]]` auto-create missing targets on body save with inherited privacy, clickable detail/preview links, LINKS/backlinks, ambiguous picker, rename rewrites, code ignored, Insert link picker + `[[` autocomplete |
| `trash-backup` | `T`/palette opens Trash, restore deleted notes/attachments + relations/bytes survive, owner metadata, empty states, GC maintenance pass, Backup tooltip automatic-backup status |
| `export-import` | toolbar Markdown/JSON downloads and an import dialog that overwrites and restores a soft-deleted note |
| `rich-attachments` | YouTube card + click-to-load player, map coordinates + on-demand OSM, drawing create/edit roundtrip |
| `live-sync` | external edits appear without reload via SSE, remote delete clears selection, open task form keeps unsaved input |
| `pinning` | `S` pin/unpin, arrange leaves pinned positions, detail action, reload persistence |
| `files` | hidden-input upload, content-addressed dedupe, image/video/PDF/audio/generic preview, selected-file Preview action, focus, link/unlink, drag-and-drop |
| `api-contract` | snapshot/etag, validation codes, relation errors, filters/restore, search, `/now`, MCP auth/privacy, Range/GC, graph endpoints |
| `persistence` | F5 keeps UI edits, client undo clears, a second process reads the same DB |

Each spec creates uniquely prefixed notes and attachments through the public
API, then deletes them in `afterAll`; nothing depends on test order. Canvas
coordinates are computed from the seeded world position plus the camera
(`data-camera-*` on the map), so pointer tests are deterministic instead of
using sleeps or screenshots. Stable `data-testid` hooks (`status-*`, detail
nodes, picker rows, tags bar, map/drop area) keep selectors readable.

## Client — mind-map canvas

The monorepo carries a React 19 + MUI client under `client/`. It is a pure
API consumer: Canvas 2D renders the graph, positions are user state persisted
through `/api/v1/canvas/nodes`, and the browser client never reads the
database directly.

For Vite hot-reload, run the API headless in one terminal and Vite in another:

```sh
make client-install
make build && ./bin/workoverlord --no-open   # API + embedded SPA on :8080
make client-dev                              # Vite on :5173 → :8080
```

Controls: drag a node to move it (persisted as one bulk write), drag the
background to pan, wheel to zoom at the cursor, click to select, and
double-click (or `Space`) to toggle **detail pseudo-children**: nested virtual
nodes on the map that present the selected note/file's state and actions
(title, type/privacy, tags, task meta, session, schedule, body, relations,
links/backlinks, attachments, file metadata and action buttons) without
opening a side panel.
They use a dedicated magenta dashed style, are never persisted or sent to the
API/MCP, and pan/zoom with the map even when they cover the screen. Attach
files by **dropping them onto a note**, **pasting from the clipboard** with a
note selected, or the **Attach file** action; **Link existing** reuses a stored
file on another note and **Link to note** does the same from the file node
(both unlinkable). **Add link** stores a YouTube/Maps/generic URL as a link
node with a cached OpenGraph preview; **Draw** opens a Google-Keep-style pad
and saves an editable drawing node. Adding attachments (upload/paste/drop,
**Add link**, **Draw**) keeps the current note selected and focused; the new
attachment appears in its detail pseudo-children. Link and map cards never load
a third-party iframe until you press Play/Show map.

Keyboard is Vim-style: `hjkl` moves the selection spatially (the first key
selects the first root), `gg`/`G` jump to the first/last root, `zz` or `Enter`
centres the selection, `R` reloads the snapshot, `Ctrl+a` arranges **the
selected subtree** (or the whole map when nothing is selected) and `f` fits.
Counts work (`3j`). Zoom/pan: `+`/`=` zoom in, `-` zoom out, `0` resets zoom,
arrow keys pan. `Space` (or a double-click) toggles the selected node's detail
pseudo-children; they live on the map and reserve no right-side inset. Clicking
the background (without dragging) closes the details and clears the selection,
while a background drag — including dragging a card's background — pans and
keeps them; wheel zoom works over cards too. `Esc` keeps its two-step
close-details-then-clear behaviour. `T` opens **Trash** (restore soft-deleted
notes/attachments; `:` → **Open trash** is the palette equivalent). `?` opens
the full keyboard cheatsheet. Execution is keyboard-first too: `x` starts an open
session or finishes it, `X` defers it and `C` cancels it; `gi` converts the
selected task to info behind a confirmation and `gn` opens the selected goal's
ranked next action.
`/` opens the search overlay: an autocomplete list (title · type · #tags) where
`Ctrl+j`/`Ctrl+k` move, `Ctrl+o` or `Enter` selects, opens the detail children
and centres the node, and `Esc` restores the previous selection; `n`/`N` cycle the last
matches. Query operators filter before picking: `type:task,goal`,
`tag:release` (repeatable, ALL tags required), `status:in_progress`,
`privacy:local-ai`; active filters appear as removable chips and the five most
recent searches are remembered. Filters-only queries are valid; unknown
operators/values show a clear error. The same list contract (type to filter,
`Ctrl+j/k`, `Ctrl+o`/`Enter`, `Esc`) applies to the `:` palette, move and link pickers.

Notes render their markdown body directly on the map (up to 10 formatted lines:
headings, bold/italic, inline code, lists, quotes, code; blank source lines stay
visible as paragraph gaps); the detail pseudo-children and
`p` — or the **Preview** action, when the body is not empty — show the same
formatted body (inline in the wider Body child, `p` in a read-only dialog).
Pseudo-children are packed around the selected node on all four sides
(`left`, `right`, `top`, `bottom`) using measured card heights, so tall link
previews never cover their own Play/Open buttons or later sections. The Body
child is twice as wide as other detail cards and its wing picks the nearest
clear side of the map (including top/bottom), pushed beyond real nodes/other
cards when needed. The
Body child and Preview dialog expose **Copy text** for the whole body as plain text;
Preview text can also be selected partially and copied, while `e` keeps the
raw Markdown selectable/copyable. `Ctrl+y` copies the selected note's plain-text
body from anywhere (with a brief confirmation notice). Type/status
and tags live in the node footer; a lock badge marks non-public privacy.

**Wiki links:** body text can reference other notes with `[[Title]]` or
`[[Title|Alias]]` (ignored inside inline/fenced code). Saving a created/edited
body automatically creates missing live targets as `info` notes inheriting the
source note's privacy (ambiguous duplicate titles are left alone); removing a
link never deletes the note. Rendered note bodies in the detail Body child and
the Preview dialog show resolved links cyan, missing dashed and ambiguous
warning-coloured — clicking navigates/centres the target (ambiguous opens a
picker), and the detail **LINKS** section lists outgoing links plus incoming
backlinks. Renaming a note rewrites `[[Old Title]]` / `[[Old Title|Alias]]`
references in every note (and self-links) to the new title, preserving aliases
and skipping code. The body editor (CodeMirror) offers `[[` autocomplete from
live note titles and an **Insert link** note picker. Wiki links are derived
`wiki_links` in `GET /api/v1/graph` — no new relation kind or schema table.
Resolved wiki links also draw on the canvas as subtle dashed directed mention
lines with an arrow, behind stored relations; a pair already connected by an
explicit relation is skipped to avoid double lines. Mention lines are derived
view edges only — they never enter `RELATIONS`, arrange/move or persisted
state.

Large maps stay responsive: the canvas culls nodes/edges outside the viewport
(with a screen-pixel margin), only lays out markdown for cards that enter view
(keeping computed layouts in a cross-frame cache), progressively drops note
body detail below 35% zoom and the compact footer below 30% while keeping
titles and geometry stable, and lazily
loads thumbnails only for attachments near the viewport as the camera pans.
Opening detail pseudo-children pans the selected node to the centre so the
surrounding cards stay reachable.

`V` selects the current note **and its whole part_of subtree**: dragging any
selected node moves the group, `dd` deletes all selected notes with a single
undo that restores them, `m` re-parents only the selection roots (descendants
follow automatically), and `Esc` clears the selection. The status line shows
the selection size.

Editing: `i` renames (Vim-style line above the status bar), `t` edits **tags**
(existing tags as chips with ×, typing shows suggestions from tags already used
in the graph, `Ctrl+o` saves), `P` opens **properties** — convert the note type
(any type to any other; leaving `task` is guarded by children/dependents) and
change the privacy scope — `o` creates a sibling, `O` a root, `Tab` a child,
`dd` soft-deletes, `m` moves the note under another parent, `e` opens the
markdown body in a CodeMirror editor with vim keys and an app-matched dark
theme (starts in insert mode; `:w` saves, `:q` closes, `:wq` both), `L` creates
a relation (kind first, then the target note), and `gp`/`gd`/`gr`/`gf` jump
straight to the target picker for `part_of`/`depends_on`/`related_to`/
`derived_from`. `Ctrl+y` copies the selected note body as plain text (also in
the `:` palette as **Copy body text**). `u` undoes the last
create/rename/body/tags/type/privacy/relation/delete/move (delete restores the
note with its relations). Detail pseudo-children list each relation as its own
child node with a **focus** button (camera only — selection and details stay
put) and an unlink button, and each attachment as a child node with
**Preview** (lightbox with wheel zoom and pan) and **Focus on map**.

`M` toggles **position mode**: `hjkl` nudges the selection by 24 px (`HJKL` by
120 px, counts multiply the step), so nodes and groups move without a mouse;
`Esc` or `M` leaves the mode. `S` pins/unpins the selected position: pinned
nodes stay where you put them through `Ctrl+a` (whole map or subtree arrange)
and show a pin marker. Attachments remain untouched by undo.

Task workflow: `W` opens **What should I do now?** — the ranked `/now`
projection with scores and reasons, optional context-tag/available-minutes
filters, and an excluded list; choosing a candidate selects and centres it.
`a` edits a task's status, importance, effort, due date and recurrence via a
full replacement (so optional fields can be cleared); the form opens in a
keyboard normal mode: `j`/`k` move rows, `h`/`l` adjust values, `H`/`L` take
large steps, `Enter` focuses the due field, `Ctrl+Enter` saves, `t`/`T`/`w`/`c`
set today/tomorrow/+7 days/clear on the due row, and `gi` demotes with a
confirmation. Every field stays tabbable and clickable. The same dialog has
**Convert to info** to drop the task type (blocked while children/dependents
exist). The detail pseudo-children can start/finish an execution session, show
its history, materialize/complete recurring occurrences, and — on a goal — ask
for its next ranked action. The `W` now list, confirmation dialog, chat panel and file
lightbox are keyboard-complete as well (`j`/`k`, `Enter`, `Esc`; the lightbox
pans with `h/j/k/l` and zooms with `+`/`-`/`0`).

Discovery: `:` (or `Ctrl/Cmd+P`) opens the command palette — every **enabled**
action with its shortcut, filtered by name or keyword, `Ctrl+j`/`Ctrl+k` or
`↑`/`↓`/`Tab` to choose, `Ctrl+o` or `Enter` to run. The body editor understands
`:w` (save), `:q` (close) and `:wq`, and it loads lazily so the initial bundle
stays lean.

```sh
make client-test      # Vitest: model, layout, keyboard, commands, markdown, selection
make client-build     # tsc + vite production bundle
make test-all         # Go tests + client unit tests
make acceptance       # 149 real-browser tests against the compiled binary
```

Client architecture: `src/model` (in-memory snapshot index), `src/wiki` (pure title resolution + completion helpers), `src/search` (search query operators/filtering), `src/reminders` (pure snooze/dedupe tick state), `src/details`
(pure detail-tree builder + deterministic pseudo-child layout), `src/clipboard`
(async copy with legacy fallback), `src/layout`
(pure deterministic layout, no React), `src/canvas` (imperative renderer +
pointer interaction; React never reconciles nodes), `src/ui` (MUI overlays +
virtual detail children),
`src/keyboard` (central router with modal > editor > canvas priority),
`src/thumbnails` (decode/downscale + IndexedDB cache keyed by content
address).

## Quick tour

```sh
# Capture an idea (an info note); the response contains its id
curl -s -X POST localhost:8080/api/v1/notes \
  -H 'Content-Type: application/json' \
  -d '{"type":"info","title":"Master recursion"}'

# Paste the returned id
NOTE_ID=replace-with-note-id
curl -s -X POST "localhost:8080/api/v1/notes/$NOTE_ID/promote" \
  -H 'Content-Type: application/json' \
  -d '{"importance":4,"effort_min":45}'

# Link notes into a graph
CHILD_ID=replace-with-child-id
PARENT_ID=replace-with-parent-id
curl -s -X PUT localhost:8080/api/v1/relations \
  -H 'Content-Type: application/json' \
  -d "{\"from\":\"$CHILD_ID\",\"to\":\"$PARENT_ID\",\"kind\":\"part_of\"}"

# Navigate like a mind map
curl -s "localhost:8080/api/v1/notes/roots"
curl -s "localhost:8080/api/v1/notes/$NOTE_ID/graph?depth=2"
curl -s "localhost:8080/api/v1/notes/$NOTE_ID/backlinks"

# Attach media to a note (video seeking works via Range)
curl -s -X POST "localhost:8080/api/v1/notes/$NOTE_ID/attachments" \
  -F "file=@clip.mp4;type=video/mp4"

# The upload response contains the attachment id
ATTACHMENT_ID=replace-with-attachment-id
curl -s -H "Range: bytes=0-1048575" \
  "localhost:8080/api/v1/attachments/$ATTACHMENT_ID/content" -o chunk.bin
```

## API

Versioned under `/api/v1`. JSON in, JSON out, stable error envelope
`{"error":{"code":"cycle","message":"…"}}` — clients switch on `code`.

| Method | Path | Purpose |
|---|---|---|
| `POST` | `/api/v1/notes` | create a note (any type: `info`, `task`, `goal`, `plan`, `intent`) |
| `GET` | `/api/v1/notes` | list + filter (`type`, `tag`, `status`, `include_deleted`) |
| `GET` | `/api/v1/notes/{id}` | get one |
| `PATCH` | `/api/v1/notes/{id}` | update title/body/tags/privacy/task (task = partial merge) |
| `DELETE` | `/api/v1/notes/{id}` | soft delete (relations survive) |
| `POST` | `/api/v1/notes/{id}/restore` | undo a soft delete (id + relations live again) |
| `PUT` | `/api/v1/notes/{id}/type` | convert the note type (task transitions guarded) |
| `PUT` | `/api/v1/notes/{id}/task` | replace task attributes wholesale (can clear due/recurrence) |
| `POST` | `/api/v1/notes/{id}/promote` | info → task |
| `POST` | `/api/v1/notes/{id}/demote` | task → info (guarded) |
| `PUT` | `/api/v1/relations` | add edge (validated) |
| `DELETE` | `/api/v1/relations?from&to&kind` | remove edge (idempotent) |
| `GET` | `/api/v1/notes/roots` | parentless notes (first render) |
| `GET` | `/api/v1/notes/{id}/graph?depth&kinds` | neighborhood query |
| `GET` | `/api/v1/notes/{id}/children` `/parents` | tree navigation |
| `GET` | `/api/v1/notes/{id}/backlinks` | what points here |
| `GET` | `/api/v1/graph` | whole-graph snapshot for the mind-map client (`?include_deleted`); includes derived `wiki_links` |
| `GET` | `/api/v1/events` | SSE stream (`graph.changed`) for live UI synchronization |
| `GET` | `/api/v1/trash` | deleted notes + attachments with owner metadata (read-only) |
| `POST` | `/api/v1/notes/{id}/attachments` | upload media (multipart `file` field) |
| `GET` | `/api/v1/notes/{id}/attachments` | list a note's attachments (owned + linked) |
| `POST` | `/api/v1/attachments/{id}/links` | reuse a stored attachment on another note |
| `POST` | `/api/v1/notes/{id}/links` | add an external link attachment (YouTube/Maps/generic) |
| `POST` | `/api/v1/attachments/{id}/refresh` | refetch a link's metadata + preview |
| `GET` | `/api/v1/attachments/{id}/preview` | stream the cached link preview image |
| `POST` | `/api/v1/notes/{id}/drawings` | create a drawing (`image` + `source` multipart) |
| `PUT` | `/api/v1/attachments/{id}/drawing` | replace a drawing's PNG + strokes |
| `GET` | `/api/v1/attachments/{id}/source` | stream a drawing's editable strokes JSON |
| `DELETE` | `/api/v1/attachments/{id}/links/{noteID}` | remove a reuse link (idempotent) |
| `GET` | `/api/v1/canvas/nodes` | stored mind-map positions (`pinned` included) |
| `PUT` | `/api/v1/canvas/nodes` | bulk upsert positions + `pinned` (one write per drag) |
| `GET` | `/api/v1/attachments/{id}/content` | stream bytes, `Range`-aware (206) |
| `DELETE` | `/api/v1/attachments/{id}` | soft delete (bytes freed later by GC) |
| `POST` | `/api/v1/attachments/{id}/restore` | restore a soft-deleted attachment |
| `POST` | `/api/v1/admin/gc` | run one attachment GC pass (purge past-grace tombstones, delete unreferenced blobs) |
| `GET` | `/api/v1/admin/backup` | download a consistent DB + blobs backup (`.tar.gz`) |
| `GET` | `/api/v1/admin/backup/status` | automatic rolling-backup configuration, last archive, next run/error |
| `GET` | `/api/v1/admin/backups` | list rolling backup archives (newest first) |
| `POST` | `/api/v1/admin/backups` | create a backup archive now (returns name/size/created_at) |
| `POST` | `/api/v1/admin/backups/{name}/verify` | verify archive framing, manifest, SQLite header and blob SHA-256s |
| `GET` | `/api/v1/admin/backups/{name}` | download a stored archive |
| `DELETE` | `/api/v1/admin/backups/{name}` | delete a stored archive (status rescans) |
| `GET` | `/api/v1/admin/export?format=markdown\|json` | download a portable Markdown zip or JSON graph export |
| `POST` | `/api/v1/admin/import?mode=merge\|overwrite` | import a portable export archive (validated before writing) |
| `POST` | `/api/v1/notes/{id}/instances/materialize?horizon` | materialize a template's occurrences (write path) |
| `GET` | `/api/v1/notes/{id}/instances` | list a task template's occurrences |
| `PATCH` | `/api/v1/instances/{id}` | update one occurrence (`status`, `override`) |
| `POST` | `/api/v1/instances/{id}/complete` `/cancel` | finish an occurrence (terminal) |
| `POST` | `/api/v1/notes/{id}/executions` | open a work session on a task note (one open at a time) |
| `GET` | `/api/v1/notes/{id}/executions` | list a note's work-session history (oldest first) |
| `POST` | `/api/v1/notes/{id}/executions/end` | close the open session (`status`, `effort_min`) |
| `POST` | `/api/v1/executions/{id}/reopen` | restart a deferred session |
| `GET` | `/api/v1/now?limit&tags&available_minutes` | ranked "what should I do now" projection |
| `GET` | `/api/v1/reminders?within` | derived overdue + upcoming task reminders (minutes horizon, default 1440; never persisted) |
| `GET` | `/api/v1/search?q&type&tag&status&privacy&limit` | full-text search; `q` accepts inline `type:/tag:/status:/privacy:` operators (filters-only allowed; ranking a domain rule) |
| `GET` | `/api/v1/goals/{id}/next?limit` | derived next action per goal (goal depth) |
| `GET` | `/api/v1/chat/status` | OpenCode chat availability/workspace |
| `GET` | `/api/v1/chat/bootstrap` | ensure active workspace session; sessions + models + message history |
| `GET` | `/api/v1/chat/sessions` | list workspace chat sessions (newest updated first) |
| `POST` | `/api/v1/chat/sessions` | create a new active chat session (`{title?}`) |
| `POST` | `/api/v1/chat/sessions/{id}/select` | switch the active chat session (workspace-scoped) |
| `POST` | `/api/v1/chat/messages` | send a prompt; stream normalized SSE events (`delta`, `tool`, `permission`, `done`, `error`) |
| `POST` | `/api/v1/chat/stop` | interrupt the active OpenCode session |
| `POST` | `/api/v1/chat/model` | switch the session model (`id`, `provider_id`, `variant?`) |
| `POST` | `/api/v1/chat/permissions/{requestID}` | reply to an OpenCode permission request (`once`/`always`/`reject`) |
| `GET` | `/healthz` | liveness |

**Graph edges:** returned edges are stored kinds; `depends_on` edges also yield
their derived `blocks` inverse. Kind filters are exact — they restrict both
traversal and the reported edges.

**Task updates via PATCH:** sending `task` on a PATCH to a task note performs a
partial merge — only the provided fields (status, importance, effort, due,
recurrence) are applied, the rest are kept. Changing `recurrence` or `due_at`
on a recurring template resyncs its instances (stale live occurrences are
dropped, the new schedule is materialized). Sending `task` to a non-task note
is rejected (`invalid_task`). The merge rule lives in the domain
(`MergeTaskAttributes`) and is shared by `promote`.

**Attachments:** there are three kinds behind one aggregate and one canvas
node type:

- `file` — uploaded bytes, stored **content-addressed** (a file's SHA-256 is
  its key), so the same file attached to several notes is stored once. Images
  (zoom/pan), video, **PDF** (browser viewer iframe), **audio** (native
  controls with Range seek) and generic files (Open file) open in the Lightbox;
  selected non-link file nodes expose a **Preview** detail action.
- `link` — an external URL plus cached title/description/site/OpenGraph image;
  YouTube and both Google/OSM maps are recognized, map URLs also yield
  coordinates. Previews are fetched once on add/refresh, never on open, and a
  `cloud-forbidden` note never triggers a fetch.
- `drawing` — a rendered PNG plus the editable strokes JSON (Google-Keep-style
  pen/marker/eraser, colors, sizes, undo/redo); the PNG is the map preview and
  the source can be reopened for true editing.

Blob bytes live on disk (see `BLOB_DIR`), never in SQLite; metadata (filename,
MIME, size, checksum, privacy, `scrubbed`) lives with the note. Content
responses support `Range` requests → `206 Partial Content`, so video/audio
seek and resume work on mobile. Active content (HTML/SVG/XML) is forced to
download instead of rendering in the app's origin. An attachment inherits its
note's `PrivacyScope` at upload time; a soft-deleted attachment's bytes are
never served.

**Link previews:** `LINK_PREVIEW=on` (default) fetches OpenGraph metadata and a
raster preview image with an SSRF-safe client (no loopback/private targets,
redirect and size limits, no script execution); `off` stores URL-only cards;
`stub` is the deterministic provider used by acceptance tests. The app never
embeds a YouTube or map iframe until you explicitly click Play/Show map. The
YouTube iframe uses `referrerpolicy="strict-origin-when-cross-origin"`: it
sends only the app origin (no path/query) to `youtube-nocookie.com`, which
YouTube requires to avoid player **Error 153**; map iframes keep
`no-referrer`.

**Media scrub (privacy at rest):** uploads in formats we can walk safely —
JPEG, PNG, WebP, sniffed by magic bytes — are scrubbed *before* they reach the
blob store, so GPS coordinates, camera make, XMP/IPTC and comments die at the
upload boundary and the content address covers exactly the scrubbed bytes.
JPEG keeps only structural markers, JFIF, ICC and the Orientation value (your
photos still rotate); PNG/WebP keep only render-critical chunks; anything
unknown is dropped. The upload response carries `"scrubbed": true` for
transformed media. Content that sniffs as one of those formats but cannot be
walked safely (truncated, broken lengths) is **rejected** (`400
invalid_attachment`) — never stored unscrubbed. HEIC/video/audio pass through
untouched (`"scrubbed": false`); their metadata is not covered.

Attachments are deleted from their detail pseudo-children or with `dd` on a
selected file node; the
delete is soft and `u` restores the row (and its still-present blob). The row
shows **Delete** for the owner and **Unlink** for a reused copy; deleting an
attachment that other notes use asks for confirmation because it disappears
everywhere.

**Mind-map canvas:** `GET /api/v1/graph` returns the whole world in one read —
notes, relations, attachments, reuse links and stored positions — with an
`etag` fingerprint so a client can skip an unchanged reload. Positions are
**user state** (`PUT /api/v1/canvas/nodes`, addressed by `(kind, id)` so notes
and file nodes share an id space; `pinned` protects a position from arrange);
a node without a stored position gets a deterministic client-side fallback,
and reading never writes. File nodes are attachments: an uploaded file can be
reused on further notes via `POST /api/v1/attachments/{id}/links` — one
attachment row, one content-addressed blob, many notes.

**Attachment GC:** deleting an attachment is soft; `POST /api/v1/admin/gc`
purges tombstone rows older than `ATTACHMENT_PURGE_GRACE_DAYS` (default 30,
`0` = never purge rows, only collect orphans) and deletes every blob no
surviving row references — including crash-orphans that never got a row. It
is an explicit admin action, not a background ticker; run it while no uploads
are in flight. Identical files shared between a tombstone and a live
attachment keep their blob (reference counting lives in the domain).

**Scheduler (`/api/v1/now`):** a deterministic, weighted projection answering
"what should I do now?". Hard filters run first — not-actionable (done /
cancelled), tasks whose open dependencies block them, tasks outside the
requested context tags, and recurring templates without a currently-open
occurrence (`no_current_instance`). The rest are ranked by importance (weight
.3), deadline urgency (.3 — linear over a 7-day horizon, overdue = 1), unblocks
(.2 — how many open tasks depend on this one), goal relevance (.1 —
`derived_from` or `part_of` lineage reaching a goal note) and effort fit (.1 —
estimate vs the `available_minutes` window). Execution history sharpens two
inputs: a task with real sessions ranks on its **observed effort** (most
recent done session) instead of the template estimate, and repeated
**deferrals** add urgency (up to +0.2, clamped to 1). Every candidate carries
at least one reason (`high_importance`, `overdue`, `near_deadline`,
`unblocks`, `goal_relevance`, `effort_fit`, `observed_effort`,
`deferred_pattern`, or `no_priority_signals`). The result is capped
(`limit`, default 10), deterministically ordered, and **never persisted**:
scheduling never writes task state.

**Recurring tasks & instances:** a task note becomes a template when its
`task.recurrence` is set (`{"frequency":"daily|weekly|monthly","interval":N}`).
Each occurrence is a `TaskInstance` — its own row referencing the note by id,
with a concrete `due_at`, status, and an `override` flag for manually-owned
occurrences. Occurrences are **materialized** (idempotently) on write paths —
task create/promote, `POST .../instances/materialize`, completing an
occurrence (the series rolls forward), and any PATCH that changes the rule or
its due anchor (stale live occurrences are dropped and the new schedule
regenerated). A `TaskInstance` forms a calendar series anchored on the
template's due date: one-off weekly on Mondays, monthly series clamp to
month-end (Jan 31 → Feb 28 → Mar 31). Completed/cancelled occurrences are
terminal and immutable; `override` occurrences are never regenerated.
Materialization never happens on the `/now` read path — the scheduler ranks a
recurring template via its current live occurrence (earliest non-terminal),
and hard-filters templates with none. A template's own status gates the
series: done/cancelled closes it regardless of open instances.

**Execution history:** work sessions are recorded per **note** (`Execution`),
so the same history feeds every view of the task. A note has at most one
`open` session — starting another returns `execution_open` (409). Closing a
session records an outcome (`done`, `cancelled`, `deferred`) and the actual
`effort_min`. `done`/`cancelled` are terminal and immutable
(`execution_terminal`, 409); a `deferred` session can `reopen` into a fresh
`open` one (its `ended_at` is cleared). Sessions exist on the write path only;
the scheduler never opens or closes them. History indirectly drives ranking
through the snapshot's observed-effort and deferral statistics.

**OpenCode chat:** the embedded chat is backed by a managed `opencode serve`
child process (the OpenCode CLI must be installed; if it is missing from PATH,
the Chat button shows a clear disabled state and the rest of the app works
normally). WorkOverlord creates a dedicated workspace (default
`<DB dir>/.workoverlord-chat`, override `CHAT_DIR`) and generates
`.opencode/opencode.jsonc` there with:

- the WorkOverlord `/mcp` server (with optional bearer token) for note/task/map
  tools;
- a dedicated `workoverlord` primary agent whose system prompt focuses on the
  WorkOverlord map, allows web search/fetch and file/shell work only inside the
  chat workspace, denies external directories and secrets, and allows the
  `workoverlord_*` MCP tools;
- multiple workspace-scoped sessions: the active session id is persisted; the
  session selector lists workspace sessions newest-first, **New chat** creates
  a fresh session, and switching reloads that session's history (existing
  workspace sessions are listed/adopted instead of duplicating data).

The Go backend proxies sessions, messages, streaming events, model selection,
interrupt and permission replies through `/api/v1/chat/*`; it never exposes the
OpenCode server port to the browser. The right-side chat panel loads the
active session's history, lets you switch sessions or start a new chat, choose
a model, shows approximate message/token stats from loaded text, streams
replies with tool cards and supports **Retry**, **Stop** and **Allow / Always /
Reject** permission replies.

**Chat context:** `Ctrl/Cmd + left click` on the map always opens the chat and
attaches one world-coordinate point (`Context provided from WorkOverlord: Map
point ...`); a later Ctrl+click replaces it. The composer can also attach the
current selection's notes (**Attach selection**) or a comma/space/newline list
of note ids (**Add IDs…**). The message payload carries `context.map_point` and
`context.note_ids`; `ChatService` formats them into the prompt as
`id/title/type` lines so the agent can call `get_note` itself. Note ids are
filtered with the same `AllowsAI` tier as MCP (default public): private or
unknown notes are silently omitted, never leaking titles. Context chips clear
after sending. OpenCode uses its own global provider/model/auth
configuration. Legacy in-app AI proposals (Ollama/OpenAI proposal pipeline) were
removed; all agent work now goes through OpenCode + MCP.

## Architecture

```
delivery/http      ← handlers, routing, error envelope (presentation)
delivery/mcp       ← MCP Streamable HTTP tools (presentation)
web                ← embedded SPA serving (single-binary packaging)
opencode           ← managed OpenCode CLI process + API adapter
application        ← use cases, validation orchestration
domain             ← entities, value objects, invariants (no deps)
repository         ← ports (interfaces)
storage/sqlite     ← adapter (pure-Go SQLite, CGO-free, swappable)
storage/disk       ← blob adapter (content-addressed files for media)
storage/memory     ← in-memory adapters (tests, reference)
linkpreview        ← SSRF-safe OpenGraph previewer (infrastructure adapter)
```

DDD layering with strict dependency direction; storage is behind ports so the
technology can change without touching domain or application code.

**Full-text search (`/api/v1/search`):** recall is the store's job, ranking is
a pure domain rule. The SQLite adapter answers recall through an **FTS5
virtual table** (`notes_fts`) kept in sync on every note create/update/soft
delete (older databases are backfilled on open); the in-memory adapter scans
the same content so both behave identically (proven by the shared
`storetest.CheckSearch` conformance suite). `domain.RankSearchResults` scores
the candidates: every query term must prefix-match a word in the title, body
or tags (case-insensitive), weighted **title > body > tag**, ties broken by id,
capped by `limit` (default 20). Soft-deleted notes are never searchable.
`type`, repeated `tag` (all required), `status` and `privacy` narrow recall up
front; `q` also parses inline `type:`, `tag:`, `status:` and `privacy:`
operators (comma lists allowed), merging them with explicit API filters.
Filters-only queries are valid; a whitespace-only query with no filters is
`invalid_search_query` (400), and unknown operators or invalid values return
clear validation errors. Search is a derived projection — reading it never
writes state.

**Goal depth (`/api/v1/goals/{id}/next`):** answers "now" one level up — given
a goal, what is the next concrete action? `domain.GoalDescendants` walks the
goal's lineage (children via `part_of` / `derived_from`, depth-capped at 6,
cycle-safe) and the goal's descendants that are actionable tasks rank with the
**exact `/now` scoring rule** (same `RankTasks` machinery, same hard filters
and reasons, capped by `limit`, default 10). Guardrails mirror the rest of the
API: a missing goal → 404, a soft-deleted goal → `note_deleted` (409), a note
that is not a goal → `not_goal` (409). Unrelated and soft-deleted tasks never
rank; excluded lineage tasks are reported with the same `excluded` reasons as
`/now`. Both projections read the identical snapshot (shared builder), so the
goal's best next action is always the same task `/now` would put on top. The
projection is derived — it never writes task state.

## Development

```sh
make test       # Go tests
make client-test
make test-all   # Go + client unit tests
make acceptance # Playwright against the compiled single binary
make screenshots # regenerate docs/screenshots (throwaway demo DB)
make vet
```

## Roadmap

Stage 1 (done): note core + graph API. Stage 1.5 (done): attachments & media.
Stage 2 (done): scheduler. Stage 2.5a (done): task instances & recurrence.
Stage 2.5b (done): execution history feeding observed effort + deferral
pressure into the scheduler. Stage 5 (done; legacy AI proposals removed in
Stage 34): privacy-scoped context boundary behind a swappable provider port.
Stage 6 (done): full-text
search — FTS5 recall in the store, ranking as a pure domain rule.
Stage 7 (done): next action per goal — a derived per-goal projection reusing
the `/now` ranking rule. Stage 8 (done): blob GC + upload-time EXIF/GPS media
scrub — privacy at rest for images, reference-counted blob collection via an
explicit admin endpoint. Stage 9 (done): mind-map backend — whole-graph
snapshot, manually owned canvas positions, reusable file nodes and image
dimensions. Stage 10 (done): mind-map client — React 19 + MUI shell, Canvas 2D
graph with pan/zoom/drag, deterministic radial layout, client-side thumbnail
cache, read-only node drawer. Stage 11 (done): files on the map — drop onto a
note, paste from the clipboard, reuse and unlink file nodes. Stage 12 (done):
Vim engine — modal key machine, spatial hjkl navigation, gg/G roots, `/`
search, counts and a Vim-style status line. Stage 13 (done): editing —
create/rename/delete/move with undo, and a markdown body editor with vim keys.
Stage 14 (done): command palette, ex commands in the body editor, lazy-loaded
editor chunk. Stage 15 (done): visual subtree selection with group drag,
group delete (one undo) and group re-parent. Stage 16 (done): panel overlay,
shared list pickers, search autocomplete. Stage 17 (done): tags, relations UI,
attachment lightbox/focus, keyboard position mode. Stage 18 (done):
manual-testing fixes — working body editor, overlay bars without jitter,
subtree arrange, keyboard camera, redesigned tags, camera-only focus and a
help dialog. Stage 19 (done): full type conversion + privacy editing via a
Properties dialog, and an app-matched dark CodeMirror theme. Stage 20 (done):
markdown bodies rendered on the map with a full preview, panel-aware camera,
and collision-safe subtree arrange on `Ctrl+a`. Stage 21 (done): one binary
with the embedded client, automatic browser launch with single-instance
detection, and a Playwright acceptance suite. Stage 22 (done): the acceptance
suite grew from 13 to 88 real-browser tests across every user-facing area,
with deterministic API seeding, per-file cleanup and testable camera state.
Stage 23 (done): CI + tag-driven GitHub Releases for linux/darwin/windows ×
amd64/arm64, with checksums and a stamped `--version` (89 acceptance tests).
Stage 24 (done): README accuracy pass, reproducible screenshots + animated
tour, and an explicit AI-integration TODO (superseded by MCP + OpenCode chat
in Stage 34). Stage 25 (done): manual-testing fixes — background click clears,
visible-start navigation, one-line search
with scrolling, markdown in the panel and node footer type/tags, high-contrast
editor selection/command line, pinned positions, privacy locks and
`gp`/`gd`/`gr`/`gf` relation shortcuts (97 acceptance tests). Stage 26 (done):
task workflow — `W` now projection with reasons/filters, `a` task attributes
(full replacement), execution sessions/history, recurring instances, and goal
next action (111 acceptance tests). Stage 27 (done, later removed in Stage 34): AI proposals —
Ollama / OpenAI-compatible / stub providers, tier-pruned context preview and
apply flow in the client. Stage 28 (done): one-click consistent backup download (DB +
blobs + manifest) with documented restore. Stage 29 (done): CI/release
hygiene — current action majors, Dependabot and a published-asset smoke test.
Stage 30 (done): keyboard completeness — `x/X/C` execution actions, `gi`/`gn`,
keyboard-ranked `W` and AI-proposal lists (AI proposals later removed in
Stage 34), a keyboard task form with masked due input, and lightbox pan/zoom
keys (119 acceptance tests). Stage 31 (done): portable
Markdown/JSON export + conflict-aware import, including a human-readable zip
with note bodies and attachment blobs (121 acceptance tests). Stage 32 (done):
typed attachments — web link cards with cached previews, map coordinates with
click-to-load OSM, and Keep-style editable drawings (124 acceptance tests).
Stage 32.1 (done): manual-testing fixes — new children/siblings are placed next
to their anchor and persisted, attachments can be deleted/restored (with a
shared-file warning), and `make run` bootstraps client deps (125 acceptance
tests). Stage 33 (done): MCP server at `/mcp` with tier-pruned read tools,
full note/task/graph/canvas/execution/attachment tools and `opencode.jsonc`
integration. Stage 33.1 (done): live graph sync over SSE — the UI reflects
HTTP/MCP writes immediately with a live indicator, silent refresh and a 2s
fallback poll while reconnecting (127 acceptance tests). Stage 34 (done):
removed the legacy AI proposals layer and added the embedded OpenCode chat —
managed workspace/agent, one session per workspace, model picker, streaming UI
and MCP-focused permissions (legacy AI tests removed; 124 acceptance tests).
Stage 34.1 (done): chat context — Ctrl+click map
point, Attach selection and Add IDs chips formatted into the prompt with
privacy filtering (125 acceptance tests). Stage 35 (done): detail
pseudo-children — the side detail panel was removed and replaced by nested
virtual child nodes on the map showing selected-element state and actions
(magenta dashed accent, Space/double-click toggle, no persistence, map
pan/zoom over cards; 128 acceptance tests). Stage 36 (done): copy body text —
plain-text Markdown projection, Copy text buttons in the Body child and
Preview dialog, partial selection in Preview, editor raw Markdown, Ctrl+y
shortcut and command-palette action (131 acceptance tests). Stage 37 (done):
double-width Body pseudo-child placed as an obstacle-aware free wing (sections
stacked above it, real node boxes avoided, measured height); attachment
creation (upload/paste/drop/Add link/Draw) keeps the current note selected
(132 acceptance tests). Stage 38 (done): measured all pseudo cards and a
four-side (`left`/`right`/`top`/`bottom`) packed layout, so tall focused link
previews keep Play/Open buttons clear of following sections; Body wing also
chooses top/bottom when horizontal sides are blocked (133 acceptance tests).
Stage 39 (done): fix YouTube embed Error 153 by sending only the app origin as
Referer (`strict-origin-when-cross-origin`) for video iframes; map iframes
remain `no-referrer` (133 acceptance tests). Stage 40 (done): **Trash** view
with restore for deleted notes/attachments + GC maintenance, and automatic
rolling backups (`BACKUP_DIR`/`BACKUP_INTERVAL_HOURS`/`BACKUP_KEEP`,
`/api/v1/admin/backup/status`, toolbar tooltip) (138 acceptance tests).
Stage 41 (done): inline PDF and audio previews in the Lightbox plus a Preview
action on selected file detail children (139 acceptance tests). Stage 42
(done): Backups manager dialog + `/api/v1/admin/backups` list/create/verify/
download/delete with archive integrity checks (140 acceptance tests). Stage
43 (done): search query operators (`type:`, `tag:`, `status:`, `privacy:`),
multi-tag/status/privacy filters, filters-only queries, removable chips,
recent searches and clear operator errors (142 acceptance tests). Stage 44
(done): multiple workspace chat sessions (list/switch/new chat), approximate
message/token stats, Retry last message, and Allow once / Always / Reject
permission actions (144 acceptance tests). Stage 45 (done): large-map canvas
performance — viewport culling, zoom LOD, cross-frame markdown layout cache
and lazy visible-thumbnail loading (172 Vitest tests; detail panel centers
the selected node when opened). Stage 46 (done): derived task reminders
endpoint plus toolbar reminder center/badge, permission-gated browser
notifications with local snooze and dedupe, SSE/poll refresh and Focus action
(146 acceptance tests, 22 specs; Vitest 178). Stage 47 (done): Obsidian-style
wiki links — auto-create missing targets on body save with inherited privacy,
clickable detail/preview links with picker for ambiguous titles, LINKS/
backlinks section, rename link rewriting, and body-editor `[[` autocomplete +
Insert link picker (149 acceptance tests, 23 specs; Vitest 189). Stage 47.1
(done): derived dashed directed wiki-link mention edges on the canvas, drawn
behind stored relations, skipping pairs already related explicitly (Vitest
192; acceptance 149). Stage 47.2 (done): smoother progressive zoom LOD —
full cards remain through moderate zoom; body hides below 35% and footer
below 30% (Vitest 192; acceptance 149).
See **TODO / Next** below and `PLAN.md` for the full backlog.

## TODO / Next

- [ ] **Code signing / notarization** — Apple Developer ID + Windows signing so
      Gatekeeper/SmartScreen warnings disappear.
- [ ] **Packaging** — `.deb`/`.rpm`, Homebrew tap, Scoop/winget, and a desktop
      wrapper (Tauri) over the same API.
- [ ] **Background Web Push** — service worker + push service; current
      reminders notify while the app/PWA is open.
- [ ] **Markdown/Obsidian interop** — folder import and frontmatter (wiki links
      shipped in Stage 47).
- [ ] **EPUB/e-books** — deferred concept; reader vs metadata-only is open.
- [ ] **Portable export completeness** — execution history, recurring task
      occurrences and a fully self-contained JSON format.
- [ ] **OpenCode chat follow-ups** — context depth/token budgeting and model
      presets, driven by real-world use.
