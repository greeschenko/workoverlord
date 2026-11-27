import { expect, request, test, type APIRequestContext } from "@playwright/test";
import { openProperties, seedGraph, selectBySearch } from "./helpers";

let api: APIRequestContext;

test.describe("shell: embedded SPA, help, search, properties", () => {
  test.beforeAll(async ({}, testInfo) => {
    api = await request.newContext({ baseURL: testInfo.project.use.baseURL as string });
    await seedGraph(api, "Shell");
  });

  test.afterAll(async () => {
    await api.dispose();
  });

  test("serves the app and the health endpoint from one binary", async ({ page }) => {
    await page.goto("/");
    await expect(page.locator("canvas")).toBeVisible();
    await expect(page.locator("body")).toContainText("WorkOverlord");
    await expect(page.locator("body")).toContainText("NORMAL");
  });

  test("help dialog and search overlay do not resize the canvas", async ({ page }) => {
    await page.goto("/");
    const canvas = page.locator("canvas");
    const before = await canvas.boundingBox();

    await page.keyboard.press("?");
    await expect(page.getByText("Keyboard shortcuts")).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(page.getByText("Keyboard shortcuts")).toHaveCount(0);

    await page.keyboard.press("/");
    await expect(page.getByPlaceholder(/search titles/i)).toBeVisible();
    expect(await canvas.boundingBox()).toEqual(before);
    await page.keyboard.press("Escape");

    await page.keyboard.press(":");
    await expect(page.getByPlaceholder(/command/i)).toBeVisible();
    expect(await canvas.boundingBox()).toEqual(before);
    await page.keyboard.press("Escape");
  });

  test("search selects, opens the panel and previews markdown", async ({ page }) => {
    await page.goto("/");
    await selectBySearch(page, "Shell leaf");
    await expect(page.locator("aside")).toContainText("TAGS");
    await page.keyboard.press("p");
    await expect(page.locator(".MuiDialogContent-root h1")).toHaveText("Leaf heading");
    await expect(page.locator(".MuiDialogContent-root strong")).toHaveText("bold");
    await page.keyboard.press("Escape");
  });

  test("properties convert the type and change privacy", async ({ page, request }) => {
    await page.goto("/");
    await selectBySearch(page, "Shell leaf");
    await openProperties(page);
    await page.getByPlaceholder(/filter types/i).fill("type · goal");
    await page.keyboard.press("Enter");
    await expect(page.locator(".MuiModal-root")).toHaveCount(0);
    await expect(page.locator("body")).toContainText("type: goal");

    let notes = (await (await request.get("/api/v1/notes")).json()).notes as { title: string; type: string }[];
    expect(notes.find((n) => n.title === "Shell leaf")?.type).toBe("goal");

    await openProperties(page);
    await page.getByPlaceholder(/filter types/i).fill("privacy · local-ai");
    await page.keyboard.press("Enter");
    await expect(page.locator(".MuiModal-root")).toHaveCount(0);
    const privacyNotes = (await (await request.get("/api/v1/notes")).json()).notes as {
      title: string;
      privacy: string;
    }[];
    expect(privacyNotes.find((n) => n.title === "Shell leaf")?.privacy).toBe("local-ai");
  });

  test("Ctrl+a arranges without plain a doing anything", async ({ page }) => {
    await page.goto("/");
    await page.keyboard.press("Escape");
    let puts = 0;
    page.on("request", (r) => {
      if (r.url().includes("/canvas/nodes") && r.method() === "PUT") puts++;
    });
    await page.keyboard.press("a");
    await page.waitForTimeout(400);
    expect(puts).toBe(0);

    const put = page.waitForRequest(
      (r) => r.url().includes("/canvas/nodes") && r.method() === "PUT",
    );
    await page.keyboard.press("Control+a");
    expect((await put).method()).toBe("PUT");
  });
});
