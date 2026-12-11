import { describe, expect, test } from "vitest";
import {
  elapsedMinutes,
  formToTask,
  formatElapsed,
  maskDateTimeInput,
  reasonLabel,
  scorePercent,
  taskToForm,
} from "./taskForm";

describe("task form conversion", () => {
  test("roundtrips a task without optional fields", () => {
    const form = taskToForm({
      status: "pending",
      importance: 3,
      effort_min: 0,
    });
    const result = formToTask(form);
    expect(result.error).toBeUndefined();
    expect(result.task).toEqual({
      status: "pending",
      importance: 3,
      effort_min: 0,
    });
  });

  test("omits due and recurrence to clear them in a full replacement", () => {
    const result = formToTask({
      status: "done",
      importance: 5,
      effortMin: 30,
      due: "",
      frequency: "",
      interval: 1,
    });
    expect(result.task).toEqual({ status: "done", importance: 5, effort_min: 30 });
  });

  test("rejects recurrence without a due anchor", () => {
    const result = formToTask({
      status: "pending",
      importance: 3,
      effortMin: 0,
      due: "",
      frequency: "weekly",
      interval: 1,
    });
    expect(result.error).toMatch(/due date/i);
  });

  test("rejects invalid importance, effort and interval", () => {
    expect(
      formToTask({ status: "pending", importance: 9, effortMin: 0, due: "", frequency: "", interval: 1 }).error,
    ).toMatch(/importance/i);
    expect(
      formToTask({ status: "pending", importance: 3, effortMin: -1, due: "", frequency: "", interval: 1 }).error,
    ).toMatch(/effort/i);
    expect(
      formToTask({ status: "pending", importance: 3, effortMin: 0, due: "", frequency: "daily", interval: 0 }).error,
    ).toMatch(/interval/i);
  });
});

describe("due input mask", () => {
  test("formats digits as YYYY-MM-DDTHH:MM and ignores extras", () => {
    expect(maskDateTimeInput("")).toBe("");
    expect(maskDateTimeInput("2026")).toBe("2026");
    expect(maskDateTimeInput("202612")).toBe("2026-12");
    expect(maskDateTimeInput("20261210")).toBe("2026-12-10");
    expect(maskDateTimeInput("2026121009")).toBe("2026-12-10T09");
    expect(maskDateTimeInput("202612100930")).toBe("2026-12-10T09:30");
    expect(maskDateTimeInput("2026/12/10 09:30")).toBe("2026-12-10T09:30");
    expect(maskDateTimeInput("2026121009309999")).toBe("2026-12-10T09:30");
  });
});

describe("scheduler display helpers", () => {  test("formats elapsed time and rounds effort up to at least a minute", () => {
    const start = "2026-12-10T10:00:00Z";
    expect(formatElapsed(start, Date.parse("2026-12-10T10:00:05Z"))).toBe("0:05");
    expect(formatElapsed(start, Date.parse("2026-12-10T11:02:03Z"))).toBe("1:02:03");
    expect(elapsedMinutes(start, Date.parse("2026-12-10T10:00:05Z"))).toBe(1);
    expect(elapsedMinutes(start, Date.parse("2026-12-10T10:12:00Z"))).toBe(12);
  });

  test("humanizes reasons and percentages", () => {
    expect(reasonLabel("near_deadline")).toBe("near deadline");
    expect(reasonLabel("custom_reason")).toBe("custom reason");
    expect(scorePercent(0.734)).toBe("73%");
  });
});
