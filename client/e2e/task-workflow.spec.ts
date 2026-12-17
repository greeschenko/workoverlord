import type { Execution, Note, TaskInstance } from "../src/api/types";
import { expect, test } from "./fixtures";
import {
  addRelation,
  cleanupPrefix,
  createNote,
  openApp,
  runPrefix,
  selectBySearch,
  setPositions,
} from "./helpers";

const P = runPrefix("Taskflow");
let ready: Note;
let blocked: Note;
let blocker: Note;
let editable: Note;
let executed: Note;
let recurring: Note;
let clearable: Note;
let demotable: Note;
let stuck: Note;
let goal: Note;
let goalChild: Note;
let formTask: Note;
let dateTask: Note;
let convertTask: Note;
let sessionTask: Note;
let deferTask: Note;

async function executions(
  api: Parameters<typeof createNote>[0],
  noteID: string,
): Promise<Execution[]> {
  const res = await api.get(`/api/v1/notes/${noteID}/executions`);
  expect(res.status()).toBe(200);
  return ((await res.json()) as { executions: Execution[] }).executions;
}

async function instances(
  api: Parameters<typeof createNote>[0],
  noteID: string,
): Promise<TaskInstance[]> {
  const res = await api.get(`/api/v1/notes/${noteID}/instances`);
  expect(res.status()).toBe(200);
  return ((await res.json()) as { instances: TaskInstance[] }).instances;
}

async function stored(api: Parameters<typeof createNote>[0], id: string): Promise<Note> {
  return (await (await api.get(`/api/v1/notes/${id}`)).json()) as Note;
}

