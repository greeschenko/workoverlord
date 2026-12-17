import { expect, test } from "./fixtures";
import {
  cleanupPrefix,
  createNote,
  openApp,
  openPanel,
  runPrefix,
  selectBySearch,
} from "./helpers";

const P = runPrefix("Live");

test.describe("live graph synchronization", () => {
  test.afterAll(async ({ api }) => {
    await cleanupPrefix(api, P);
  });

  test("external edits appear without reload and removals clear the selection", async ({ page, api }) => {
    const note = await createNote(api, { title: `${P} live`, body: "initial" });
    await openApp(page);
    await expect(page.getByTestId("status-sync")).toHaveText("● live");
    await selectBySearch(page, note.title);
    await openPanel(page);

    const renamed = `${P} live externally`;
    const res = await api.patch(`/api/v1/notes/${note.id}`, {
      data: { title: renamed, body: "updated from outside" },
    });
    expect(res.status(), await res.text()).toBe(200);

    // No reload or R key: the SSE event refreshes the snapshot in place.
    await expect(page.getByTestId("status-title")).toHaveText(renamed);
    await expect(page.getByTestId("detail-children")).toContainText(renamed);

    const del = await api.delete(`/api/v1/notes/${note.id}`);
    expect(del.status()).toBe(204);
    await expect(page.getByTestId("status-title")).toHaveText("no selection");
    await expect(page.getByTestId("detail-children")).toHaveCount(0);
  });

  test("an open task form keeps unsaved input during a silent refresh", async ({ page, api }) => {
    const task = await createNote(api, {
      title: `${P} form task`,
      type: "task",
      task: { status: "pending", importance: 3, effort_min: 10 },
    });
    await openApp(page);
    await expect(page.getByTestId("status-sync")).toHaveText("● live");
    await selectBySearch(page, task.title);
    await page.keyboard.press("a");
    await expect(page.getByTestId("task-dialog")).toBeVisible();
    await page.getByTestId("task-importance").fill("5");

    // Trigger an external write while the form is open.
    const renamed = `${P} form task external`;
    const res = await api.patch(`/api/v1/notes/${task.id}`, { data: { title: renamed, body: "changed" } });
    expect(res.status(), await res.text()).toBe(200);

    await expect(page.getByTestId("status-title")).toHaveText(renamed);
    await expect(page.getByTestId("task-importance")).toHaveValue("5");
    await page.getByRole("button", { name: "Cancel" }).click();
    await expect(page.getByTestId("task-dialog")).toHaveCount(0);
  });
});
