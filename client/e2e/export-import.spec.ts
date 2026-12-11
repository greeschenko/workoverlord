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

const P = runPrefix("Portable");

test.describe("portable export and import", () => {
  test.beforeAll(async ({ api }) => {
    const note = await createNote(api, {
      title: `${P} note`,
      body: "portable body",
      tags: ["portable"],
    });
    await uploadFile(api, note.id, textFile(`${P}-attachment.txt`, "portable attachment"));
  });

  test.afterAll(async ({ api }) => {
    await cleanupPrefix(api, P);
  });

  test("the toolbar downloads a Markdown zip and a JSON graph", async ({ page }) => {
    await openApp(page);
    await page.getByTestId("export").click();
    const [zip] = await Promise.all([
      page.waitForEvent("download"),
      page.getByTestId("export-markdown").click(),
    ]);
    expect(zip.suggestedFilename()).toMatch(/^workoverlord-export-\d{8}-\d{6}\.zip$/);
    const zipPath = await zip.path();
    expect(zipPath).toBeTruthy();
    const zipBytes = await readFile(zipPath!);
    expect(zipBytes.subarray(0, 2).toString()).toBe("PK");

    await page.getByTestId("export").click();
    const [json] = await Promise.all([
      page.waitForEvent("download"),
      page.getByTestId("export-json").click(),
    ]);
    expect(json.suggestedFilename()).toMatch(/^workoverlord-export-\d{8}-\d{6}\.json$/);
    const jsonPath = await json.path();
    const parsed = JSON.parse(await readFile(jsonPath!, "utf8"));
    expect(parsed.format).toBe("workoverlord-export");
    expect(parsed.notes.some((n: { title: string }) => n.title === `${P} note`)).toBe(true);
  });

  test("importing an archive restores a soft-deleted note", async ({ page, api }) => {
    const exported = await api.get("/api/v1/admin/export?format=markdown");
    expect(exported.status()).toBe(200);
    const archive = await exported.body();

    const graph = await api.get("/api/v1/graph");
    const snapshot = await graph.json();
    const note = snapshot.notes.find((n: { title: string }) => n.title === `${P} note`);
    expect(note).toBeTruthy();
    await api.delete(`/api/v1/notes/${note.id}`);

    await openApp(page);
    await page.getByTestId("import").click();
    await expect(page.getByTestId("import-dialog")).toBeVisible();
    await page.getByTestId("import-file").setInputFiles({
      name: "portable.zip",
      mimeType: "application/zip",
      buffer: archive,
    });
    await expect(page.getByTestId("import-filename")).toHaveText("portable.zip");
    await page.getByTestId("import-mode-overwrite").check();
    await page.getByTestId("import-run").click();
    await expect(page.getByTestId("import-result")).toContainText("updated");

    const restored = await api.get(`/api/v1/notes/${note.id}`);
    expect(restored.status()).toBe(200);
    const body = await restored.json();
    expect(body.deleted_at).toBeUndefined();
    expect(body.body).toBe("portable body");
  });
});
