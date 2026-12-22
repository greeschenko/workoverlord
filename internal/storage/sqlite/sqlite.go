// Package sqlite implements repository.Store on SQLite via the pure-Go driver
// modernc.org/sqlite (no CGO — cross-compiles cleanly for desktop/mobile and
// builds inside slim Docker images). It is one adapter behind the ports; the
// storage technology can change without touching application or domain code.
package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"workoverlord/internal/domain"
	"workoverlord/internal/repository"

	// Register the pure-Go SQLite driver with database/sql.
	_ "modernc.org/sqlite"
)

// Store is the SQLite adapter implementing repository.Store.
type Store struct {
	db   *sql.DB
	path string
}

var _ repository.Store = (*Store)(nil)

// Open opens (creating if needed) the SQLite database at path and migrates it
// to the current schema. Use ":memory:" for a transient database.
func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open sqlite %q: %w", path, err)
	}
	// A single connection serializes writes and avoids "database is locked"
	// under the concurrency of an HTTP server on a local database.
	db.SetMaxOpenConns(1)

	if _, err := db.Exec(`PRAGMA journal_mode = WAL`); err != nil && path != ":memory:" {
		// WAL is a performance nicety; ":memory:" cannot use it.
		_ = err
	}
	if err := migrate(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate sqlite: %w", err)
	}
	return &Store{db: db, path: path}, nil
}

func (s *Store) BackupDatabase(ctx context.Context, w io.Writer) error {
	dir := filepath.Dir(s.path)
	if s.path == ":memory:" || dir == "." || dir == "" {
		dir = os.TempDir()
	}
	f, err := os.CreateTemp(dir, ".workoverlord-backup-*.db")
	if err != nil {
		return fmt.Errorf("backup: temp file: %w", err)
	}
	tmp := f.Name()
	_ = f.Close()
	_ = os.Remove(tmp) // VACUUM INTO refuses an existing target.
	defer os.Remove(tmp)

	if _, err := s.db.ExecContext(ctx, `VACUUM INTO ?`, tmp); err != nil {
		return fmt.Errorf("backup: vacuum into: %w", err)
	}
	src, err := os.Open(tmp)
	if err != nil {
		return fmt.Errorf("backup: open snapshot: %w", err)
	}
	defer src.Close()
	if _, err := io.Copy(w, src); err != nil {
		return fmt.Errorf("backup: copy snapshot: %w", err)
	}
	return nil
}

// migrate creates missing tables and adds columns introduced after the first
// release. It is idempotent and cheap to run on every open.
func migrate(db *sql.DB) error {
	if _, err := db.Exec(schemaSQL); err != nil {
		return err
	}
	// Added in Stage 2.5: recurrence rule of a task template. Fresh databases
	// already have it (schemaSQL); older files need ALTER TABLE, which fails
	// with "duplicate column name" when the column exists.
	if _, err := db.Exec(`ALTER TABLE notes ADD COLUMN task_recurrence TEXT`); err != nil &&
		!strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
		return err
	}
	// Stage 8: whether the attachment's bytes passed through the media
	// scrubber. Fresh databases already have it (schemaSQL); older files need
	// ALTER TABLE, which fails with "duplicate column name" when present.
	if _, err := db.Exec(`ALTER TABLE attachments ADD COLUMN scrubbed INTEGER NOT NULL DEFAULT 0`); err != nil &&
		!strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
		return err
	}
	// Stage 32: typed attachment metadata (kind, link preview, drawing source).
	if _, err := db.Exec(`ALTER TABLE attachments ADD COLUMN meta TEXT`); err != nil &&
		!strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
		return err
	}
	// Stage 9: image dimensions for mind-map layout (0 = unknown/non-image).
	for _, col := range []string{
		`ALTER TABLE attachments ADD COLUMN width INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE attachments ADD COLUMN height INTEGER NOT NULL DEFAULT 0`,
		// Stage 25: pinned canvas positions survive arrange.
		`ALTER TABLE canvas_nodes ADD COLUMN pinned INTEGER NOT NULL DEFAULT 0`,
	} {
		if _, err := db.Exec(col); err != nil &&
			!strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
			return err
		}
	}
	// Stage 6 FTS index: populate it once for databases written before
	// full-text search existed (later writes keep it in sync incrementally).
	if err := backfillSearchIndex(db); err != nil {
		return err
	}
	return nil
}

