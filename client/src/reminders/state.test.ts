import { describe, expect, test } from "vitest";
import type { Reminder } from "../api/types";
import {
  NOTIFY_LEAD_MINUTES,
  SNOOZE_MINUTES,
  dueForNotification,
  emptyReminderState,
  formatReminderDue,
  parseReminderState,
  pruneReminderState,
  reminderNotification,
  reminderStateEqual,
  reminderTick,
  snoozeReminder,
  visibleReminders,
} from "./state";

const NOW = Date.parse("2026-09-24T12:00:00Z");

function reminder(id: string, dueOffsetMs: number, extra: Partial<Reminder> = {}): Reminder {
  return {
    key: `${id}@${dueOffsetMs}`,
    note_id: id,
    title: `Task ${id}`,
    status: "pending",
    due_at: new Date(NOW + dueOffsetMs).toISOString(),
    overdue: dueOffsetMs <= 0,
    minutes_until_due: Math.floor(dueOffsetMs / 60000),
    importance: 3,
    ...extra,
  };
}

describe("reminder notification state", () => {
  test("parses stored state defensively and defaults invalid payloads to empty", () => {
    expect(parseReminderState(null)).toEqual(emptyReminderState());
    expect(parseReminderState("not json")).toEqual(emptyReminderState());
    expect(parseReminderState('{"snoozed":"x","notified":[]}')).toEqual(emptyReminderState());
    const parsed = parseReminderState(
      JSON.stringify({
        snoozed: { a: NOW + 1000, bad: "soon", nan: null },
        notified: { b: NOW - 5, negative: -1 },
      }),
    );
    expect(parsed.snoozed).toEqual({ a: NOW + 1000 });
    expect(parsed.notified).toEqual({ b: NOW - 5 });
  });

  test("prunes expired snoozes and keys no longer returned by the server", () => {
    const active = reminder("a", 30 * 60_000);
    const state = {
      snoozed: { [active.key]: NOW + 60_000, expired: NOW - 1, stale: NOW + 60_000 },
      notified: { [active.key]: NOW - 10, gone: NOW - 10 },
    };
    const pruned = pruneReminderState(state, NOW, [active]);
    expect(pruned.snoozed).toEqual({ [active.key]: NOW + 60_000 });
    expect(pruned.notified).toEqual({ [active.key]: NOW - 10 });
  });

  test("visible reminders hide snoozed rows until the snooze expires", () => {
    const a = reminder("a", 10 * 60_000);
    const b = reminder("b", 20 * 60_000);
    const snoozed = snoozeReminder(emptyReminderState(), a.key, NOW);
    expect(snoozed.snoozed[a.key]).toBe(NOW + SNOOZE_MINUTES * 60_000);
    expect(visibleReminders([a, b], snoozed, NOW).map((r) => r.note_id)).toEqual(["b"]);
    expect(visibleReminders([a, b], snoozed, NOW + SNOOZE_MINUTES * 60_000 + 1).map((r) => r.note_id)).toEqual(["a", "b"]);
  });

  test("tick notifies only due/soon unsnoozed reminders once and marks them notified", () => {
    const overdue = reminder("late", -5 * 60_000);
    const soon = reminder("soon", NOTIFY_LEAD_MINUTES * 60_000);
    const later = reminder("later", 60 * 60_000);
    const stored = markNotifiedForTest(overdue.key);
    const first = reminderTick([overdue, soon, later], stored, NOW, true);
    expect(first.toNotify.map((r) => r.note_id)).toEqual(["soon"]);
    expect(first.state.notified[soon.key]).toBe(NOW);
    expect(first.state.notified[overdue.key]).toBe(NOW - 1);

    const second = reminderTick([overdue, soon, later], first.state, NOW + 1000, true);
    expect(second.toNotify).toEqual([]);
    expect(reminderStateEqual(first.state, second.state)).toBe(true);

    // Without permission nothing is marked, so enabling later still notifies.
    const blocked = reminderTick([overdue, soon], emptyReminderState(), NOW, false);
    expect(blocked.toNotify).toEqual([]);
    expect(blocked.state).toEqual(emptyReminderState());
    expect(dueForNotification([overdue, soon, later], emptyReminderState(), NOW).map((r) => r.note_id)).toEqual(["late", "soon"]);
  });

  test("snooze clears notified so the reminder fires again after snooze expiry", () => {
    const due = reminder("a", -60_000);
    const first = reminderTick([due], emptyReminderState(), NOW, true);
    expect(first.toNotify).toHaveLength(1);
    const snoozed = snoozeReminder(first.state, due.key, NOW);
    expect(snoozed.notified[due.key]).toBeUndefined();
    expect(reminderTick([due], snoozed, NOW + 60_000, true).toNotify).toEqual([]);
    const after = reminderTick([due], snoozed, NOW + SNOOZE_MINUTES * 60_000 + 1, true);
    expect(after.toNotify.map((r) => r.key)).toEqual([due.key]);
    expect(after.state.snoozed[due.key]).toBeUndefined();
  });

  test("formats due labels and notification copy", () => {
    expect(formatReminderDue(reminder("a", -2 * 60 * 60_000), NOW)).toBe("2h overdue");
    expect(formatReminderDue(reminder("b", -5 * 60_000), NOW)).toBe("5m overdue");
    expect(formatReminderDue(reminder("c", 30_000), NOW)).toBe("due now");
    expect(formatReminderDue(reminder("d", 30 * 60_000), NOW)).toBe("in 30m");
    expect(formatReminderDue(reminder("e", 2 * 60 * 60_000), NOW)).toBe("in 2h");
    const note = reminderNotification(
      reminder("f", -10 * 60_000, { title: "Ship release", blocked: true, tags: ["ops"] }),
    );
    expect(note.title).toBe("Overdue: Ship release");
    expect(note.body).toContain("Blocked by open dependencies");
    expect(note.body).toContain("#ops");
    const upcoming = reminderNotification(reminder("g", 10 * 60_000, { title: "Review PR" }));
    expect(upcoming.title).toBe("Due soon: Review PR");
  });
});

function markNotifiedForTest(key: string) {
  const state = emptyReminderState();
  state.notified[key] = NOW - 1;
  return state;
}
