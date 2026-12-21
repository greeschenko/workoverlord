import { expect, test } from "./fixtures";
import {
  addRelation,
  cleanupPrefix,
  createNote,
  graph,
  openApp,
  runPrefix,
  selectBySearch,
  textFile,
  uploadFile,
} from "./helpers";

const P = runPrefix("Trash");

test.describe("trash and backup status", () => {
  test.afterAll(async ({ api }) => {
    await cleanupPrefix(api, P);
  });

  test("T opens Trash and restores a deleted note with its relations", async ({ page, api }) => {
    const owner = await createNote(api, { title: `${P} note owner` });
    const doomed = await createNote(api, { title: `${P} deleted note` });
    await addRelation(api, doomed.id, owner.id, "related_to");
    await api.delete(`/api/v1/notes/${doomed.id}`);

    await openApp(page);
    await page.keyboard.press("T");
    const dialog = page.getByTestId("trash-dialog");
    await expect(dialog).toBeVisible();
    const row = page.getByTestId("trash-note-row").filter({ hasText: doomed.title });
    await expect(row).toBeVisible();
    await expect(row).toContainText("deleted");
    await row.getByTestId("trash-restore-note").click();
    await expect(page.getByTestId("trash-note-row").filter({ hasText: doomed.title })).toHaveCount(0);

    await expect
      .poll(async () => (await graph(api)).notes.find((n) => n.id === doomed.id)?.deleted_at ?? null)
      .toBeNull();
    expect((await graph(api)).relations.some(
      (r) =>
        r.kind === "related_to" &&
        ((r.from === doomed.id && r.to === owner.id) ||
          (r.from === owner.id && r.to === doomed.id)),
    )).toBe(true);

    await expect(page.getByTestId("trash-gc")).toBeEnabled();
    await page.keyboard.press("Escape");
    await expect(dialog).toHaveCount(0);
    await selectBySearch(page, doomed.title);
    await expect(page.getByTestId("status-title")).toHaveText(doomed.title);
  });

  test("Trash lists deleted attachments with owner and restores them", async ({ page, api }) => {
    const owner = await createNote(api, { title: `${P} attachment owner` });
    const file = await uploadFile(api, owner.id, textFile(`${P}-trashed.txt`, "trashed bytes"));
    await api.delete(`/api/v1/attachments/${file.id}`);

    await openApp(page);
    await page.keyboard.press("T");
    await page.getByTestId("trash-tab-attachments").click();
    const row = page.getByTestId("trash-attachment-row").filter({ hasText: file.filename });
    await expect(row).toBeVisible();
    await expect(row).toContainText(owner.title);
    await expect(row).toContainText("owner");
    await row.getByTestId("trash-restore-attachment").click();
    await expect(page.getByTestId("trash-attachment-row").filter({ hasText: file.filename })).toHaveCount(0);

    await expect
      .poll(async () => (await graph(api)).attachments.find((a) => a.id === file.id)?.deleted_at ?? null)
      .toBeNull();
    const content = await api.get(`/api/v1/attachments/${file.id}/content`);
    expect(content.status()).toBe(200);
  });

  test("command palette opens Trash and GC reports a maintenance pass", async ({ page, api }) => {
    const owner = await createNote(api, { title: `${P} gc owner` });
    const file = await uploadFile(api, owner.id, textFile(`${P}-gc.txt`, "gc bytes"));
    await api.delete(`/api/v1/attachments/${file.id}`);

    await openApp(page);
    await page.keyboard.press(":");
    await page.getByTestId("picker-input").fill("trash");
    const item = page.getByTestId("picker-item").filter({ hasText: "Open trash" });
    await expect(item).toBeVisible();
    await item.click();
    await expect(page.getByTestId("trash-dialog")).toBeVisible();
    await page.getByTestId("trash-tab-attachments").click();
    await page.getByTestId("trash-gc").click();
    await expect(page.getByTestId("trash-gc-result")).toContainText(/purged 0/i);
    // Inside the grace period the row is still restorable after GC.
    await expect(page.getByTestId("trash-attachment-row").filter({ hasText: file.filename })).toBeVisible();
  });

  test("empty Trash shows clear empty states", async ({ page }) => {
    await page.route("**/api/v1/trash", (route) =>
      route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({ notes: [], attachments: [] }),
      }),
    );
    await openApp(page);
    await page.keyboard.press("T");
    await expect(page.getByTestId("trash-tab-notes")).toContainText("Notes (0)");
    await expect(page.getByTestId("trash-empty")).toContainText("No deleted notes");
    await page.getByTestId("trash-tab-attachments").click();
    await expect(page.getByTestId("trash-empty")).toContainText("No deleted attachments");
  });

  test("Backup tooltip reports the automatic-backup status", async ({ page }) => {
    await openApp(page);
    await page.getByTestId("backup").hover();
    await expect(page.getByRole("tooltip")).toContainText(/Automatic backups disabled/i);
  });
});