// backfillSearchIndex fills the FTS index for pre-Stage-6 databases. The
// index is maintained by Create/Update/SoftDelete on fresh writes, so this
// runs only while the index is empty — a database that already maintains it
// is left alone. Soft-deleted notes are never indexed.
func backfillSearchIndex(db *sql.DB) error {
	var count int
	if err := db.QueryRow(`SELECT count(*) FROM notes_fts`).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	rows, err := db.Query(`SELECT id, title, body, tags FROM notes WHERE deleted_at IS NULL`)
	if err != nil {
		return err
	}
	type indexed struct{ id, title, body, tags string }
	var toIndex []indexed
	for rows.Next() {
		var r indexed
		if err := rows.Scan(&r.id, &r.title, &r.body, &r.tags); err != nil {
			rows.Close()
			return err
		}
		toIndex = append(toIndex, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, r := range toIndex {
		if _, err := db.Exec(`
			INSERT INTO notes_fts (note_id, searchable) VALUES (?, ?)`,
			r.id, searchableText(r.title, r.body, unmarshalTags(r.tags))); err != nil {
			return err
		}
	}
	return nil
}

// searchableText is what the FTS index stores: title + body + tags joined by
// spaces. The memory adapter scans exactly this text, so both adapters
// tokenize the same content and their recall agrees.
func searchableText(title, body string, tags []string) string {
	return title + " " + body + " " + strings.Join(tags, " ")
}

const schemaSQL = `
CREATE TABLE IF NOT EXISTS notes (
	id               TEXT PRIMARY KEY,
	type             TEXT NOT NULL,
	title            TEXT NOT NULL,
	body             TEXT NOT NULL DEFAULT '',
	tags             TEXT NOT NULL DEFAULT '[]',
	task_status      TEXT,
	task_importance  INTEGER,
	task_effort_min  INTEGER,
	task_due_at      TEXT,
	task_recurrence  TEXT,
	privacy          TEXT NOT NULL DEFAULT 'public',
	preferred_parent TEXT NOT NULL DEFAULT '',
	created_at       TEXT NOT NULL,
	updated_at       TEXT NOT NULL,
	deleted_at       TEXT
);
CREATE INDEX IF NOT EXISTS idx_notes_type      ON notes(type);
CREATE INDEX IF NOT EXISTS idx_notes_deleted   ON notes(deleted_at);

-- Full-text search index (Stage 6). note_id is UNINDEXED (an FTS rowid alias
-- would defeat the notes table's primary key); recall joins back to notes.
CREATE VIRTUAL TABLE IF NOT EXISTS notes_fts USING fts5(note_id UNINDEXED, searchable);

CREATE TABLE IF NOT EXISTS relations (
	from_id TEXT NOT NULL,
	to_id   TEXT NOT NULL,
	kind    TEXT NOT NULL,
	PRIMARY KEY (from_id, to_id, kind)
);
CREATE INDEX IF NOT EXISTS idx_relations_to   ON relations(to_id);
CREATE INDEX IF NOT EXISTS idx_relations_kind ON relations(kind);

CREATE TABLE IF NOT EXISTS attachments (
	id          TEXT PRIMARY KEY,
	note_id     TEXT NOT NULL,
	filename    TEXT NOT NULL,
	mime        TEXT NOT NULL,
	size        INTEGER NOT NULL,
	checksum    TEXT NOT NULL,
	storage_key TEXT NOT NULL,
	privacy     TEXT NOT NULL,
	scrubbed    INTEGER NOT NULL DEFAULT 0,
	width       INTEGER NOT NULL DEFAULT 0,
	height      INTEGER NOT NULL DEFAULT 0,
	meta        TEXT,
	created_at  TEXT NOT NULL,
	updated_at  TEXT NOT NULL,
	deleted_at  TEXT
);
CREATE INDEX IF NOT EXISTS idx_attachments_note ON attachments(note_id);

-- Explicit many-to-many reuse: one stored attachment linked to further notes.
-- The attachment's own note_id stays its origin (privacy inheritance).
CREATE TABLE IF NOT EXISTS attachment_links (
	attachment_id TEXT NOT NULL,
	note_id       TEXT NOT NULL,
	created_at    TEXT NOT NULL,
	PRIMARY KEY (attachment_id, note_id)
);
CREATE INDEX IF NOT EXISTS idx_attachment_links_note ON attachment_links(note_id);

-- Manual mind-map positions, addressed by (kind, id) so notes and attachments
-- share an id space. Positions are user state, not a derived projection.
CREATE TABLE IF NOT EXISTS canvas_nodes (
	kind       TEXT NOT NULL,
	node_id    TEXT NOT NULL,
	x          REAL NOT NULL,
	y          REAL NOT NULL,
	pinned     INTEGER NOT NULL DEFAULT 0,
	updated_at TEXT NOT NULL,
	PRIMARY KEY (kind, node_id)
);

CREATE TABLE IF NOT EXISTS task_instances (
	id         TEXT PRIMARY KEY,
	note_id    TEXT NOT NULL,
	due_at     TEXT NOT NULL,
	status     TEXT NOT NULL,
	is_override INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_instances_note ON task_instances(note_id);
CREATE INDEX IF NOT EXISTS idx_instances_status ON task_instances(status);

CREATE TABLE IF NOT EXISTS executions (
	id         TEXT PRIMARY KEY,
	note_id    TEXT NOT NULL,
	status     TEXT NOT NULL,
	effort_min INTEGER NOT NULL DEFAULT 0,
	started_at TEXT NOT NULL,
	ended_at   TEXT,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_executions_note ON executions(note_id);
`

// Close closes the underlying database.
func (s *Store) Close() error { return s.db.Close() }

// Create stores a new note.
func (s *Store) Create(ctx context.Context, n *domain.Note) error {
	return s.dbExec(ctx, func(tx *sql.Tx) error {
		// Storage-level guard: a duplicate id returns the domain sentinel so
		// every adapter behaves identically. Writes are serialized (single
		// connection + tx), so the check is race-free in practice.
		var one int
		err := tx.QueryRowContext(ctx, `SELECT 1 FROM notes WHERE id = ?`, n.ID).Scan(&one)
		if err == nil {
			return fmt.Errorf("%w: %s", domain.ErrDuplicateNote, n.ID)
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		_, err = tx.ExecContext(ctx, `
			INSERT INTO notes (id, type, title, body, tags, task_status,
				task_importance, task_effort_min, task_due_at, task_recurrence,
				privacy, preferred_parent, created_at, updated_at, deleted_at)
			VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			n.ID, string(n.Type), n.Title, n.Body, marshalTags(n.Tags),
			taskCols(n.Task, 0), taskCols(n.Task, 1), taskCols(n.Task, 2), taskCols(n.Task, 3), taskCols(n.Task, 4),
			string(n.Privacy), n.PreferredParent,
			timeRFC3339(n.CreatedAt), timeRFC3339(n.UpdatedAt), timePtrRFC3339(n.DeletedAt),
		)
		if err != nil {
			return err
		}
		// Keep the FTS index in sync (a deleted-looking create is never
		// indexed; SoftDelete removes rows instead).
		if !n.IsDeleted() {
			_, err = tx.ExecContext(ctx,
				`INSERT INTO notes_fts (note_id, searchable) VALUES (?, ?)`,
				n.ID, searchableText(n.Title, n.Body, n.Tags))
		}
		return err
	})
}

// Get returns a note by id, including soft-deleted ones.
func (s *Store) Get(ctx context.Context, id string) (*domain.Note, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, type, title, body, tags, task_status, task_importance,
			task_effort_min, task_due_at, task_recurrence, privacy, preferred_parent,
			created_at, updated_at, deleted_at
		FROM notes WHERE id = ?`, id)
	n, err := scanNote(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("%w: %s", domain.ErrNotFound, id)
	}
	return n, err
}

// List returns notes matching the filter, ordered by created_at then id.
func (s *Store) List(ctx context.Context, f repository.NoteFilter) ([]*domain.Note, error) {
	where := []string{"1=1"}
	args := []any{}
	if !f.IncludeDeleted {
		where = append(where, "deleted_at IS NULL")
	}
	if len(f.Types) > 0 {
		qs := make([]string, 0, len(f.Types))
		for _, t := range f.Types {
			qs = append(qs, "?")
			args = append(args, string(t))
		}
		where = append(where, "type IN ("+strings.Join(qs, ",")+")")
	}
	if f.Tag != "" {
		// Tags are stored as a JSON array; LIKE matches the substring
		// including quotes so exact tags are required in practice.
		where = append(where, "tags LIKE ?")
		args = append(args, "%\""+f.Tag+"\"%")
	}
	if len(f.Statuses) > 0 {
		qs := make([]string, 0, len(f.Statuses))
		for _, st := range f.Statuses {
			qs = append(qs, "?")
			args = append(args, string(st))
		}
		where = append(where, "task_status IN ("+strings.Join(qs, ",")+")")
	}
	query := `
		SELECT id, type, title, body, tags, task_status, task_importance,
			task_effort_min, task_due_at, task_recurrence, privacy, preferred_parent,
			created_at, updated_at, deleted_at
		FROM notes WHERE ` + strings.Join(where, " AND ") + `
		ORDER BY created_at ASC, id ASC`
	if f.Limit > 0 {
		query += fmt.Sprintf(" LIMIT %d", f.Limit)
	}
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]*domain.Note, 0)
	for rows.Next() {
		n, err := scanNote(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// Update overwrites a note.
func (s *Store) Update(ctx context.Context, n *domain.Note) error {
	return s.dbExec(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `
			UPDATE notes SET type=?, title=?, body=?, tags=?, task_status=?,
				task_importance=?, task_effort_min=?, task_due_at=?, task_recurrence=?,
				privacy=?, preferred_parent=?, updated_at=?, deleted_at=?
			WHERE id=?`,
			string(n.Type), n.Title, n.Body, marshalTags(n.Tags),
			taskCols(n.Task, 0), taskCols(n.Task, 1), taskCols(n.Task, 2), taskCols(n.Task, 3), taskCols(n.Task, 4),
			string(n.Privacy), n.PreferredParent, timeRFC3339(n.UpdatedAt), timePtrRFC3339(n.DeletedAt),
			n.ID,
		)
		if err != nil {
			return err
		}
		affected, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if affected == 0 {
			return fmt.Errorf("%w: %s", domain.ErrNotFound, n.ID)
		}
		// Replace the FTS row so the index tracks the new content (a note
		// updated into deleted state is dropped instead of reindexed).
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM notes_fts WHERE note_id = ?`, n.ID); err != nil {
			return err
		}
		if !n.IsDeleted() {
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO notes_fts (note_id, searchable) VALUES (?, ?)`,
				n.ID, searchableText(n.Title, n.Body, n.Tags)); err != nil {
				return err
			}
		}
		return nil
	})
}

// SoftDelete marks a note deleted.
func (s *Store) SoftDelete(ctx context.Context, id string, at time.Time) error {
	return s.dbExec(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx,
			"UPDATE notes SET deleted_at=?, updated_at=? WHERE id=? AND deleted_at IS NULL",
			timeRFC3339(at), timeRFC3339(at), id)
		if err != nil {
			return err
		}
		affected, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if affected == 0 {
			// Either absent or already deleted. Distinguish: try a read.
			var exists int
			if err := tx.QueryRowContext(ctx,
				"SELECT 1 FROM notes WHERE id=?", id).Scan(&exists); err == sql.ErrNoRows {
				return fmt.Errorf("%w: %s", domain.ErrNotFound, id)
			}
		}
		// Soft-deleted notes are not searchable: drop the index row.
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM notes_fts WHERE note_id = ?`, id); err != nil {
			return err
		}
		return nil
	})
}

// Restore clears a soft delete inside one transaction and re-adds the note to
// the FTS index (its content is unchanged, but deletion had removed it).
// Restoring a live note is a no-op apart from reindexing.
func (s *Store) Restore(ctx context.Context, id string, at time.Time) error {
	return s.dbExec(ctx, func(tx *sql.Tx) error {
		var title, body, tags string
		err := tx.QueryRowContext(ctx,
			"SELECT title, body, tags FROM notes WHERE id = ?", id).Scan(&title, &body, &tags)
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%w: %s", domain.ErrNotFound, id)
		}
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			"UPDATE notes SET deleted_at=NULL, updated_at=? WHERE id=? AND deleted_at IS NOT NULL",
			timeRFC3339(at), id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM notes_fts WHERE note_id = ?`, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO notes_fts (note_id, searchable) VALUES (?, ?)`,
			id, searchableText(title, body, unmarshalTags(tags))); err != nil {
			return err
		}
		return nil
	})
}

// Search implements the full-text recall contract backed by the FTS5 index.
// Query terms (already tokenized by the domain) become quoted prefix
// matchers — `"ship"*` — combined with AND so every term must match. Live
// notes only, narrowed by the query's type and exact-tag filters, ordered
// deterministically (created_at asc, id asc). The query's Limit is not
// applied here: capping belongs to domain.RankSearchResults.
func (s *Store) Search(ctx context.Context, q domain.SearchQuery) ([]*domain.Note, error) {
	reqTags := q.RequiredTags()
	if len(q.Terms) == 0 && len(q.Types) == 0 && len(reqTags) == 0 && len(q.Statuses) == 0 && len(q.Privacies) == 0 {
		return nil, fmt.Errorf("%w: empty query", domain.ErrInvalidSearchQuery)
	}
	where := []string{"deleted_at IS NULL"}
	var args []any
	if len(q.Terms) > 0 {
		parts := make([]string, 0, len(q.Terms))
		for _, term := range q.Terms {
			// Terms are alphanumeric (domain.Tokenize), but quoting keeps any
			// future token that collides with FTS5 syntax a literal instead.
			parts = append(parts, `"`+term+`"*`)
		}
		where = append(where, `id IN (SELECT note_id FROM notes_fts WHERE notes_fts MATCH ?)`)
		args = append(args, strings.Join(parts, " AND "))
	}
	if len(q.Types) > 0 {
		qs := make([]string, 0, len(q.Types))
		for _, t := range q.Types {
			qs = append(qs, "?")
			args = append(args, string(t))
		}
		where = append(where, "type IN ("+strings.Join(qs, ",")+")")
	}
	for _, tag := range reqTags {
		where = append(where, "tags LIKE ?")
		args = append(args, "%\""+tag+"\"%")
	}
	if len(q.Statuses) > 0 {
		qs := make([]string, 0, len(q.Statuses))
		for _, st := range q.Statuses {
			qs = append(qs, "?")
			args = append(args, string(st))
		}
		where = append(where, "task_status IN ("+strings.Join(qs, ",")+")")
	}
	if len(q.Privacies) > 0 {
		qs := make([]string, 0, len(q.Privacies))
		for _, p := range q.Privacies {
			qs = append(qs, "?")
			args = append(args, string(p))
		}
		where = append(where, "privacy IN ("+strings.Join(qs, ",")+")")
	}
	query := `
		SELECT id, type, title, body, tags, task_status, task_importance,
			task_effort_min, task_due_at, task_recurrence, privacy, preferred_parent,
			created_at, updated_at, deleted_at
		FROM notes WHERE ` + strings.Join(where, " AND ") + `
		ORDER BY created_at ASC, id ASC`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]*domain.Note, 0)
	for rows.Next() {
		n, err := scanNote(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// Add stores a relation, guarding against duplicates via the primary key.
func (s *Store) Add(ctx context.Context, r domain.Relation) error {
	_, err := s.db.ExecContext(ctx,
		"INSERT INTO relations (from_id, to_id, kind) VALUES (?,?,?)",
		r.FromID, r.ToID, string(r.Kind))
	if err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed") {
		return fmt.Errorf("%w: %s %s %s", domain.ErrDuplicateRelation, r.FromID, r.Kind, r.ToID)
	}
	return err
}

// Remove deletes a relation. Idempotent.
func (s *Store) Remove(ctx context.Context, from, to string, kind domain.RelationKind) error {
	_, err := s.db.ExecContext(ctx,
		"DELETE FROM relations WHERE from_id=? AND to_id=? AND kind=?",
		from, to, string(kind))
	return err
}

// ListAll returns every relation, deterministically ordered.
func (s *Store) ListAll(ctx context.Context) ([]domain.Relation, error) {
	rows, err := s.db.QueryContext(ctx,
		"SELECT from_id, to_id, kind FROM relations ORDER BY from_id, kind, to_id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.Relation, 0)
	for rows.Next() {
		var r domain.Relation
		if err := rows.Scan(&r.FromID, &r.ToID, &r.Kind); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// dbExec runs fn inside a transaction and rolls back on error.
func (s *Store) dbExec(ctx context.Context, fn func(tx *sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

// CreateAttachment stores a new attachment.
func (s *Store) CreateAttachment(ctx context.Context, a *domain.Attachment) error {
	return s.dbExec(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO attachments (id, note_id, filename, mime, size,
				checksum, storage_key, privacy, scrubbed, width, height, meta,
				created_at, updated_at, deleted_at)
			VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			a.ID, a.NoteID, a.Filename, a.MIME, a.Size, a.Checksum, a.StorageKey,
			string(a.Privacy), boolInt(a.Scrubbed), a.Width, a.Height, marshalAttachmentMeta(a),
			timeRFC3339(a.CreatedAt), timeRFC3339(a.UpdatedAt), timePtrRFC3339(a.DeletedAt))
		return err
	})
}

// UpdateAttachment overwrites an attachment's metadata and blob keys.
func (s *Store) UpdateAttachment(ctx context.Context, a *domain.Attachment) error {
	return s.dbExec(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `
			UPDATE attachments SET note_id=?, filename=?, mime=?, size=?,
				checksum=?, storage_key=?, privacy=?, scrubbed=?, width=?,
				height=?, meta=?, updated_at=?, deleted_at=?
			WHERE id=?`,
			a.NoteID, a.Filename, a.MIME, a.Size, a.Checksum, a.StorageKey,
			string(a.Privacy), boolInt(a.Scrubbed), a.Width, a.Height,
			marshalAttachmentMeta(a), timeRFC3339(a.UpdatedAt), timePtrRFC3339(a.DeletedAt),
			a.ID)
		if err != nil {
			return err
		}
		affected, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if affected == 0 {
			return fmt.Errorf("%w: %s", domain.ErrNotFound, a.ID)
		}
		return nil
	})
}

// GetAttachment returns an attachment by id, including soft-deleted ones.
func (s *Store) GetAttachment(ctx context.Context, id string) (*domain.Attachment, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, note_id, filename, mime, size, checksum, storage_key,
			privacy, scrubbed, width, height, created_at, updated_at, deleted_at, meta
		FROM attachments WHERE id = ?`, id)
	a, err := scanAttachment(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("%w: %s", domain.ErrNotFound, id)
	}
	return a, err
}

// ListAttachments returns a note's attachments ordered by created_at then id,
// excluding soft-deleted ones unless IncludeDeleted is set.
func (s *Store) ListAttachments(ctx context.Context, noteID string, f repository.AttachmentFilter) ([]*domain.Attachment, error) {
	query := `
		SELECT a.id, a.note_id, a.filename, a.mime, a.size, a.checksum,
			a.storage_key, a.privacy, a.scrubbed, a.width, a.height,
			a.created_at, a.updated_at, a.deleted_at, a.meta
		FROM attachments a
		WHERE (a.note_id = ?
			OR EXISTS (SELECT 1 FROM attachment_links l
				WHERE l.attachment_id = a.id AND l.note_id = ?))`
	if !f.IncludeDeleted {
		query += " AND a.deleted_at IS NULL"
	}
	query += " ORDER BY a.created_at ASC, a.id ASC"
	rows, err := s.db.QueryContext(ctx, query, noteID, noteID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]*domain.Attachment, 0)
	for rows.Next() {
		a, err := scanAttachment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// DeleteAttachment softly deletes an attachment. Idempotent for repeats
// (an already-deleted attachment is left alone, not an error).
func (s *Store) DeleteAttachment(ctx context.Context, id string, at time.Time) error {
	return s.dbExec(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx,
			"UPDATE attachments SET deleted_at=?, updated_at=? WHERE id=? AND deleted_at IS NULL",
			timeRFC3339(at), timeRFC3339(at), id)
		if err != nil {
			return err
		}
		affected, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if affected == 0 {
			// Absent or already deleted. Distinguish: try a read.
			var exists int
			if err := tx.QueryRowContext(ctx,
				"SELECT 1 FROM attachments WHERE id=?", id).Scan(&exists); err == sql.ErrNoRows {
				return fmt.Errorf("%w: %s", domain.ErrNotFound, id)
			}
		}
		return nil
	})
}

