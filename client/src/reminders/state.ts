// Client-side reminder state: snoozes and notification dedupe are local to
// this browser (the server projection stays pure/read-only). Everything here
// is pure so the timing and dedupe rules are unit-testable without a DOM.

import type { Reminder } from "../api/types";

export interface ReminderState {
  /** reminder key -> epoch ms until which it is snoozed */
  snoozed: Record<string, number>;
  /** reminder key -> epoch ms when the browser notification was shown */
  notified: Record<string, number>;
}

export const REMINDER_STATE_KEY = "workoverlord.reminders.v1";
export const SNOOZE_MINUTES = 15;
export const NOTIFY_LEAD_MINUTES = 15;
const MINUTE_MS = 60_000;

export function emptyReminderState(): ReminderState {
  return { snoozed: {}, notified: {} };
}

function parseTimeMap(value: unknown): Record<string, number> {
  if (!value || typeof value !== "object" || Array.isArray(value)) return {};
  const out: Record<string, number> = {};
  for (const [key, raw] of Object.entries(value as Record<string, unknown>)) {
    if (typeof raw === "number" && Number.isFinite(raw) && raw > 0) {
      out[key] = raw;
    }
  }
  return out;
}

export function parseReminderState(raw: string | null): ReminderState {
  if (!raw) return emptyReminderState();
  try {
    const parsed: unknown = JSON.parse(raw);
    if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) {
      return emptyReminderState();
    }
    const obj = parsed as Record<string, unknown>;
    return {
      snoozed: parseTimeMap(obj.snoozed),
      notified: parseTimeMap(obj.notified),
    };
  } catch {
    return emptyReminderState();
  }
}

export function loadReminderState(storage?: Pick<Storage, "getItem">): ReminderState {
  try {
    const store = storage ?? window.localStorage;
    return parseReminderState(store.getItem(REMINDER_STATE_KEY));
  } catch {
    return emptyReminderState();
  }
}

export function saveReminderState(
  state: ReminderState,
  storage?: Pick<Storage, "setItem">,
): void {
  try {
    const store = storage ?? window.localStorage;
    store.setItem(REMINDER_STATE_KEY, JSON.stringify(state));
  } catch {
    // Storage may be unavailable (private mode); reminders still work in-memory.
  }
}

export function reminderStateEqual(a: ReminderState, b: ReminderState): boolean {
  const equalMap = (x: Record<string, number>, y: Record<string, number>): boolean => {
    const xKeys = Object.keys(x);
    const yKeys = Object.keys(y);
    if (xKeys.length !== yKeys.length) return false;
    return xKeys.every((key) => y[key] === x[key]);
  };
  return equalMap(a.snoozed, b.snoozed) && equalMap(a.notified, b.notified);
}

// pruneReminderState drops expired snoozes and entries for reminders that are
// no longer returned by the server (task completed, deleted, moved outside the
// horizon), keeping localStorage bounded.
export function pruneReminderState(
  state: ReminderState,
  now: number,
  reminders: Reminder[],
): ReminderState {
  const keys = new Set(reminders.map((r) => r.key));
  const snoozed: Record<string, number> = {};
  for (const [key, until] of Object.entries(state.snoozed)) {
    if (keys.has(key) && until > now) snoozed[key] = until;
  }
  const notified: Record<string, number> = {};
  for (const [key, at] of Object.entries(state.notified)) {
    if (keys.has(key)) notified[key] = at;
  }
  return { snoozed, notified };
}

export function visibleReminders(
  reminders: Reminder[],
  state: ReminderState,
  now: number,
): Reminder[] {
  return reminders.filter((r) => (state.snoozed[r.key] ?? 0) <= now);
}

export function dueForNotification(
  reminders: Reminder[],
  state: ReminderState,
  now: number,
): Reminder[] {
  const cutoff = now + NOTIFY_LEAD_MINUTES * MINUTE_MS;
  return reminders.filter((r) => {
    if ((state.snoozed[r.key] ?? 0) > now) return false;
    if (state.notified[r.key] !== undefined) return false;
    const due = Date.parse(r.due_at);
    return Number.isFinite(due) && due <= cutoff;
  });
}

export function markNotified(state: ReminderState, key: string, now: number): ReminderState {
  return {
    snoozed: { ...state.snoozed },
    notified: { ...state.notified, [key]: now },
  };
}

export function snoozeReminder(
  state: ReminderState,
  key: string,
  now: number,
  minutes = SNOOZE_MINUTES,
): ReminderState {
  const notified = { ...state.notified };
  delete notified[key];
  return {
    snoozed: { ...state.snoozed, [key]: now + minutes * MINUTE_MS },
    notified,
  };
}

export interface ReminderTick {
  state: ReminderState;
  toNotify: Reminder[];
}

// reminderTick is one evaluation pass: prune state, collect due/soon
// unsnoozed reminders that have not been notified, and mark them notified only
// when a browser notification can actually be shown.
export function reminderTick(
  reminders: Reminder[],
  state: ReminderState,
  now: number,
  canNotify: boolean,
): ReminderTick {
  const pruned = pruneReminderState(state, now, reminders);
  const toNotify = canNotify ? dueForNotification(reminders, pruned, now) : [];
  let next = pruned;
  for (const r of toNotify) next = markNotified(next, r.key, now);
  return { state: next, toNotify };
}

export function formatReminderDue(reminder: Reminder, now: number): string {
  const due = Date.parse(reminder.due_at);
  if (!Number.isFinite(due)) return "unknown due time";
  const diff = due - now;
  if (Math.abs(diff) < MINUTE_MS) return "due now";
  if (diff < 0) {
    const mins = Math.floor(-diff / MINUTE_MS);
    if (mins < 60) return `${mins}m overdue`;
    const hours = Math.floor(mins / 60);
    if (hours < 24) return `${hours}h overdue`;
    return `${Math.floor(hours / 24)}d overdue`;
  }
  const mins = Math.ceil(diff / MINUTE_MS);
  if (mins < 60) return `in ${mins}m`;
  const hours = Math.floor(diff / (60 * MINUTE_MS));
  if (hours < 24) return `in ${hours}h`;
  return `in ${Math.floor(hours / 24)}d`;
}

export function reminderNotification(reminder: Reminder): {
  title: string;
  body: string;
} {
  const title = `${reminder.overdue ? "Overdue" : "Due soon"}: ${reminder.title}`;
  const dueLabel = new Date(reminder.due_at).toLocaleString();
  const parts = [reminder.overdue ? `Was due ${dueLabel}` : `Due ${dueLabel}`];
  if (reminder.blocked) parts.push("Blocked by open dependencies");
  if (reminder.tags && reminder.tags.length > 0) {
    parts.push(reminder.tags.map((tag) => `#${tag}`).join(" "));
  }
  return { title, body: parts.join(" · ") };
}
