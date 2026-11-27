import { expect, request, test, type APIRequestContext } from "@playwright/test";
import { seedGraph, selectBySearch } from "./helpers";

async function canvasNodes(request: APIRequestContext) {
  const graph = await (await request.get("/api/v1/graph")).json();
  return new Map<string, { x: number; y: number }>(
    graph.canvas_nodes
      .filter((n: { kind: string }) => n.kind === "note")
      .map((n: { id: string; x: number; y: number }) => [n.id, { x: n.x, y: n.y }]),
  );
}

test.describe("canvas: position mode, subtree selection, camera focus, attachments", () => {
  let ids: { root: string; child: string; leaf: string };
  let api: APIRequestContext;

  test.beforeAll(async ({}, testInfo) => {
    api = await request.newContext({ baseURL: testInfo.project.use.baseURL as string });
    ids = await seedGraph(api, "Canvas");
    // Upload a real (tiny) PNG so preview/focus have a file node.
    await api.post(`/api/v1/notes/${ids.leaf}/attachments`, {
      multipart: {
        file: {
          name: "e2e.png",
          mimeType: "image/png",
          buffer: Buffer.from(
            "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==",
            "base64",
          ),
        },
      },
    });
  });

  test.afterAll(async () => {
    await api.dispose();
  });

  test("M + j nudges the selection by 24px and persists it", async ({ page, request }) => {
    await page.goto("/");
    await page.keyboard.press("Escape");
    await page.keyboard.press("Control+a"); // persist a full layout first
    await page.waitForTimeout(800);

    await selectBySearch(page, "Canvas leaf");
    let before = await canvasNodes(request);
    if (!before.has(ids.leaf)) {
      // Ensure a position exists by nudging once.
      await page.keyboard.press("M");
      await page.keyboard.press("j");
      await page.waitForTimeout(500);
      await page.keyboard.press("Escape");
      before = await canvasNodes(request);
    }
    const start = before.get(ids.leaf)!;

    await page.keyboard.press("M");
    await expect(page.locator("body")).toContainText("MOVE");
    const put = page.waitForRequest(
      (r) => r.url().includes("/canvas/nodes") && r.method() === "PUT",
    );
    await page.keyboard.press("j");
    await put;
    await page.waitForTimeout(300);
    await page.keyboard.press("Escape");

    const after = await canvasNodes(request);
    const end = after.get(ids.leaf)!;
    expect(Math.round(end.y - start.y)).toBe(24);
    expect(Math.round(end.x - start.x)).toBe(0);
  });

  test("V selects the subtree and reports its size", async ({ page }) => {
    await page.goto("/");
    await selectBySearch(page, "Canvas child");
    await page.keyboard.press("V");
    await expect(page.locator("body")).toContainText("2 selected");
    await page.keyboard.press("Escape");
  });

  test("focus on a relation centres without changing the selection", async ({ page }) => {
    await page.goto("/");
    await selectBySearch(page, "Canvas child");
    // Search confirm already opens the detail panel.
    await expect(page.locator("aside")).toBeVisible();
    const focus = page.locator('[aria-label="focus relation"]').first();
    await expect(focus).toBeVisible();
    await focus.click();
    await expect(page.locator("body")).toContainText("Canvas child");
    await expect(page.locator("aside")).toContainText("RELATIONS");
  });

  test("attachment preview opens the lightbox", async ({ page }) => {
    await page.goto("/");
    await selectBySearch(page, "Canvas leaf");
    await expect(page.locator("aside")).toBeVisible();
    const preview = page.locator('[aria-label="preview"]').first();
    await expect(preview).toBeVisible();
    await preview.click();
    await expect(page.locator(".MuiDialog-root img[alt='e2e.png']")).toBeVisible();
    await page.keyboard.press("Escape");
  });
});