// ListAllAttachments returns every attachment row — live and tombstoned —
// ordered by id ascending. Garbage collection plans over this snapshot.
func (s *Store) ListAllAttachments(ctx context.Context) ([]*domain.Attachment, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, note_id, filename, mime, size, checksum, storage_key,
			privacy, scrubbed, width, height, created_at, updated_at, deleted_at, meta
		FROM attachments ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]*domain.Attachment, 0)
	for rows.Next() {
		a, err := scanAttachment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// PurgeAttachments hard-deletes rows by id inside one transaction. Unknown
// ids are skipped (idempotent) — the purge policy lives in
// domain.GarbageCollect, not here.
func (s *Store) PurgeAttachments(ctx context.Context, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	return s.dbExec(ctx, func(tx *sql.Tx) error {
		placeholders := make([]string, len(ids))
		args := make([]any, len(ids))
		for i, id := range ids {
			placeholders[i] = "?"
			args[i] = id
		}
		in := "(" + strings.Join(placeholders, ",") + ")"
		if _, err := tx.ExecContext(ctx,
			"DELETE FROM attachment_links WHERE attachment_id IN "+in, args...); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx,
			"DELETE FROM attachments WHERE id IN "+in, args...)
		return err
	})
}

// LinkAttachment records explicit reuse of a stored attachment by a note.
// Idempotent: an existing link is left untouched (and keeps its timestamp).
func (s *Store) LinkAttachment(ctx context.Context, l domain.AttachmentLink) error {
	if err := l.Validate(); err != nil {
		return err
	}
	return s.dbExec(ctx, func(tx *sql.Tx) error {
		var deletedAt sql.NullString
		err := tx.QueryRowContext(ctx,
			"SELECT deleted_at FROM attachments WHERE id = ?", l.AttachmentID).Scan(&deletedAt)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && deletedAt.Valid) {
			return fmt.Errorf("%w: attachment %s", domain.ErrNotFound, l.AttachmentID)
		}
		if err != nil {
			return err
		}
		var noteDeleted sql.NullString
		err = tx.QueryRowContext(ctx,
			"SELECT deleted_at FROM notes WHERE id = ?", l.NoteID).Scan(&noteDeleted)
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%w: note %s", domain.ErrNotFound, l.NoteID)
		}
		if err != nil {
			return err
		}
		if noteDeleted.Valid {
			return fmt.Errorf("%w: %s", domain.ErrNoteDeleted, l.NoteID)
		}
		createdAt := l.CreatedAt
		if createdAt.IsZero() {
			createdAt = time.Now().UTC()
		}
		_, err = tx.ExecContext(ctx, `
			INSERT INTO attachment_links (attachment_id, note_id, created_at)
			VALUES (?,?,?)
			ON CONFLICT(attachment_id, note_id) DO NOTHING`,
			l.AttachmentID, l.NoteID, timeRFC3339(createdAt))
		return err
	})
}

