import { expect, test } from "./fixtures";
import {
  cleanupPrefix,
  createNote,
  graph,
  openApp,
  runPrefix,
  selectBySearch,
} from "./helpers";
import type { Attachment } from "../src/api/types";

const P = runPrefix("Rich");

async function attached(api: Parameters<typeof graph>[0], noteID: string): Promise<Attachment[]> {
  const snapshot = await graph(api);
  return snapshot.attachments.filter((a) => a.note_id === noteID);
}

test.describe("rich attachments: links, maps, drawings", () => {
  test.beforeAll(async ({ api }) => {
    await createNote(api, { title: `${P} links`, body: "link target" });
  });

  test.afterAll(async ({ api }) => {
    await cleanupPrefix(api, P);
  });

  test("a YouTube link becomes a node with a click-to-load player", async ({ page, api }) => {
    await openApp(page);
    await selectBySearch(page, `${P} links`);
    await page.getByTestId("add-link").click();
    await page.getByTestId("link-url").fill("https://www.youtube.com/watch?v=abc123");
    await page.getByTestId("link-add").click();
    await expect(page.getByTestId("link-dialog")).toHaveCount(0);

    await expect(page.getByTestId("status-title")).toHaveText(`${P} links`);
    await expect(page.getByTestId("panel-title")).toHaveText(`${P} links`);
    await expect(page.getByTestId("detail-children")).toContainText("Preview of youtube.com");
    const snapshot = await graph(api);
    const note = snapshot.notes.find((n) => n.title === `${P} links`)!;
    const link = (await attached(api, note.id)).find((a) => a.kind === "link")!;
    expect(link.provider).toBe("youtube");
    expect(link.preview_key).toBeTruthy();

    // Select the link explicitly to inspect its card; adding it kept the note.
    await selectBySearch(page, link.filename);
    await expect(page.getByTestId("link-card-title")).toContainText("youtube.com");
    // No iframe until the user explicitly asks for it.
    await expect(page.locator("iframe")).toHaveCount(0);
    let embedRequest: { url: string; headers: Record<string, string> } | null = null;
    await page.route("https://www.youtube-nocookie.com/**", async (route) => {
      embedRequest = {
        url: route.request().url(),
        headers: route.request().headers(),
      };
      await route.fulfill({
        status: 200,
        contentType: "text/html",
        body: "<!doctype html><title>embed stub</title>",
      });
    });
    await page.getByTestId("link-play").click();
    const frame = page.locator("iframe");
    await expect(frame).toHaveCount(1);
    await expect(frame).toHaveAttribute("src", /youtube-nocookie\.com\/embed\/abc123/);
    // YouTube's player returns Error 153 without a Referer. The embed sends
    // only the app origin (not the path/query) as required by YouTube.
    await expect(frame).toHaveAttribute("referrerpolicy", "strict-origin-when-cross-origin");
    await expect.poll(() => embedRequest !== null).toBe(true);
    expect(embedRequest!.url).toContain("/embed/abc123");
    const referer = embedRequest!.headers.referer;
    expect(referer).toBeTruthy();
    const refURL = new URL(referer);
    expect(refURL.origin).toBe(new URL(page.url()).origin);
    expect(refURL.pathname).toBe("/");
    expect(refURL.search).toBe("");
  });

  test("a map link extracts coordinates and loads OSM only on demand", async ({ page, api }) => {
    await openApp(page);
    await selectBySearch(page, `${P} links`);
    await page.getByTestId("add-link").click();
    await page.getByTestId("link-url").fill("https://www.google.com/maps/@50.45,30.52,15z");
    await page.getByTestId("link-add").click();
    await expect(page.getByTestId("link-dialog")).toHaveCount(0);

    await expect(page.getByTestId("status-title")).toHaveText(`${P} links`);
    await expect(page.getByTestId("panel-title")).toHaveText(`${P} links`);
    const snapshot = await graph(api);
    const note = snapshot.notes.find((n) => n.title === `${P} links`)!;
    const map = (await attached(api, note.id)).find((a) => a.provider === "maps")!;
    expect(map.geo).toMatchObject({ lat: 50.45, lng: 30.52, zoom: 15 });

    await selectBySearch(page, map.filename);
    await expect(page.getByTestId("detail-children")).toContainText("50.4500, 30.5200");
    await expect(page.locator("iframe")).toHaveCount(0);
    await page.getByTestId("link-map").click();
    await expect(page.locator("iframe")).toHaveAttribute("src", /openstreetmap\.org\/export\/embed/);
  });

  test("a drawing round-trips strokes and can be edited", async ({ page, api }) => {
    await openApp(page);
    await selectBySearch(page, `${P} links`);
    await page.getByTestId("add-drawing").click();
    await expect(page.getByTestId("drawing-dialog")).toBeVisible();

    const canvas = page.getByTestId("drawing-canvas");
    const box = (await canvas.boundingBox())!;
    await page.mouse.move(box.x + box.width * 0.2, box.y + box.height * 0.2);
    await page.mouse.down();
    await page.mouse.move(box.x + box.width * 0.5, box.y + box.height * 0.5, { steps: 6 });
    await page.mouse.move(box.x + box.width * 0.8, box.y + box.height * 0.3, { steps: 6 });
    await page.mouse.up();
    await page.getByTestId("drawing-save").click();
    await expect(page.getByTestId("drawing-dialog")).toHaveCount(0);

    const snapshot = await graph(api);
    const note = snapshot.notes.find((n) => n.title === `${P} links`)!;
    const drawing = (await attached(api, note.id)).find((a) => a.kind === "drawing")!;
    expect(drawing.source_key).toBeTruthy();
    expect(drawing.mime).toBe("image/png");
    await expect(page.getByTestId("status-title")).toHaveText(`${P} links`);
    await expect(page.getByTestId("panel-title")).toHaveText(`${P} links`);

    await page
      .getByTestId("detail-children")
      .locator('[data-detail-kind="attachment"]')
      .filter({ hasText: drawing.filename })
      .getByRole("button", { name: "edit drawing" })
      .click();
    await expect(page.getByTestId("drawing-dialog")).toBeVisible();
    await page.mouse.move(box.x + box.width * 0.3, box.y + box.height * 0.7);
    await page.mouse.down();
    await page.mouse.move(box.x + box.width * 0.7, box.y + box.height * 0.7, { steps: 5 });
    await page.mouse.up();
    await page.getByTestId("drawing-save").click();
    await expect(page.getByTestId("drawing-dialog")).toHaveCount(0);
    await expect(page.getByTestId("status-title")).toHaveText(`${P} links`);
    await expect(page.getByTestId("panel-title")).toHaveText(`${P} links`);

    const after = (await attached(api, note.id)).find((a) => a.kind === "drawing")!;
    expect(after.source_key).not.toBe(drawing.source_key);
  });
});