test.describe("task workflow: now, attributes, executions, schedule, goal next", () => {
  test.beforeAll(async ({ api }) => {
    ready = await createNote(api, {
      title: `${P} ready task`,
      type: "task",
      tags: ["work"],
      task: { status: "pending", importance: 5, effort_min: 15 },
    });
    blocker = await createNote(api, {
      title: `${P} blocker task`,
      type: "task",
      tags: ["work"],
      task: { status: "pending", importance: 4, effort_min: 30 },
    });
    blocked = await createNote(api, {
      title: `${P} blocked task`,
      type: "task",
      tags: ["work"],
      task: { status: "pending", importance: 5, effort_min: 30 },
    });
    await addRelation(api, blocked.id, blocker.id, "depends_on");

    editable = await createNote(api, {
      title: `${P} editable task`,
      type: "task",
      task: { status: "pending", importance: 2, effort_min: 10 },
    });
    executed = await createNote(api, {
      title: `${P} executed task`,
      type: "task",
      task: { status: "pending", importance: 4, effort_min: 20 },
    });
    recurring = await createNote(api, {
      title: `${P} recurring task`,
      type: "task",
      task: {
        status: "pending",
        importance: 3,
        effort_min: 25,
        due_at: new Date(Date.now() + 7 * 86_400_000).toISOString(),
        recurrence: { frequency: "weekly", interval: 1 },
      },
    });
    clearable = await createNote(api, {
      title: `${P} clearable task`,
      type: "task",
      task: {
        status: "pending",
        importance: 3,
        effort_min: 25,
        due_at: new Date(Date.now() + 7 * 86_400_000).toISOString(),
        recurrence: { frequency: "weekly", interval: 1 },
      },
    });
    demotable = await createNote(api, {
      title: `${P} demotable task`,
      type: "task",
      task: { status: "in_progress", importance: 4, effort_min: 30 },
    });
    stuck = await createNote(api, {
      title: `${P} stuck task`,
      type: "task",
      task: { status: "pending", importance: 3, effort_min: 10 },
    });
    const stuckChild = await createNote(api, { title: `${P} stuck child` });
    await addRelation(api, stuckChild.id, stuck.id, "part_of");

    formTask = await createNote(api, {
      title: `${P} form task`,
      type: "task",
      task: { status: "pending", importance: 3, effort_min: 10 },
    });
    dateTask = await createNote(api, {
      title: `${P} date task`,
      type: "task",
      task: { status: "pending", importance: 3, effort_min: 10 },
    });
    convertTask = await createNote(api, {
      title: `${P} convert task`,
      type: "task",
      task: { status: "pending", importance: 3, effort_min: 10 },
    });
    sessionTask = await createNote(api, {
      title: `${P} session task`,
      type: "task",
      task: { status: "pending", importance: 3, effort_min: 10 },
    });
    deferTask = await createNote(api, {
      title: `${P} defer task`,
      type: "task",
      task: { status: "pending", importance: 3, effort_min: 10 },
    });

    goal = await createNote(api, { title: `${P} goal`, type: "goal" });
    goalChild = await createNote(api, {
      title: `${P} goal child`,
      type: "task",
      task: { status: "pending", importance: 4, effort_min: 20 },
    });
    await addRelation(api, goalChild.id, goal.id, "part_of");

    await setPositions(
      api,
      [ready, blocked, blocker, editable, executed, recurring, clearable, demotable, stuck, formTask, dateTask, convertTask, sessionTask, deferTask, goal, goalChild].map((note, i) => ({
        id: note.id,
        x: (i % 4) * 320 - 480,
        y: Math.floor(i / 4) * 280,
      })),
    );
  });

  test.afterAll(async ({ api }) => {
    await cleanupPrefix(api, P);
  });

  test("W opens the ranked now projection and selects a candidate", async ({ page }) => {
    await openApp(page);
    await page.keyboard.press("W");
    await expect(page.getByTestId("now-dialog")).toBeVisible();
    const candidate = page
      .getByTestId("now-candidate")
      .filter({ hasText: ready.title })
      .first();
    await expect(candidate).toBeVisible();
    await expect(candidate).toContainText("high importance");

    await candidate.click();
    await expect(page.getByTestId("now-dialog")).toHaveCount(0);
    await expect(page.getByTestId("panel-title")).toHaveText(ready.title);
    await expect(page.getByTestId("status-title")).toHaveText(ready.title);
  });

  test("the now projection explains blocked tasks", async ({ page }) => {
    await openApp(page);
    await page.keyboard.press("W");
    await expect(page.getByTestId("now-dialog")).toBeVisible();
    await page.getByTestId("now-excluded").locator("summary").click();
    await expect(page.getByTestId("now-excluded")).toContainText(blocked.title);
    await expect(page.getByTestId("now-excluded")).toContainText("blocked");
    await page.keyboard.press("Escape");
  });

  test("a on a non-task opens the type picker instead of doing nothing", async ({ page }) => {
    await openApp(page);
    await selectBySearch(page, goal.title);
    await page.keyboard.press("a");
    await expect(page.getByText(`Properties — ${goal.title}`)).toBeVisible();
    await page.keyboard.press("Escape");
  });

  test("the detail Task attrs action opens the editor", async ({ page }) => {
    await openApp(page);
    await selectBySearch(page, editable.title);
    await page.getByTestId("task-edit").click();
    await expect(page.getByTestId("task-dialog")).toBeVisible();
    await page.getByRole("button", { name: "Cancel" }).click();
  });

  test("a edits task attributes through a full replacement", async ({ page, api }) => {
    await openApp(page);
    await selectBySearch(page, editable.title);
    await page.keyboard.press("a");
    await expect(page.getByTestId("task-dialog")).toBeVisible();

    await page.getByRole("combobox", { name: /status/i }).click();
    await page.getByRole("option", { name: "in_progress" }).click();
    await page.getByLabel(/importance/i).fill("5");
    await page.getByLabel(/effort/i).fill("45");
    await page.getByTestId("task-save").click();

    await expect
      .poll(async () => {
        const note = await stored(api, editable.id);
        return `${note.task?.status}:${note.task?.importance}:${note.task?.effort_min}`;
      })
      .toBe("in_progress:5:45");
  });

  test("the task editor can clear due dates and recurrence", async ({ page, api }) => {
    await openApp(page);
    await selectBySearch(page, clearable.title);
    await page.keyboard.press("a");
    await expect(page.getByTestId("task-dialog")).toBeVisible();

    await page.getByTestId("task-due").fill("");
    await page.getByRole("combobox", { name: /recurrence/i }).click();
    await page.getByRole("option", { name: "none" }).click();
    await page.getByTestId("task-save").click();

    await expect
      .poll(async () => {
        const task = (await stored(api, clearable.id)).task;
        return task?.due_at === undefined && task?.recurrence === undefined;
      })
      .toBe(true);
  });

  test("Convert to info drops task attributes and undo restores them", async ({ page, api }) => {
    await openApp(page);
    await selectBySearch(page, demotable.title);
    await page.keyboard.press("a");
    await expect(page.getByTestId("task-dialog")).toBeVisible();

    await page.getByTestId("task-demote").click();
    await expect(page.getByTestId("task-demote-confirm")).toBeVisible();
    await page.getByTestId("task-demote-confirm").click();
    await expect(page.getByTestId("task-dialog")).toHaveCount(0);

    await expect
      .poll(async () => {
        const note = await stored(api, demotable.id);
        return `${note.type}:${note.task === undefined}`;
      })
      .toBe("info:true");
    await expect(page.getByTestId("panel-type")).toHaveText("type: info");

    await page.keyboard.press("u");
    await expect
      .poll(async () => {
        const note = await stored(api, demotable.id);
        return `${note.type}:${note.task?.status}:${note.task?.importance}:${note.task?.effort_min}`;
      })
      .toBe("task:in_progress:4:30");
  });

  test("Convert to info is blocked while the task has children", async ({ page, api }) => {
    await openApp(page);
    await selectBySearch(page, stuck.title);
    await page.keyboard.press("a");
    await page.getByTestId("task-demote").click();
    await page.getByTestId("task-demote-confirm").click();

    await expect(page.getByTestId("task-error")).toContainText(/children|dependents|demot/i);
    await expect(page.getByTestId("task-dialog")).toBeVisible();
    expect((await stored(api, stuck.id)).type).toBe("task");
  });

  test("the now list is keyboard-selectable", async ({ page }) => {
    await openApp(page);
    await page.keyboard.press("W");
    const list = page.getByTestId("now-list");
    await expect(list).toBeVisible();
    await expect(list).toBeFocused();
    const second = await page.getByTestId("now-candidate").nth(1).locator("p").first().innerText();
    await page.keyboard.press("j");
    await page.keyboard.press("Enter");
    await expect(page.getByTestId("now-dialog")).toHaveCount(0);
    await expect(page.getByTestId("panel-title")).toHaveText(second);
  });

  test("task form supports j/k rows, h/l/H/L values and Ctrl+Enter", async ({ page, api }) => {
    await openApp(page);
    await selectBySearch(page, formTask.title);
    await page.keyboard.press("a");
    const form = page.getByRole("group", { name: "Task attributes" });
    await expect(form).toBeVisible();
    await form.focus();

    await page.keyboard.press("j"); // importance
    await page.keyboard.press("l");
    await page.keyboard.press("j"); // effort
    await page.keyboard.press("L"); // +60
    await page.keyboard.press("Control+Enter");

    await expect
      .poll(async () => {
        const task = (await stored(api, formTask.id)).task;
        return `${task?.importance}:${task?.effort_min}`;
      })
      .toBe("4:70");
  });

  test("masked due supports t/T/w/c quick actions", async ({ page, api }) => {
    await openApp(page);
    await selectBySearch(page, dateTask.title);
    await page.keyboard.press("a");
    const form = page.getByRole("group", { name: "Task attributes" });
    await form.focus();
    await page.keyboard.press("j");
    await page.keyboard.press("j");
    await page.keyboard.press("j"); // due

    await page.keyboard.press("t");
    const today = await page.getByTestId("task-due").inputValue();
    expect(today).toMatch(/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}$/);

    await page.keyboard.press("w");
    const nextWeek = await page.getByTestId("task-due").inputValue();
    expect(nextWeek).not.toBe(today);

    // Tab/click into the native field still works; its digits are masked.
    await page.getByTestId("task-due").click();
    await page.keyboard.type("202612312359");
    await expect(page.getByTestId("task-due")).toHaveValue("2026-12-31T23:59");
    await form.focus();

    await page.keyboard.press("c");
    await expect(page.getByTestId("task-due")).toHaveValue("");
    await page.keyboard.press("Control+Enter");
    await expect.poll(async () => (await stored(api, dateTask.id)).task?.due_at).toBeUndefined();
  });

  test("gi converts a task to info with undo", async ({ page, api }) => {
    await openApp(page);
    await selectBySearch(page, convertTask.title);
    await page.keyboard.press("g");
    await page.keyboard.press("i");
    await expect(page.getByTestId("confirm-dialog")).toBeVisible();
    await page.getByTestId("confirm-action").click();
    await expect(page.getByTestId("confirm-dialog")).toHaveCount(0);
    await expect.poll(async () => (await stored(api, convertTask.id)).type).toBe("info");

    await page.keyboard.press("u");
    await expect.poll(async () => (await stored(api, convertTask.id)).type).toBe("task");
  });

  test("x/X/C drive the work session lifecycle", async ({ page, api }) => {
    await openApp(page);
    await selectBySearch(page, sessionTask.title);

    await page.keyboard.press("x"); // start
    await expect
      .poll(async () => (await executions(api, sessionTask.id)).some((ex) => ex.status === "open"))
      .toBe(true);
    await page.keyboard.press("x"); // done
    await expect
      .poll(async () => (await executions(api, sessionTask.id)).some((ex) => ex.status === "done"))
      .toBe(true);

    await page.keyboard.press("x"); // start again
    await page.keyboard.press("C"); // cancel
    await expect
      .poll(async () => (await executions(api, sessionTask.id)).some((ex) => ex.status === "cancelled"))
      .toBe(true);

    await selectBySearch(page, deferTask.title);
    await page.keyboard.press("x");
    await page.keyboard.press("X");
    await expect
      .poll(async () => (await executions(api, deferTask.id)).some((ex) => ex.status === "deferred"))
      .toBe(true);
  });

  test("a task execution can be started and finished from detail children", async ({ page, api }) => {
    await openApp(page);
    await selectBySearch(page, executed.title);
    await page.getByTestId("execution-start").click();
    await expect
      .poll(async () => (await executions(api, executed.id)).some((ex) => ex.status === "open"))
      .toBe(true);
    await expect(page.getByTestId("execution-elapsed")).toBeVisible();

    await page.getByTestId("execution-done").click();
    await expect
      .poll(async () => {
        const history = await executions(api, executed.id);
        return history.some((ex) => ex.status === "done" && ex.effort_min >= 1);
      })
      .toBe(true);
    await expect(page.getByTestId("execution-row").first()).toContainText("done");
  });

  test("a recurring task materializes and completes an occurrence", async ({ page, api }) => {
    await openApp(page);
    await selectBySearch(page, recurring.title);
    await expect(page.getByTestId("task-schedule")).toBeVisible();
    await page.getByTestId("schedule-materialize").click();
    await expect.poll(async () => (await instances(api, recurring.id)).length).toBeGreaterThan(0);

    const schedule = page.getByTestId("task-schedule");
    await expect(schedule.getByTestId("instance-row").first()).toBeVisible();
    await schedule.getByTestId("instance-row").first().getByRole("button", { name: "Done" }).click();
    await expect
      .poll(async () => (await instances(api, recurring.id)).some((i) => i.status === "done"))
      .toBe(true);
  });

  test("a goal exposes its next action", async ({ page }) => {
    await openApp(page);
    await selectBySearch(page, goal.title);
    await page.getByTestId("goal-next").click();
    await expect(page.getByTestId("now-dialog")).toBeVisible();
    await expect(page.getByText(`Next action — ${goal.title}`)).toBeVisible();
    const candidate = page
      .getByTestId("now-candidate")
      .filter({ hasText: goalChild.title })
      .first();
    await expect(candidate).toBeVisible();
    await candidate.click();
    await expect(page.getByTestId("panel-title")).toHaveText(goalChild.title);
  });
});