// UnlinkAttachment removes an explicit link. Idempotent.
func (s *Store) UnlinkAttachment(ctx context.Context, attachmentID, noteID string) error {
	return s.dbExec(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx,
			"DELETE FROM attachment_links WHERE attachment_id = ? AND note_id = ?",
			attachmentID, noteID)
		return err
	})
}

// ListAttachmentLinks returns every explicit reuse edge, ordered by
// (attachment_id, note_id).
func (s *Store) ListAttachmentLinks(ctx context.Context) ([]domain.AttachmentLink, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT attachment_id, note_id, created_at
		FROM attachment_links ORDER BY attachment_id ASC, note_id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.AttachmentLink, 0)
	for rows.Next() {
		var attachmentID, noteID, createdAt string
		if err := rows.Scan(&attachmentID, &noteID, &createdAt); err != nil {
			return nil, err
		}
		ts := parseRFC3339(createdAt)
		out = append(out, domain.AttachmentLink{
			AttachmentID: attachmentID, NoteID: noteID, CreatedAt: ts,
		})
	}
	return out, rows.Err()
}

// UpsertCanvasNodes inserts or overwrites manual mind-map positions in one
// transaction. The whole batch is rejected if any node fails validation.
func (s *Store) UpsertCanvasNodes(ctx context.Context, nodes []domain.CanvasNode) error {
	if len(nodes) == 0 {
		return nil
	}
	for _, n := range nodes {
		if err := n.Validate(); err != nil {
			return err
		}
	}
	return s.dbExec(ctx, func(tx *sql.Tx) error {
		for _, n := range nodes {
			_, err := tx.ExecContext(ctx, `
				INSERT INTO canvas_nodes (kind, node_id, x, y, pinned, updated_at)
				VALUES (?,?,?,?,?,?)
				ON CONFLICT(kind, node_id) DO UPDATE SET
					x = excluded.x, y = excluded.y, pinned = excluded.pinned,
					updated_at = excluded.updated_at`,
				string(n.Kind), n.NodeID, n.X, n.Y, boolInt(n.Pinned), timeRFC3339(n.UpdatedAt))
			if err != nil {
				return err
			}
		}
		return nil
	})
}

