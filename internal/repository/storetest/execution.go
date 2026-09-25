package storetest

import (
	"context"
	"errors"
	"testing"
	"time"

	"workoverlord/internal/domain"
	"workoverlord/internal/repository"
)

// CheckExecutions runs the execution-history storage contract against s.
func CheckExecutions(t *testing.T, s repository.Store) {
	ctx := context.Background()
	t.Helper()

	mkExec := func(id, noteID string, started time.Time) *domain.Execution {
		ex, err := domain.NewExecution(id, noteID, started)
		if err != nil {
			t.Fatalf("new execution: %v", err)
		}
		return ex
	}

	t.Run("ExecutionCreateAndGet", func(t *testing.T) {
		started := time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)
		ex := mkExec("ex-a1", "note-a", started)
		if err := s.CreateExecution(ctx, ex); err != nil {
			t.Fatalf("create: %v", err)
		}
		got, err := s.GetExecution(ctx, "ex-a1")
		if err != nil {
			t.Fatalf("get: %v", err)
		}
		if got.NoteID != "note-a" || got.Status != domain.ExecutionStatusOpen ||
			!got.StartedAt.Equal(started) {
			t.Fatalf("roundtrip mismatch: %+v", got)
		}
	})

	t.Run("ExecutionGetMissing", func(t *testing.T) {
		if _, err := s.GetExecution(ctx, "no-such-execution"); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("expected ErrNotFound, got %v", err)
		}
	})

	t.Run("ExecutionListByNote", func(t *testing.T) {
		// Fresh dedicated ids: the store may be shared with other subtests.
		at := func(day int) time.Time {
			return time.Date(2026, 10, day, 9, 0, 0, 0, time.UTC)
		}
		for _, ex := range []*domain.Execution{
			func() *domain.Execution {
				e := mkExec("ex-l2", "note-l", at(20))
				e.Status = domain.ExecutionStatusCancelled
				return e
			}(),
			mkExec("ex-l1", "note-l", at(10)),
			mkExec("ex-l3", "note-l", at(30)),
			mkExec("ex-lo", "note-other", at(5)),
		} {
			if err := s.CreateExecution(ctx, ex); err != nil {
				t.Fatal(err)
			}
		}
		got, err := s.ListExecutions(ctx, "note-l")
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 3 {
			t.Fatalf("expected 3 executions, got %d", len(got))
		}
		for i, want := range []string{"ex-l1", "ex-l2", "ex-l3"} {
			if got[i].ID != want {
				t.Fatalf("ListExecutions must order by started_at asc: got %s at %d want %s", got[i].ID, i, want)
			}
		}
		// Terminal records stay in the history.
		if got[1].Status != domain.ExecutionStatusCancelled {
			t.Fatalf("terminal execution must stay in the list")
		}
		// A note with no executions returns a non-nil empty slice.
		empty, err := s.ListExecutions(ctx, "no-notes")
		if err != nil {
			t.Fatal(err)
		}
		if empty == nil || len(empty) != 0 {
			t.Fatalf("ListExecutions must return a non-nil empty slice, got %#v", empty)
		}
	})

	t.Run("ExecutionListAll", func(t *testing.T) {
		at := func(day int) time.Time {
			return time.Date(2026, 11, day, 9, 0, 0, 0, time.UTC)
		}
		for _, ex := range []*domain.Execution{
			mkExec("ex-all-b1", "nb", at(2)),
			mkExec("ex-all-a1", "na", at(1)),
			mkExec("ex-all-a2", "na", at(1)),
		} {
			if err := s.CreateExecution(ctx, ex); err != nil {
				t.Fatal(err)
			}
		}
		got, err := s.ListAllExecutions(ctx)
		if err != nil {
			t.Fatal(err)
		}
		ids := execIDs(got)
		for _, want := range []string{"ex-all-b1", "ex-all-a1", "ex-all-a2"} {
			if !containsID(ids, want) {
				t.Fatalf("ListAllExecutions must include %s, got %v", want, ids)
			}
		}
		// Deterministic relative order across the whole store: started_at asc,
		// ties by id. The store may hold executions from earlier subtests, so
		// only the relative order of this subtest's ids is asserted.
		var pos []string
		for _, id := range ids {
			if id == "ex-all-a1" || id == "ex-all-a2" || id == "ex-all-b1" {
				pos = append(pos, id)
			}
		}
		if len(pos) != 3 || pos[0] != "ex-all-a1" || pos[1] != "ex-all-a2" || pos[2] != "ex-all-b1" {
			t.Fatalf("ListAllExecutions must keep started_at asc then id order: %v", pos)
		}
	})

	t.Run("ExecutionUpdatePersists", func(t *testing.T) {
		started := time.Date(2026, 10, 2, 9, 0, 0, 0, time.UTC)
		ex := mkExec("ex-u1", "note-u", started)
		if err := s.CreateExecution(ctx, ex); err != nil {
			t.Fatal(err)
		}
		doneAt := started.Add(time.Hour)
		if err := ex.Close(domain.ExecutionStatusDone, 45, doneAt); err != nil {
			t.Fatalf("close: %v", err)
		}
		if err := s.UpdateExecution(ctx, ex); err != nil {
			t.Fatalf("update: %v", err)
		}
		got, _ := s.GetExecution(ctx, "ex-u1")
		if got.Status != domain.ExecutionStatusDone || got.EffortMin != 45 ||
			got.EndedAt == nil || !got.EndedAt.Equal(doneAt) {
			t.Fatalf("update not persisted: %+v", got)
		}
		// A reopen clears the end time on the stored record too. Only a
		// deferred execution can come back to open.
		def := mkExec("ex-u2", "note-u", started.Add(2*time.Hour))
		if err := s.CreateExecution(ctx, def); err != nil {
			t.Fatal(err)
		}
		diffAt := started.Add(3 * time.Hour)
		if err := def.Close(domain.ExecutionStatusDeferred, 20, diffAt); err != nil {
			t.Fatalf("defer: %v", err)
		}
		if err := s.UpdateExecution(ctx, def); err != nil {
			t.Fatalf("update: %v", err)
		}
		re, _ := s.GetExecution(ctx, "ex-u2")
		if err := re.Reopen(diffAt.Add(24 * time.Hour)); err != nil {
			t.Fatalf("reopen: %v", err)
		}
		if err := s.UpdateExecution(ctx, re); err != nil {
			t.Fatalf("update after reopen: %v", err)
		}
		final, _ := s.GetExecution(ctx, "ex-u2")
		if final.Status != domain.ExecutionStatusOpen || final.EndedAt != nil {
			t.Fatalf("reopen not persisted: %+v", final)
		}
	})

	t.Run("ExecutionUpdateMissing", func(t *testing.T) {
		started := time.Date(2026, 10, 2, 9, 0, 0, 0, time.UTC)
		if err := s.UpdateExecution(ctx, mkExec("ghost", "note", started)); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("expected ErrNotFound, got %v", err)
		}
	})
}

func execIDs(execs []*domain.Execution) []string {
	out := make([]string, len(execs))
	for i, ex := range execs {
		out[i] = ex.ID
	}
	return out
}
