import type { Note } from "../src/api/types";
import { expect, test } from "./fixtures";
import {
  cleanupContaining,
  cleanupPrefix,
  createNote,
  graph,
  openApp,
  runPrefix,
  selectBySearch,
  setPositions,
} from "./helpers";

const P = runPrefix("AI");
let goal: Note;
let task: Note;
let local: Note;
let forbidden: Note;

async function note(api: Parameters<typeof createNote>[0], id: string): Promise<Note> {
  return (await (await api.get(`/api/v1/notes/${id}`)).json()) as Note;
}

test.describe("AI proposals (stub provider)", () => {
  test.beforeAll(async ({ api }) => {
    goal = await createNote(api, { title: `${P} goal`, type: "goal" });
    task = await createNote(api, {
      title: `${P} task`,
      type: "task",
      task: { status: "pending", importance: 1, effort_min: 10 },
    });
    local = await createNote(api, {
      title: `${P} local note`,
      privacy: "local-ai",
    });
    forbidden = await createNote(api, {
      title: `${P} forbidden note`,
      privacy: "cloud-forbidden",
    });
    await setPositions(api, [
      { id: goal.id, x: 0, y: 0 },
      { id: task.id, x: 320, y: 0 },
      { id: local.id, x: 0, y: 260 },
      { id: forbidden.id, x: 320, y: 260 },
    ]);
  });

  test.afterAll(async ({ api }) => {
    await cleanupPrefix(api, P);
    await cleanupContaining(api, `Follow-up: ${P}`);
  });

  test("the dialog exposes the provider and the exact tier-pruned context", async ({ page }) => {
    await openApp(page);
    await selectBySearch(page, goal.title);
    await page.keyboard.press("I");
    await expect(page.getByTestId("ai-dialog")).toBeVisible();
    await expect(page.getByTestId("ai-dialog")).toContainText("stub");
    await expect(page.getByTestId("ai-dialog")).toContainText("local context");

    await page.getByTestId("ai-context").click();
    const context = page.getByTestId("ai-context-list");
    await expect(context).toBeVisible();
    await expect(context).toContainText(goal.title);
    await expect(context).toContainText(task.title);
    await expect(context).toContainText(local.title);
    await expect(context).not.toContainText(forbidden.title);
  });

  test("generated task and plan proposals can be applied", async ({ page, api }) => {
    await openApp(page);
    await selectBySearch(page, goal.title);
    await page.keyboard.press("I");
    await expect(page.getByTestId("ai-dialog")).toBeVisible();
    await page.getByTestId("ai-generate").click();

    const taskProposal = page.getByTestId("ai-task-proposal");
    const planProposal = page.getByTestId("ai-plan-proposal");
    await expect(taskProposal).toBeVisible();
    await expect(planProposal).toBeVisible();

    await taskProposal.getByTestId("ai-apply-task").click();
    await expect(page.getByTestId("ai-notice")).toContainText("Applied");
    await expect.poll(async () => (await note(api, task.id)).task?.importance).toBe(5);

    const before = (await graph(api)).notes.length;
    await planProposal.getByTestId("ai-apply-plan").click();
    await expect(page.getByTestId("ai-notice")).toContainText("Created");
    await expect.poll(async () => (await graph(api)).notes.length).toBe(before + 1);
  });

  test("I opens AI even with no goal selected", async ({ page }) => {
    await openApp(page);
    await page.keyboard.press("I");
    await expect(page.getByTestId("ai-dialog")).toBeVisible();
    await expect(page.getByTestId("ai-goal")).toHaveValue("");
    await page.getByTestId("ai-goal").fill("plan the next step");
    await page.getByTestId("ai-generate").click();
    await expect(page.getByTestId("ai-task-proposal")).toBeVisible();
  });

  test("AI proposals are keyboard-navigable: Enter details, Enter apply", async ({ page }) => {
    await openApp(page);
    await page.keyboard.press("I");
    await page.getByTestId("ai-generate").click();
    const list = page.getByTestId("ai-list");
    await expect(list).toBeVisible();
    await expect(list).toBeFocused();

    await page.keyboard.press("Enter");
    await expect(page.getByTestId("ai-task-proposal").first()).toContainText("importance →");
    await page.keyboard.press("Enter");
    await expect(page.getByTestId("ai-notice")).toContainText("Applied");
  });
});