// ListCanvasNodes returns every stored position, ordered by (kind, id).
func (s *Store) ListCanvasNodes(ctx context.Context) ([]domain.CanvasNode, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT kind, node_id, x, y, pinned, updated_at
		FROM canvas_nodes ORDER BY kind ASC, node_id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.CanvasNode, 0)
	for rows.Next() {
		var kind, nodeID, updatedAt string
		var x, y float64
		var pinned int
		if err := rows.Scan(&kind, &nodeID, &x, &y, &pinned, &updatedAt); err != nil {
			return nil, err
		}
		ts := parseRFC3339(updatedAt)
		out = append(out, domain.CanvasNode{
			Kind: domain.CanvasNodeKind(kind), NodeID: nodeID, X: x, Y: y,
			Pinned: pinned != 0, UpdatedAt: ts,
		})
	}
	return out, rows.Err()
}

func (s *Store) CreateInstance(ctx context.Context, in *domain.TaskInstance) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO task_instances (id, note_id, due_at, status, is_override,
			created_at, updated_at)
		VALUES (?,?,?,?,?,?,?)`,
		in.ID, in.NoteID, timeRFC3339(in.DueAt), string(in.Status), boolInt(in.Override),
		timeRFC3339(in.CreatedAt), timeRFC3339(in.UpdatedAt))
	if err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed") {
		return fmt.Errorf("instance %s already exists", in.ID)
	}
	return err
}

// GetInstance returns an instance by id.
func (s *Store) GetInstance(ctx context.Context, id string) (*domain.TaskInstance, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, note_id, due_at, status, is_override, created_at, updated_at
		FROM task_instances WHERE id = ?`, id)
	in, err := scanInstance(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("%w: %s", domain.ErrNotFound, id)
	}
	return in, err
}

