import { readFile } from "node:fs/promises";
import { expect, test } from "./fixtures";
import {
  cleanupPrefix,
  createNote,
  openApp,
  runPrefix,
  textFile,
  uploadFile,
} from "./helpers";

const P = runPrefix("Backup");

test.describe("backup download", () => {
  test.beforeAll(async ({ api }) => {
    const note = await createNote(api, { title: `${P} note` });
    await uploadFile(api, note.id, textFile(`${P}-attachment.txt`, "backup me"));
  });

  test.afterAll(async ({ api }) => {
    await cleanupPrefix(api, P);
  });

  test("the toolbar downloads a gzip archive", async ({ page }) => {
    await openApp(page);
    const [download] = await Promise.all([
      page.waitForEvent("download"),
      page.getByTestId("backup").click(),
    ]);
    expect(download.suggestedFilename()).toMatch(/^workoverlord-backup-\d{8}-\d{6}\.tar\.gz$/);
    const path = await download.path();
    expect(path).toBeTruthy();
    const head = await readFile(path!);
    expect(head[0]).toBe(0x1f);
    expect(head[1]).toBe(0x8b);
  });

  test("B is the keyboard shortcut for the same backup", async ({ page }) => {
    await openApp(page);
    const [download] = await Promise.all([
      page.waitForEvent("download"),
      page.keyboard.press("B"),
    ]);
    expect(download.suggestedFilename()).toMatch(/^workoverlord-backup-.*\.tar\.gz$/);
  });

  test("Backups manager creates, verifies, downloads and deletes rolling archives", async ({ page }) => {
    await openApp(page);
    await page.getByTestId("backups").click();
    const dialog = page.getByTestId("backup-manager-dialog");
    await expect(dialog).toBeVisible();
    await expect(page.getByTestId("backup-manager-status")).toContainText(/Automatic backups disabled/i);
    await expect(page.getByTestId("backup-empty")).toContainText(/No backup archives/i);

    await page.getByTestId("backup-create-now").click();
    const row = page.getByTestId("backup-row").filter({ hasText: /workoverlord-backup-/ }).first();
    await expect(row).toBeVisible();
    const archiveName = (await row.getByTestId("backup-name").innerText()).trim();
    expect(archiveName).toMatch(/^workoverlord-backup-.*\.tar\.gz$/);

    await row.getByTestId("backup-verify").click();
    await expect(page.getByTestId("backup-verify-result")).toContainText(/is valid/i);

    const [download] = await Promise.all([
      page.waitForEvent("download"),
      row.getByTestId("backup-download").click(),
    ]);
    expect(download.suggestedFilename()).toBe(archiveName);

    await row.getByTestId("backup-delete").click();
    await expect(page.getByTestId("confirm-dialog")).toBeVisible();
    await page.getByTestId("confirm-action").click();
    await expect(page.getByTestId("backup-row").filter({ hasText: archiveName })).toHaveCount(0);
    await page.getByRole("button", { name: "Close" }).last().click();
    await expect(dialog).toHaveCount(0);
  });
});
