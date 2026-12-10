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
});