// ListInstances returns a note's instances ordered by due then id.
func (s *Store) ListInstances(ctx context.Context, noteID string) ([]*domain.TaskInstance, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, note_id, due_at, status, is_override, created_at, updated_at
		FROM task_instances WHERE note_id = ?
		ORDER BY due_at ASC, id ASC`, noteID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanInstances(rows)
}

// ListActiveInstances returns every non-terminal instance, ordered by due then id.
func (s *Store) ListActiveInstances(ctx context.Context) ([]*domain.TaskInstance, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, note_id, due_at, status, is_override, created_at, updated_at
		FROM task_instances
		WHERE status IN ('pending','in_progress')
		ORDER BY due_at ASC, id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanInstances(rows)
}

// UpdateInstance overwrites an instance.
func (s *Store) UpdateInstance(ctx context.Context, in *domain.TaskInstance) error {
	res, err := s.db.ExecContext(ctx, `
		UPDATE task_instances SET note_id=?, due_at=?, status=?, is_override=?,
			created_at=?, updated_at=?
		WHERE id=?`,
		in.NoteID, timeRFC3339(in.DueAt), string(in.Status), boolInt(in.Override),
		timeRFC3339(in.CreatedAt), timeRFC3339(in.UpdatedAt), in.ID)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return fmt.Errorf("%w: %s", domain.ErrNotFound, in.ID)
	}
	return nil
}

// DeleteInstance removes an instance outright (template resync drops stale
// live instances this way; terminal history is never deleted).
func (s *Store) DeleteInstance(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM task_instances WHERE id = ?`, id)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return fmt.Errorf("%w: %s", domain.ErrNotFound, id)
	}
	return nil
}

