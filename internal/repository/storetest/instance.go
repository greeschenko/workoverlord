package storetest

import (
	"context"
	"errors"
	"testing"
	"time"

	"workoverlord/internal/domain"
	"workoverlord/internal/repository"
)

// CheckInstances runs the task-instance storage contract against s.
func CheckInstances(t *testing.T, s repository.Store) {
	ctx := context.Background()
	t.Helper()

	mkInstance := func(id, noteID string, due time.Time, st domain.TaskStatus) *domain.TaskInstance {
		in, err := domain.NewTaskInstance(id, noteID, due)
		if err != nil {
			t.Fatalf("new instance: %v", err)
		}
		in.Status = st
		return in
	}

	t.Run("InstanceCreateAndGet", func(t *testing.T) {
		due := time.Date(2026, 9, 28, 9, 0, 0, 0, time.UTC)
		in := mkInstance("in-a1", "note-a", due, domain.TaskStatusPending)
		in.Override = true
		if err := s.CreateInstance(ctx, in); err != nil {
			t.Fatalf("create: %v", err)
		}
		got, err := s.GetInstance(ctx, "in-a1")
		if err != nil {
			t.Fatalf("get: %v", err)
		}
		if got.NoteID != "note-a" || !got.DueAt.Equal(due) || got.Status != domain.TaskStatusPending ||
			!got.Override {
			t.Fatalf("roundtrip mismatch: %+v", got)
		}
	})

	t.Run("InstanceGetMissing", func(t *testing.T) {
		if _, err := s.GetInstance(ctx, "no-such-instance"); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("expected ErrNotFound, got %v", err)
		}
	})

	t.Run("InstanceListByNote", func(t *testing.T) {
		// Fresh dedicated ids: the store may be shared with other subtests.
		at := func(day int) time.Time {
			return time.Date(2026, 9, day, 9, 0, 0, 0, time.UTC)
		}
		for _, in := range []*domain.TaskInstance{
			mkInstance("in-l3", "note-l", at(30), domain.TaskStatusDone),
			mkInstance("in-l1", "note-l", at(10), domain.TaskStatusInProgress),
			mkInstance("in-l2", "note-l", at(20), domain.TaskStatusPending),
			mkInstance("in-o1", "note-other", at(5), domain.TaskStatusPending),
		} {
			if err := s.CreateInstance(ctx, in); err != nil {
				t.Fatal(err)
			}
		}
		got, err := s.ListInstances(ctx, "note-l")
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 3 {
			t.Fatalf("expected 3 instances, got %d", len(got))
		}
		for i, want := range []string{"in-l1", "in-l2", "in-l3"} {
			if got[i].ID != want {
				t.Fatalf("ListInstances must order by due asc: got %s at %d want %s", got[i].ID, i, want)
			}
		}
		// Terminal instances stay listed (series history holds its slot).
		if got[2].Status != domain.TaskStatusDone {
			t.Fatalf("terminal instance must stay in the list")
		}
		// A note with no instances returns a non-nil empty slice.
		empty, err := s.ListInstances(ctx, "no-notes")
		if err != nil {
			t.Fatal(err)
		}
		if empty == nil || len(empty) != 0 {
			t.Fatalf("ListInstances must return a non-nil empty slice, got %#v", empty)
		}
	})

	t.Run("InstanceListActive", func(t *testing.T) {
		at := func(day int) time.Time {
			return time.Date(2026, 10, day, 9, 0, 0, 0, time.UTC)
		}
		for _, in := range []*domain.TaskInstance{
			mkInstance("ia-p1", "na", at(15), domain.TaskStatusPending),
			mkInstance("ia-i1", "na", at(1), domain.TaskStatusInProgress),
			mkInstance("ia-d1", "na", at(2), domain.TaskStatusDone),
			mkInstance("ia-c1", "na", at(3), domain.TaskStatusCancelled),
			mkInstance("ia-p2", "nb", at(30), domain.TaskStatusPending),
		} {
			if err := s.CreateInstance(ctx, in); err != nil {
				t.Fatal(err)
			}
		}
		got, err := s.ListActiveInstances(ctx)
		if err != nil {
			t.Fatal(err)
		}
		ids := ids(got)
		for _, want := range []string{"ia-i1", "ia-p1", "ia-p2"} {
			if !containsID(ids, want) {
				t.Fatalf("active list must include %s, got %v", want, ids)
			}
		}
		for _, absent := range []string{"ia-d1", "ia-c1"} {
			if containsID(ids, absent) {
				t.Fatalf("active list must exclude terminal %s, got %v", absent, ids)
			}
		}
		// Deterministic order across the whole store: due asc, ties by id.
		var pos []string
		for _, id := range ids {
			switch id {
			case "ia-i1", "ia-p1", "ia-p2":
				pos = append(pos, id)
			}
		}
		if len(pos) != 3 || pos[0] != "ia-i1" || pos[1] != "ia-p1" || pos[2] != "ia-p2" {
			t.Fatalf("active instances must keep due-asc order: %v", ids)
		}
	})

	t.Run("InstanceUpdatePersists", func(t *testing.T) {
		due := time.Date(2026, 10, 10, 9, 0, 0, 0, time.UTC)
		in := mkInstance("in-u1", "note-u", due, domain.TaskStatusPending)
		if err := s.CreateInstance(ctx, in); err != nil {
			t.Fatal(err)
		}
		in.Status = domain.TaskStatusInProgress
		in.Override = true
		in.DueAt = due.Add(24 * time.Hour)
		if err := s.UpdateInstance(ctx, in); err != nil {
			t.Fatalf("update: %v", err)
		}
		got, _ := s.GetInstance(ctx, "in-u1")
		if got.Status != domain.TaskStatusInProgress || !got.Override || !got.DueAt.Equal(due.Add(24*time.Hour)) {
			t.Fatalf("update not persisted: %+v", got)
		}
	})

	t.Run("InstanceUpdateMissing", func(t *testing.T) {
		due := time.Date(2026, 10, 10, 9, 0, 0, 0, time.UTC)
		if err := s.UpdateInstance(ctx, mkInstance("ghost", "note", due, domain.TaskStatusPending)); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("expected ErrNotFound, got %v", err)
		}
	})

	t.Run("InstanceDelete", func(t *testing.T) {
		due := time.Date(2026, 10, 11, 9, 0, 0, 0, time.UTC)
		in := mkInstance("in-d1", "note-d", due, domain.TaskStatusPending)
		if err := s.CreateInstance(ctx, in); err != nil {
			t.Fatal(err)
		}
		if err := s.DeleteInstance(ctx, "in-d1"); err != nil {
			t.Fatalf("delete: %v", err)
		}
		if _, err := s.GetInstance(ctx, "in-d1"); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("deleted instance must be gone, got %v", err)
		}
		if err := s.DeleteInstance(ctx, "in-d1"); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("deleting a missing instance must fail with ErrNotFound, got %v", err)
		}
	})
}

func ids(ins []*domain.TaskInstance) []string {
	out := make([]string, len(ins))
	for i, in := range ins {
		out[i] = in.ID
	}
	return out
}

func containsID(ids []string, want string) bool {
	for _, id := range ids {
		if id == want {
			return true
		}
	}
	return false
}
