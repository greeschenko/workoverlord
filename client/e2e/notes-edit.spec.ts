import type { Note } from "../src/api/types";
import { expect, test } from "./fixtures";
import {
  addRelation,
  cleanupPrefix,
  createNote,
  expectNoNote,
  expectNote,
  graph,
  openApp,
  openSearch,
  pick,
  positionOf,
  runPrefix,
  selectBySearch,
  setPositions,
} from "./helpers";

const P = runPrefix("Notes");
let root: Note;
let child: Note;
let grand: Note;
let bodyNote: Note;
let wqNote: Note;
let cancelNote: Note;

async function parents(api: Parameters<typeof createNote>[0], id: string) {
  const res = await api.get(`/api/v1/notes/${id}/parents`);
  expect(res.status()).toBe(200);
  return (((await res.json()) as { nodes: Note[] | null }).nodes ?? []);
}

async function roots(api: Parameters<typeof createNote>[0]) {
  const res = await api.get("/api/v1/notes/roots");
  expect(res.status()).toBe(200);
  return (((await res.json()) as { nodes: Note[] | null }).nodes ?? []);
}

test.describe("notes: rename, create, delete/undo, body editing, reload", () => {
  test.beforeAll(async ({ api }) => {
    root = await createNote(api, { title: `${P} root`, type: "plan" });
    child = await createNote(api, { title: `${P} child`, type: "task" });
    grand = await createNote(api, { title: `${P} grand` });
    await addRelation(api, child.id, root.id, "part_of");
    await addRelation(api, grand.id, child.id, "part_of");
    bodyNote = await createNote(api, {
      title: `${P} body`,
      body: "# Heading\n\nSome **bold** text.\n\n- one\n- two",
    });
    wqNote = await createNote(api, { title: `${P} wq`, body: "start" });
    cancelNote = await createNote(api, { title: `${P} cancel`, body: "keep me" });
  });

  test.afterAll(async ({ api }) => {
    await cleanupPrefix(api, P);
  });

  test("renames a note with i and persists the title", async ({ page, api }) => {
    await createNote(api, { title: `${P} rename-me` });
    await openApp(page);
    await selectBySearch(page, `${P} rename-me`);

    await page.keyboard.press("i");
    const input = page.getByPlaceholder("rename");
    await expect(input).toBeVisible();
    await input.fill(`${P} renamed`);
    await page.keyboard.press("Enter");

    await expectNote(api, `${P} renamed`);
    await expectNoNote(api, `${P} rename-me`);
    await expect(page.getByTestId("status-title")).toHaveText(`${P} renamed`);
  });

  test("an empty rename is a no-op", async ({ page, api }) => {
    await openApp(page);
    await selectBySearch(page, root.title);
    await page.keyboard.press("i");
    const input = page.getByPlaceholder("rename");
    await input.fill("   ");
    await page.keyboard.press("Enter");

    await expect(page.getByTestId("status-title")).toHaveText(root.title);
    await expectNote(api, root.title);
  });

  test("o creates a sibling under the same parent", async ({ page, api }) => {
    await openApp(page);
    await selectBySearch(page, child.title);
    await page.keyboard.press("o");

    const input = page.getByPlaceholder("rename");
    await expect(input).toBeVisible();
    await input.fill(`${P} sibling`);
    await page.keyboard.press("Enter");

    const created = await expectNote(api, `${P} sibling`);
    const ps = await parents(api, created.id);
    expect(ps.map((n) => n.title)).toContain(root.title);
  });

  test("O creates a new root without a parent", async ({ page, api }) => {
    await openApp(page);
    await selectBySearch(page, child.title);
    await page.keyboard.press("O");

    const input = page.getByPlaceholder("rename");
    await input.fill(`${P} new-root`);
    await page.keyboard.press("Enter");

    const created = await expectNote(api, `${P} new-root`);
    expect(await parents(api, created.id)).toHaveLength(0);
    expect((await roots(api)).map((n) => n.title)).toContain(`${P} new-root`);
  });

  test("Tab creates a child next to its parent", async ({ page, api }) => {
    const anchor = { x: 400, y: 300 };
    await setPositions(api, [{ id: root.id, ...anchor }]);
    await openApp(page);
    await selectBySearch(page, root.title);
    await page.keyboard.press("Tab");

    const input = page.getByPlaceholder("rename");
    await input.fill(`${P} kid`);
    await page.keyboard.press("Enter");

    const created = await expectNote(api, `${P} kid`);
    expect((await parents(api, created.id)).map((n) => n.title)).toContain(root.title);
    const pos = await positionOf(api, created.id);
    const distance = Math.hypot(pos.x - anchor.x, pos.y - anchor.y);
    expect(distance).toBeGreaterThanOrEqual(200);
    expect(distance).toBeLessThanOrEqual(700);
    await expect(page.getByTestId("status-title")).toHaveText(`${P} kid`);
  });

  test("dd soft-deletes and u restores the note with its relations", async ({ page, api }) => {
    await openApp(page);
    await selectBySearch(page, child.title);
    await page.keyboard.press("d");
    await page.keyboard.press("d");
    await expectNoNote(api, child.title);
    await expect(page.getByTestId("status-undo")).toHaveText(/u:\d+/);

    const deleted = await graph(api, true);
    const edges = deleted.relations.map((r) => `${r.from}:${r.to}:${r.kind}`);
    expect(edges).toContain(`${grand.id}:${child.id}:part_of`);
    expect(edges).toContain(`${child.id}:${root.id}:part_of`);

    await page.keyboard.press("u");
    await expectNote(api, child.title);
    expect((await parents(api, child.id)).map((n) => n.title)).toContain(root.title);
  });

  test("e saves markdown and p previews the formatted body", async ({ page, api }) => {
    await openApp(page);
    await selectBySearch(page, bodyNote.title);
    await expect(page.getByTestId("detail-children").locator("h1")).toHaveText("Heading");
    await expect(page.getByTestId("detail-children")).not.toContainText("## Heading");
    await page.keyboard.press("e");
    const editor = page.locator(".cm-content");
    await expect(editor).toBeVisible();
    await editor.click();
    await page.keyboard.press("Control+End");
    await page.keyboard.type(" added by playwright");
    await page.getByRole("button", { name: "Save" }).click();
    await expect(page.locator(".cm-content")).toHaveCount(0);

    await expect
      .poll(async () => (await (await api.get(`/api/v1/notes/${bodyNote.id}`)).json() as Note).body)
      .toContain("added by playwright");
    await expect(page.getByTestId("detail-children")).toContainText("added by playwright");

    await page.keyboard.press("p");
    await expect(page.locator(".MuiDialogContent-root h1")).toHaveText("Heading");
    await expect(page.locator(".MuiDialogContent-root strong")).toHaveText("bold");
    await page.keyboard.press("Escape");
    await expect(page.locator(".MuiDialogContent-root h1")).toHaveCount(0);
  });

  test("the vim :wq command saves and closes the body editor", async ({ page, api }) => {
    await openApp(page);
    await selectBySearch(page, wqNote.title);
    await page.keyboard.press("e");
    const editor = page.locator(".cm-content");
    await expect(editor).toBeVisible();
    await editor.click();
    await page.keyboard.press("Control+End");
    await page.keyboard.type(" via wq");
    // Ctrl+c is vim's interrupt-to-normal; the MUI dialog swallows the first
    // Escape keydown, so Ctrl+c is the reliable normal-mode escape here.
    await page.keyboard.press("Control+c");
    await expect(page.locator(".cm-status-bar, .cm-vim-panel")).toContainText("NORMAL");
    await page.keyboard.type(":wq");
    await page.keyboard.press("Enter");

    await expect(page.locator(".cm-content")).toHaveCount(0);
    await expect
      .poll(async () => (await (await api.get(`/api/v1/notes/${wqNote.id}`)).json() as Note).body)
      .toContain("via wq");
  });

  test("the editor command line is light and selected text is high-contrast", async ({ page }) => {
    await openApp(page);
    await selectBySearch(page, cancelNote.title);
    await page.keyboard.press("e");
    const editor = page.locator(".cm-content");
    await expect(editor).toBeVisible();
    await editor.click();

    await page.keyboard.press("Control+c"); // vim normal mode
    await page.keyboard.press("v");
    await page.keyboard.press("l");
    const selected = page.locator(".cm-selected-text").first();
    await expect(selected).toBeVisible();
    const textColor = await selected.evaluate((el) => getComputedStyle(el).color);
    const channels = (textColor.match(/\d+/g) ?? []).map(Number);
    expect(channels.length).toBeGreaterThanOrEqual(3);
    expect(channels[0] + channels[1] + channels[2]).toBeGreaterThan(720);

    await page.keyboard.press("Control+c");
    await page.keyboard.press(":");
    const command = page.locator(".cm-vim-panel input");
    await expect(command).toBeVisible();
    const inputColor = await command.evaluate((el) => getComputedStyle(el).color);
    const inputChannels = (inputColor.match(/\d+/g) ?? []).map(Number);
    expect(inputChannels[0] + inputChannels[1] + inputChannels[2]).toBeGreaterThan(600);

    await page.keyboard.press("Escape");
    await page.getByRole("button", { name: "Cancel" }).click();
    await expect(page.locator(".cm-content")).toHaveCount(0);
  });

  test("Cancel discards body edits", async ({ page, api }) => {
    await openApp(page);
    await selectBySearch(page, cancelNote.title);
    await page.keyboard.press("e");
    const editor = page.locator(".cm-content");
    await expect(editor).toBeVisible();
    await editor.click();
    await page.keyboard.press("Control+End");
    await page.keyboard.type(" discarded");
    await page.getByRole("button", { name: "Cancel" }).click();
    await expect(page.locator(".cm-content")).toHaveCount(0);

    const stored = (await (await api.get(`/api/v1/notes/${cancelNote.id}`)).json()) as Note;
    expect(stored.body).toBe("keep me");
  });

  test("R reloads a note created through the API after the page loaded", async ({ page, api }) => {
    await openApp(page);
    const external = await createNote(api, { title: `${P} external` });
    await page.keyboard.press("R");
    await openSearch(page, external.title);
    await pick(page, external.title);
    await expect(page.getByTestId("panel-title")).toHaveText(external.title);
  });

  test("digits show as a pending count and Esc clears them", async ({ page }) => {
    await openApp(page);
    await page.keyboard.press("3");
    await expect(page.getByTestId("status-pending")).toHaveText("3");
    await page.keyboard.press("Escape");
    await expect(page.getByTestId("status-pending")).toHaveText("—");
  });

  test("u undoes a rename", async ({ page, api }) => {
    await createNote(api, { title: `${P} undo-me` });
    await openApp(page);
    await selectBySearch(page, `${P} undo-me`);
    await page.keyboard.press("i");
    const input = page.getByPlaceholder("rename");
    await input.fill(`${P} undo-renamed`);
    await page.keyboard.press("Enter");
    await expect(page.getByPlaceholder("rename")).toHaveCount(0);
    await expectNote(api, `${P} undo-renamed`);
    await expect(page.getByTestId("status-undo")).toHaveText(/u:\d+/);

    await page.keyboard.press("u");
    await expectNote(api, `${P} undo-me`);
    await expectNoNote(api, `${P} undo-renamed`);
  });
});