// CreateExecution stores a new execution.
func (s *Store) CreateExecution(ctx context.Context, ex *domain.Execution) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO executions (id, note_id, status, effort_min, started_at,
			ended_at, created_at, updated_at)
		VALUES (?,?,?,?,?,?,?,?)`,
		ex.ID, ex.NoteID, string(ex.Status), ex.EffortMin,
		timeRFC3339(ex.StartedAt), timePtrRFC3339(ex.EndedAt),
		timeRFC3339(ex.CreatedAt), timeRFC3339(ex.UpdatedAt))
	if err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed") {
		return fmt.Errorf("execution %s already exists", ex.ID)
	}
	return err
}

// GetExecution returns an execution by id.
func (s *Store) GetExecution(ctx context.Context, id string) (*domain.Execution, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, note_id, status, effort_min, started_at, ended_at, created_at, updated_at
		FROM executions WHERE id = ?`, id)
	ex, err := scanExecution(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("%w: %s", domain.ErrNotFound, id)
	}
	return ex, err
}

// ListExecutions returns a note's executions ordered by started_at then id.
func (s *Store) ListExecutions(ctx context.Context, noteID string) ([]*domain.Execution, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, note_id, status, effort_min, started_at, ended_at, created_at, updated_at
		FROM executions WHERE note_id = ?
		ORDER BY started_at ASC, id ASC`, noteID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanExecutions(rows)
}

// ListAllExecutions returns every execution across notes (the scheduler's
// read-only statistics feed), ordered by started_at then id.
func (s *Store) ListAllExecutions(ctx context.Context) ([]*domain.Execution, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, note_id, status, effort_min, started_at, ended_at, created_at, updated_at
		FROM executions
		ORDER BY started_at ASC, id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanExecutions(rows)
}

// UpdateExecution overwrites an execution.
func (s *Store) UpdateExecution(ctx context.Context, ex *domain.Execution) error {
	res, err := s.db.ExecContext(ctx, `
		UPDATE executions SET note_id=?, status=?, effort_min=?, started_at=?,
			ended_at=?, created_at=?, updated_at=?
		WHERE id=?`,
		ex.NoteID, string(ex.Status), ex.EffortMin, timeRFC3339(ex.StartedAt),
		timePtrRFC3339(ex.EndedAt), timeRFC3339(ex.CreatedAt), timeRFC3339(ex.UpdatedAt), ex.ID)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return fmt.Errorf("%w: %s", domain.ErrNotFound, ex.ID)
	}
	return nil
}

// scanExecution reads an execution row from any Scanner (row or rows).
func scanExecution(s scanner) (*domain.Execution, error) {
	var (
		id, noteID, status, startedAt, createdAt, updatedAt string
		effortMin                                           int
		endedAt                                             sql.NullString
	)
	if err := s.Scan(&id, &noteID, &status, &effortMin, &startedAt,
		&endedAt, &createdAt, &updatedAt); err != nil {
		return nil, err
	}
	ex := &domain.Execution{
		ID: id, NoteID: noteID, Status: domain.ExecutionStatus(status),
		EffortMin: effortMin,
	}
	ex.StartedAt = parseRFC3339(startedAt)
	ex.CreatedAt = parseRFC3339(createdAt)
	ex.UpdatedAt = parseRFC3339(updatedAt)
	if endedAt.Valid {
		d := parseRFC3339(endedAt.String)
		ex.EndedAt = &d
	}
	return ex, nil
}

func scanExecutions(rows *sql.Rows) ([]*domain.Execution, error) {
	out := make([]*domain.Execution, 0)
	for rows.Next() {
		ex, err := scanExecution(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, ex)
	}
	return out, rows.Err()
}

// scanInstance reads an instance row from any Scanner (row or rows).
func scanInstance(s scanner) (*domain.TaskInstance, error) {
	var (
		id, noteID, dueAt, status, createdAt, updatedAt string
		isOverride                                      int
	)
	if err := s.Scan(&id, &noteID, &dueAt, &status, &isOverride, &createdAt, &updatedAt); err != nil {
		return nil, err
	}
	in := &domain.TaskInstance{
		ID: id, NoteID: noteID,
		DueAt: parseRFC3339(dueAt), Status: domain.TaskStatus(status),
		Override: isOverride != 0,
	}
	in.CreatedAt = parseRFC3339(createdAt)
	in.UpdatedAt = parseRFC3339(updatedAt)
	return in, nil
}

func scanInstances(rows *sql.Rows) ([]*domain.TaskInstance, error) {
	out := make([]*domain.TaskInstance, 0)
	for rows.Next() {
		in, err := scanInstance(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, in)
	}
	return out, rows.Err()
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// scanNote reads a note row from any Scanner (row or rows).
type scanner interface{ Scan(dest ...any) error }

func scanNote(s scanner) (*domain.Note, error) {
	var (
		id, typ, title, body, tags, privacy, preferred string
		createdAt, updatedAt                           string
		taskStatus                                     sql.NullString
		taskImportance, taskEffort                     sql.NullInt64
		taskDueAt, taskRecurrence                      sql.NullString
		deletedAt                                      sql.NullString
	)
	if err := s.Scan(&id, &typ, &title, &body, &tags, &taskStatus,
		&taskImportance, &taskEffort, &taskDueAt, &taskRecurrence, &privacy, &preferred,
		&createdAt, &updatedAt, &deletedAt); err != nil {
		return nil, err
	}
	n := &domain.Note{
		ID: id, Type: domain.NoteType(typ), Title: title, Body: body,
		Tags: unmarshalTags(tags), Privacy: domain.PrivacyScope(privacy),
		PreferredParent: preferred,
	}
	n.CreatedAt = parseRFC3339(createdAt)
	n.UpdatedAt = parseRFC3339(updatedAt)
	if deletedAt.Valid {
		d := parseRFC3339(deletedAt.String)
		n.DeletedAt = &d
	}
	if taskStatus.Valid {
		n.Task = &domain.TaskAttributes{
			Status:     domain.TaskStatus(taskStatus.String),
			Importance: int(taskImportance.Int64),
			EffortMin:  int(taskEffort.Int64),
		}
		if taskDueAt.Valid {
			d := parseRFC3339(taskDueAt.String)
			n.Task.DueAt = &d
		}
		if taskRecurrence.Valid {
			var r domain.Recurrence
			if err := json.Unmarshal([]byte(taskRecurrence.String), &r); err != nil {
				return nil, fmt.Errorf("bad task_recurrence %q: %w", taskRecurrence.String, err)
			}
			n.Task.Recurrence = &r
		}
	}
	return n, nil
}

// taskCols returns the nullable column value for index i of a TaskAttributes:
// 0 status, 1 importance, 2 effort, 3 due_at, 4 recurrence (JSON).
func taskCols(ta *domain.TaskAttributes, i int) any {
	if ta == nil {
		return nil
	}
	switch i {
	case 0:
		return string(ta.Status)
	case 1:
		return ta.Importance
	case 2:
		return ta.EffortMin
	case 3:
		return timePtrRFC3339(ta.DueAt)
	case 4:
		if ta.Recurrence == nil {
			return nil
		}
		b, err := json.Marshal(ta.Recurrence)
		if err != nil {
			return nil
		}
		return string(b)
	}
	return nil
}

// scanAttachment reads an attachment row from any Scanner (row or rows).
func scanAttachment(s scanner) (*domain.Attachment, error) {
	var (
		id, noteID, filename, mime, checksum, storageKey, privacy string
		size                                                      int64
		scrubbed, width, height                                   int
		createdAt, updatedAt                                      string
		deletedAt                                                 sql.NullString
		meta                                                      sql.NullString
	)
	if err := s.Scan(&id, &noteID, &filename, &mime, &size, &checksum,
		&storageKey, &privacy, &scrubbed, &width, &height, &createdAt, &updatedAt, &deletedAt, &meta); err != nil {
		return nil, err
	}
	m := unmarshalAttachmentMeta(meta.String)
	kind := m.Kind
	if kind == "" {
		kind = domain.AttachmentKindFile
	}
	a := &domain.Attachment{
		ID: id, NoteID: noteID, Kind: kind, Filename: filename, MIME: mime, Size: size,
		Checksum: checksum, StorageKey: storageKey, Privacy: domain.PrivacyScope(privacy),
		Scrubbed: scrubbed != 0, Width: width, Height: height,
		URL: m.URL, Provider: m.Provider, Title: m.Title, Description: m.Description,
		SiteName: m.SiteName, PreviewKey: m.PreviewKey, PreviewMIME: m.PreviewMIME,
		Geo: m.Geo, SourceKey: m.SourceKey, SourceMIME: m.SourceMIME,
	}
	a.CreatedAt = parseRFC3339(createdAt)
	a.UpdatedAt = parseRFC3339(updatedAt)
	if deletedAt.Valid {
		d := parseRFC3339(deletedAt.String)
		a.DeletedAt = &d
	}
	return a, nil
}

func marshalTags(tags []string) string {
	b, err := json.Marshal(tags)
	if err != nil {
		return "[]"
	}
	return string(b)
}

func unmarshalTags(raw string) []string {
	var tags []string
	if err := json.Unmarshal([]byte(raw), &tags); err != nil {
		return nil
	}
	return tags
}

type attachmentMeta struct {
	Kind        domain.AttachmentKind `json:"kind,omitempty"`
	URL         string                `json:"url,omitempty"`
	Provider    domain.LinkProvider   `json:"provider,omitempty"`
	Title       string                `json:"title,omitempty"`
	Description string                `json:"description,omitempty"`
	SiteName    string                `json:"site_name,omitempty"`
	PreviewKey  string                `json:"preview_key,omitempty"`
	PreviewMIME string                `json:"preview_mime,omitempty"`
	Geo         *domain.GeoPoint      `json:"geo,omitempty"`
	SourceKey   string                `json:"source_key,omitempty"`
	SourceMIME  string                `json:"source_mime,omitempty"`
}

func marshalAttachmentMeta(a *domain.Attachment) string {
	b, err := json.Marshal(attachmentMeta{
		Kind: a.Kind, URL: a.URL, Provider: a.Provider, Title: a.Title,
		Description: a.Description, SiteName: a.SiteName, PreviewKey: a.PreviewKey,
		PreviewMIME: a.PreviewMIME, Geo: a.Geo, SourceKey: a.SourceKey,
		SourceMIME: a.SourceMIME,
	})
	if err != nil {
		return ""
	}
	return string(b)
}

func unmarshalAttachmentMeta(raw string) attachmentMeta {
	var m attachmentMeta
	if raw == "" {
		return m
	}
	_ = json.Unmarshal([]byte(raw), &m)
	return m
}

func timeRFC3339(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

func timePtrRFC3339(t *time.Time) any {
	if t == nil {
		return nil
	}
	return timeRFC3339(*t)
}

func parseRFC3339(s string) time.Time {
	t, _ := time.Parse(time.RFC3339Nano, s)
	return t
}
