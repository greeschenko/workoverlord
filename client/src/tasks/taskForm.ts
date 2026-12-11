import type { TaskAttributes } from "../api/types";

export interface TaskFormState {
  status: string;
  importance: number;
  effortMin: number;
  /** datetime-local value ("" = no due date). */
  due: string;
  /** "" = no recurrence. */
  frequency: "" | "daily" | "weekly" | "monthly";
  interval: number;
}

export function toLocalDateTime(iso?: string): string {
  if (!iso) return "";
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return "";
  const local = new Date(date.getTime() - date.getTimezoneOffset() * 60_000);
  return local.toISOString().slice(0, 16);
}

// Keeps the due field in one shape while typing: digits only, grouped as
// YYYY-MM-DDTHH:MM. Paste-friendly too, since separators are discarded.
export function maskDateTimeInput(raw: string): string {
  const digits = raw.replace(/\D/g, "").slice(0, 12);
  if (digits.length <= 4) return digits;
  if (digits.length <= 6) return `${digits.slice(0, 4)}-${digits.slice(4)}`;
  if (digits.length <= 8) return `${digits.slice(0, 4)}-${digits.slice(4, 6)}-${digits.slice(6)}`;
  if (digits.length <= 10) {
    return `${digits.slice(0, 4)}-${digits.slice(4, 6)}-${digits.slice(6, 8)}T${digits.slice(8)}`;
  }
  return `${digits.slice(0, 4)}-${digits.slice(4, 6)}-${digits.slice(6, 8)}T${digits.slice(8, 10)}:${digits.slice(10)}`;
}

export function taskToForm(task: TaskAttributes | undefined): TaskFormState {
  return {
    status: task?.status ?? "pending",
    importance: task?.importance ?? 3,
    effortMin: task?.effort_min ?? 0,
    due: toLocalDateTime(task?.due_at),
    frequency: task?.recurrence?.frequency ?? "",
    interval: task?.recurrence?.interval ?? 1,
  };
}

export function formToTask(form: TaskFormState): { task?: TaskAttributes; error?: string } {
  if (form.importance < 1 || form.importance > 5) {
    return { error: "Importance must be between 1 and 5." };
  }
  if (!Number.isFinite(form.effortMin) || form.effortMin < 0) {
    return { error: "Effort must be zero or more minutes." };
  }
  if (form.frequency !== "" && (!Number.isInteger(form.interval) || form.interval < 1)) {
    return { error: "Recurrence interval must be at least 1." };
  }
  if (form.frequency !== "" && form.due.trim() === "") {
    return { error: "A recurring task needs a due date." };
  }
  let dueAt: string | undefined;
  if (form.due.trim() !== "") {
    const date = new Date(form.due);
    if (Number.isNaN(date.getTime())) return { error: "Due date is invalid." };
    dueAt = date.toISOString();
  }
  return {
    task: {
      status: form.status,
      importance: form.importance,
      effort_min: form.effortMin,
      ...(dueAt ? { due_at: dueAt } : {}),
      ...(form.frequency !== ""
        ? { recurrence: { frequency: form.frequency, interval: form.interval } }
        : {}),
    },
  };
}

export function formatElapsed(startedAt: string, nowMs = Date.now()): string {
  const start = new Date(startedAt).getTime();
  if (Number.isNaN(start)) return "0:00";
  const total = Math.max(0, Math.floor((nowMs - start) / 1000));
  const hours = Math.floor(total / 3600);
  const minutes = Math.floor((total % 3600) / 60);
  const seconds = total % 60;
  return hours > 0
    ? `${hours}:${String(minutes).padStart(2, "0")}:${String(seconds).padStart(2, "0")}`
    : `${minutes}:${String(seconds).padStart(2, "0")}`;
}

export function elapsedMinutes(startedAt: string, nowMs = Date.now()): number {
  const start = new Date(startedAt).getTime();
  if (Number.isNaN(start)) return 1;
  return Math.max(1, Math.round((nowMs - start) / 60_000));
}

export const REASON_LABELS: Record<string, string> = {
  high_importance: "high importance",
  overdue: "overdue",
  near_deadline: "near deadline",
  unblocks: "unblocks work",
  goal_relevance: "goal relevance",
  effort_fit: "fits your time",
  observed_effort: "observed effort",
  deferred_pattern: "deferred before",
  no_priority_signals: "no strong signals",
  blocked: "blocked",
  wrong_context: "wrong context",
  not_actionable: "not actionable",
  no_current_instance: "no current occurrence",
};

export function reasonLabel(reason: string): string {
  return REASON_LABELS[reason] ?? reason.replaceAll("_", " ");
}

export function scorePercent(score: number): string {
  return `${Math.round(score * 100)}%`;
}
