import { spawn } from "node:child_process";
import { request } from "@playwright/test";
import type { Note } from "../src/api/types";
import { expect, test } from "./fixtures";
import {
  cleanupPrefix,
  createNote,
  expectNote,
  graph,
  openApp,
  reloadApp,
  runPrefix,
  selectBySearch,
  setPositions,
} from "./helpers";

const P = runPrefix("Persist");

async function note(api: Parameters<typeof createNote>[0], id: string): Promise<Note> {
  return (await (await api.get(`/api/v1/notes/${id}`)).json()) as Note;
}

test.describe("persistence across reloads and processes", () => {
  test.afterAll(async ({ api }) => {
    await cleanupPrefix(api, P);
  });

  test("F5 keeps UI edits: position, title, tags and body", async ({ page, api }) => {
    const created = await createNote(api, {
      title: `${P} survive`,
      body: "# Persisted body",
      tags: ["before"],
    });
    await setPositions(api, [{ id: created.id, x: 120, y: 60 }]);

    await openApp(page);
    await selectBySearch(page, created.title);
    await page.keyboard.press("M");
    await page.keyboard.press("j");
    await expect
      .poll(async () => {
        const snap = await graph(api);
        return snap.canvas_nodes.find((n) => n.id === created.id)?.y;
      })
      .toBe(84);
    await page.keyboard.press("Escape");

    await page.keyboard.press("i");
    const rename = page.getByPlaceholder("rename");
    await rename.fill(`${P} survived-title`);
    await page.keyboard.press("Enter");
    await expectNote(api, `${P} survived-title`);

    await page.keyboard.press("t");
    await page.getByPlaceholder(/add tag/i).fill("after");
    await page.keyboard.press("Enter");
    await page.getByRole("button", { name: "Save" }).click();
    await expect
      .poll(async () => (await note(api, created.id)).tags ?? [])
      .toContain("after");

    await reloadApp(page);
    await selectBySearch(page, `${P} survived-title`);
    await expect(page.getByTestId("detail-children")).toContainText("#before");
    await expect(page.getByTestId("detail-children")).toContainText("#after");
    await expect(page.getByTestId("detail-children").locator("h1")).toHaveText("Persisted body");
    await expect(page.getByTestId("detail-children")).not.toContainText("# Persisted body");

    const stored = await note(api, created.id);
    expect(stored.title).toBe(`${P} survived-title`);
    const position = (await graph(api)).canvas_nodes.find((n) => n.id === created.id);
    expect(position?.y).toBe(84);
  });

  test("the undo stack is client-side and clears after F5", async ({ page, api }) => {
    const created = await createNote(api, { title: `${P} undo-reload` });
    await openApp(page);
    await selectBySearch(page, created.title);
    await page.keyboard.press("i");
    const rename = page.getByPlaceholder("rename");
    await rename.fill(`${P} undo-reload-renamed`);
    await page.keyboard.press("Enter");
    await expectNote(api, `${P} undo-reload-renamed`);
    await expect(page.getByTestId("status-undo")).toHaveText(/u:\d+/);

    await reloadApp(page);
    await expect(page.getByTestId("status-undo")).toHaveText("");
    await page.keyboard.press("u");
    await expect(page.getByTestId("status-title")).toHaveText("no selection");
    expect((await note(api, created.id)).title).toBe(`${P} undo-reload-renamed`);
  });

  test("a second process on the same database serves the same data", async ({ api }) => {
    const created = await createNote(api, { title: `${P} on-disk` });

    const child = spawn("../bin/workoverlord", ["--no-open"], {
      cwd: process.cwd(),
      env: {
        ...process.env,
        ADDR: "127.0.0.1:8792",
        DB_PATH: "/tmp/wo-e2e.db",
        BLOB_DIR: "/tmp/wo-e2e-blobs",
        BACKUP_DIR: "/tmp/wo-e2e-backups",
        BACKUP_INTERVAL_HOURS: "0",
      },
    });
    let output = "";
    child.stdout.on("data", (d: Buffer) => (output += d.toString()));
    child.stderr.on("data", (d: Buffer) => (output += d.toString()));
    void output;

    try {
      await expect
        .poll(
          async () => {
            try {
              const res = await fetch("http://127.0.0.1:8792/healthz");
              return res.status;
            } catch {
              return 0;
            }
          },
          { timeout: 15_000 },
        )
        .toBe(200);

      const second = await request.newContext({ baseURL: "http://127.0.0.1:8792" });
      try {
        const res = await second.get("/api/v1/notes");
        expect(res.status()).toBe(200);
        const notes = ((await res.json()) as { notes: Note[] }).notes;
        expect(notes.some((n) => n.id === created.id)).toBe(true);
        expect(notes.find((n) => n.id === created.id)?.title).toBe(`${P} on-disk`);
      } finally {
        await second.dispose();
      }
    } finally {
      child.kill("SIGTERM");
      await new Promise<void>((resolve) => {
        const timer = setTimeout(() => {
          child.kill("SIGKILL");
          resolve();
        }, 5000);
        child.on("exit", () => {
          clearTimeout(timer);
          resolve();
        });
      });
    }
  });
});
