package httpapi

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"workoverlord/internal/application"
	"workoverlord/internal/storage/memory"
)

func newReminderServer(t *testing.T, now time.Time) http.Handler {
	t.Helper()
	svc := application.New(memory.New(), memory.NewBlobStore(), application.WithClock(func() time.Time { return now }))
	return NewHandler(svc)
}

func TestRemindersEndpoint(t *testing.T) {
	now := time.Date(2026, 9, 24, 12, 0, 0, 0, time.UTC)
	h := newReminderServer(t, now)
	lateDue := now.Add(-5 * time.Minute).Format(time.RFC3339)
	soonDue := now.Add(30 * time.Minute).Format(time.RFC3339)
	farDue := now.Add(30 * time.Hour).Format(time.RFC3339)
	createNote(t, h, fmt.Sprintf(`{"type":"task","title":"Late task","tags":["ops"],"task":{"status":"pending","importance":4,"effort_min":10,"due_at":%q}}`, lateDue))
	createNote(t, h, fmt.Sprintf(`{"type":"task","title":"Soon task","task":{"status":"in_progress","importance":3,"effort_min":10,"due_at":%q}}`, soonDue))
	createNote(t, h, fmt.Sprintf(`{"type":"task","title":"Far task","task":{"status":"pending","importance":2,"effort_min":10,"due_at":%q}}`, farDue))
	createNote(t, h, `{"type":"task","title":"No due","task":{"status":"pending","importance":5,"effort_min":10}}`)

	rec, resp := do(t, h, "GET", "/api/v1/reminders", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status: %d body=%s", rec.Code, rec.Body.String())
	}
	reminders, ok := resp["reminders"].([]any)
	if !ok || len(reminders) != 2 {
		t.Fatalf("default reminders: %+v", resp)
	}
	first := reminders[0].(map[string]any)
	if first["title"] != "Late task" || first["overdue"] != true || first["minutes_until_due"].(float64) != -5 {
		t.Fatalf("late reminder: %+v", first)
	}
	if first["key"] == "" || first["note_id"] == "" || first["due_at"] != lateDue {
		t.Fatalf("late fields: %+v", first)
	}
	second := reminders[1].(map[string]any)
	if second["title"] != "Soon task" || second["overdue"] != false || second["status"] != "in_progress" {
		t.Fatalf("soon reminder: %+v", second)
	}
	if resp["within_minutes"].(float64) != 1440 || resp["generated_at"] != now.Format(time.RFC3339) {
		t.Fatalf("metadata: %+v", resp)
	}

	_, narrow := do(t, h, "GET", "/api/v1/reminders?within=10", "")
	if got := narrow["reminders"].([]any); len(got) != 1 || got[0].(map[string]any)["title"] != "Late task" {
		t.Fatalf("within=10 must keep only overdue tasks: %+v", got)
	}
	if narrow["within_minutes"].(float64) != 10 {
		t.Fatalf("narrow metadata: %+v", narrow)
	}
}

func TestRemindersEmptyAndBadQuery(t *testing.T) {
	now := time.Date(2026, 9, 24, 12, 0, 0, 0, time.UTC)
	h := newReminderServer(t, now)
	rec, _ := do(t, h, "GET", "/api/v1/reminders", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status: %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"reminders":[]`) {
		t.Fatalf("empty reminders must serialize as []: %s", rec.Body.String())
	}
	for _, path := range []string{"/api/v1/reminders?within=abc", "/api/v1/reminders?within=-1"} {
		rec, resp := do(t, h, "GET", path, "")
		if rec.Code != http.StatusBadRequest || errCode(t, resp) != "bad_request" {
			t.Fatalf("%s: expected 400 bad_request, got %d %+v", path, rec.Code, resp)
		}
	}
}
