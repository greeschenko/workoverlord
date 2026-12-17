import type { Note } from "../src/api/types";
import { expect, test } from "./fixtures";
import {
  addRelation,
  cleanupPrefix,
  createNote,
  openApp,
  pick,
  runPrefix,
  selectBySearch,
} from "./helpers";

const P = runPrefix("Props");
let tagged: Note;
let tagRemove: Note;
let tagBackspace: Note;
let tagCancel: Note;
let tagSuggest: Note;
let other: Note;
let task: Note;
let freeTask: Note;

async function getNote(api: Parameters<typeof createNote>[0], id: string): Promise<Note> {
  return (await (await api.get(`/api/v1/notes/${id}`)).json()) as Note;
}

test.describe("tags and note properties", () => {
  test.beforeAll(async ({ api }) => {
    tagged = await createNote(api, { title: `${P} tagged`, tags: ["red", "green"] });
    tagRemove = await createNote(api, { title: `${P} tag-remove`, tags: ["red", "green"] });
    tagBackspace = await createNote(api, { title: `${P} tag-backspace`, tags: ["red", "green"] });
    tagCancel = await createNote(api, { title: `${P} tag-cancel`, tags: ["keep"] });
    tagSuggest = await createNote(api, { title: `${P} tag-suggest`, tags: ["blue"] });
    other = await createNote(api, { title: `${P} other`, tags: ["blue"] });
    task = await createNote(api, { title: `${P} task`, type: "task" });
    const child = await createNote(api, { title: `${P} task-child` });
    await addRelation(api, child.id, task.id, "part_of");
    freeTask = await createNote(api, { title: `${P} free-task`, type: "task" });
  });

  test.afterAll(async ({ api }) => {
    await cleanupPrefix(api, P);
  });

  test("t adds a raw tag and Ctrl+o saves it", async ({ page, api }) => {
    await openApp(page);
    await selectBySearch(page, other.title);
    await page.keyboard.press("t");
    const input = page.getByPlaceholder(/add tag/i);
    await expect(input).toBeVisible();
    await input.fill("fresh");
    await page.keyboard.press("Enter");
    await expect(page.locator(".MuiChip-label", { hasText: "#fresh" })).toBeVisible();
    await page.keyboard.press("Control+o");

    await expect
      .poll(async () => (await getNote(api, other.id)).tags ?? [])
      .toContain("fresh");
  });

  test("tags typed from the existing vocabulary become suggestions", async ({ page, api }) => {
    await openApp(page);
    await selectBySearch(page, tagSuggest.title);
    await page.keyboard.press("t");
    await page.getByPlaceholder(/add tag/i).fill("gre");
    const suggestion = page.locator(".MuiListItemButton-root", { hasText: "#green" });
    await expect(suggestion).toBeVisible();
    await page.keyboard.press("Enter");
    await expect(page.locator(".MuiChip-label", { hasText: "#green" })).toBeVisible();
    await page.getByRole("button", { name: "Save" }).click();

    await expect
      .poll(async () => (await getNote(api, tagSuggest.id)).tags ?? [])
      .toContain("green");
  });

  test("clicking a chip × removes that tag", async ({ page, api }) => {
    await openApp(page);
    await selectBySearch(page, tagRemove.title);
    await page.keyboard.press("t");
    const bar = page.getByTestId("tags-bar");
    const chip = bar.locator(".MuiChip-root").filter({ hasText: "#red" });
    await expect(chip).toBeVisible();
    await chip.locator(".MuiChip-deleteIcon").click();
    await page.getByRole("button", { name: "Save" }).click();

    await expect
      .poll(async () => (await getNote(api, tagRemove.id)).tags ?? [])
      .toEqual(["green"]);
  });

  test("Backspace on an empty input removes the last chip", async ({ page, api }) => {
    await openApp(page);
    await selectBySearch(page, tagBackspace.title);
    await page.keyboard.press("t");
    const input = page.getByPlaceholder(/add tag/i);
    await expect(input).toBeFocused();
    await page.keyboard.press("Backspace");
    await expect(
      page.getByTestId("tags-bar").locator(".MuiChip-label", { hasText: "#green" }),
    ).toHaveCount(0);
    await page.getByRole("button", { name: "Save" }).click();

    await expect
      .poll(async () => (await getNote(api, tagBackspace.id)).tags ?? [])
      .toEqual(["red"]);
  });

  test("Esc cancels a tag edit without saving", async ({ page, api }) => {
    await openApp(page);
    await selectBySearch(page, tagCancel.title);
    await page.keyboard.press("t");
    const input = page.getByPlaceholder(/add tag/i);
    await input.fill("ghost");
    await page.keyboard.press("Enter");
    await expect(page.locator(".MuiChip-label", { hasText: "#ghost" })).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(page.getByPlaceholder(/add tag/i)).toHaveCount(0);

    expect((await getNote(api, tagCancel.id)).tags).toEqual(["keep"]);
  });

  test("P converts info to goal and the detail state chip follows", async ({ page, api }) => {
    await openApp(page);
    await selectBySearch(page, other.title);
    await page.keyboard.press("P");
    await pick(page, "type · goal");

    await expect.poll(async () => (await getNote(api, other.id)).type).toBe("goal");
    await expect(page.getByTestId("panel-type")).toHaveText("type: goal");
  });

  test("P converts a childless task back to info", async ({ page, api }) => {
    await openApp(page);
    await selectBySearch(page, freeTask.title);
    await page.keyboard.press("P");
    await pick(page, "type · info");

    await expect.poll(async () => (await getNote(api, freeTask.id)).type).toBe("info");
    expect((await getNote(api, freeTask.id)).task).toBeUndefined();
  });

  test("demoting a task with children is blocked and reported", async ({ page, api }) => {
    await openApp(page);
    await selectBySearch(page, task.title);
    await page.keyboard.press("P");
    await pick(page, "type · info");

    await expect(page.getByTestId("error-banner")).toContainText(/demoted/i);
    expect((await getNote(api, task.id)).type).toBe("task");
  });

  test("privacy changes and u restores the previous scope", async ({ page, api }) => {
    await openApp(page);
    await selectBySearch(page, other.title);
    await page.keyboard.press("P");
    await pick(page, "privacy · local-ai");

    await expect.poll(async () => (await getNote(api, other.id)).privacy).toBe("local-ai");
    await expect(page.getByTestId("panel-privacy")).toHaveText("privacy: local-ai");
    await expect(page.getByTestId("status-undo")).toHaveText(/u:\d+/);
    await expect(page.locator(".MuiModal-root")).toHaveCount(0);
    await page.getByTestId("status-mode").click();

    await page.keyboard.press("u");
    await expect.poll(async () => (await getNote(api, other.id)).privacy).toBe("public");
    await expect(page.getByTestId("panel-privacy")).toHaveText("privacy: public");
  });

  test("the detail type chip opens the properties picker", async ({ page }) => {
    await openApp(page);
    await selectBySearch(page, tagged.title);
    await page.getByTestId("panel-type").click();
    await expect(page.getByTestId("picker-input")).toBeVisible();
    await expect(page.getByTestId("picker-item").filter({ hasText: "type · task" })).toBeVisible();
    await page.keyboard.press("Escape");
  });

  test("note state survives the undo stack as reported by status-undo", async ({ page, api }) => {
    await openApp(page);
    await selectBySearch(page, tagged.title);
    await page.keyboard.press("t");
    await page.getByPlaceholder(/add tag/i).fill("undoable");
    await page.keyboard.press("Enter");
    await page.getByRole("button", { name: "Save" }).click();
    await expect
      .poll(async () => (await getNote(api, tagged.id)).tags ?? [])
      .toContain("undoable");
    await expect(page.getByTestId("status-undo")).toHaveText(/u:\d+/);
    await page.keyboard.press("u");
    await expect
      .poll(async () => (await getNote(api, tagged.id)).tags ?? [])
      .not.toContain("undoable");
  });
});
