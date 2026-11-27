import { expect, request, test, type APIRequestContext } from "@playwright/test";
import { seedGraph, selectBySearch } from "./helpers";

let api: APIRequestContext;

test.describe("editing: rename, tags, body, create, delete + undo", () => {
  test.beforeAll(async ({}, testInfo) => {
    api = await request.newContext({ baseURL: testInfo.project.use.baseURL as string });
    await seedGraph(api, "Edit");
  });

  test.afterAll(async () => {
    await api.dispose();
  });

  test("renames a note with i", async ({ page, request }) => {
    await page.goto("/");
    await selectBySearch(page, "Edit leaf");
    await page.keyboard.press("i");
    const input = page.getByPlaceholder("rename");
    await expect(input).toBeVisible();
    await input.fill("Edit leaf renamed");
    await page.keyboard.press("Enter");
    await expect(page.locator("body")).toContainText("Edit leaf renamed");

    const notes = (await (await request.get("/api/v1/notes")).json()).notes as { title: string }[];
    expect(notes.some((n) => n.title === "Edit leaf renamed")).toBe(true);
  });

  test("edits tags with chips and suggestions", async ({ page, request }) => {
    await page.goto("/");
    await selectBySearch(page, "Edit child");
    await page.keyboard.press("t");
    const input = page.getByPlaceholder(/add tag/i);
    await expect(input).toBeVisible();
    await input.fill("e2e-tag");
    await page.keyboard.press("Enter");
    await expect(page.locator(".MuiChip-label", { hasText: "#e2e-tag" })).toBeVisible();
    await page.keyboard.press("Control+o");

    const notes = (await (await request.get("/api/v1/notes")).json()).notes as {
      title: string;
      tags?: string[];
    }[];
    expect(notes.find((n) => n.title === "Edit child")?.tags).toContain("e2e-tag");
  });

  test("edits and saves the markdown body, then previews it", async ({ page, request }) => {
    await page.goto("/");
    await selectBySearch(page, "Edit child");
    await page.keyboard.press("e");
    const editor = page.locator(".cm-content");
    await expect(editor).toBeVisible();
    await editor.click();
    await page.keyboard.type(" added by playwright");
    await page.getByRole("button", { name: "Save" }).click();
    await page.waitForTimeout(500);

    const notes = (await (await request.get("/api/v1/notes")).json()).notes as {
      title: string;
      body?: string;
    }[];
    expect(notes.find((n) => n.title === "Edit child")?.body).toContain("added by playwright");
  });

  test("creates a sibling and deletes it with one undo", async ({ page, request }) => {
    await page.goto("/");
    await selectBySearch(page, "Edit leaf");
    const before = (await (await request.get("/api/v1/notes")).json()).notes as { title: string }[];

    await page.keyboard.press("o");
    const input = page.getByPlaceholder("rename");
    await expect(input).toBeVisible();
    await input.fill("Edit sibling");
    await page.keyboard.press("Enter");
    await page.waitForTimeout(500);

    let notes = (await (await request.get("/api/v1/notes")).json()).notes as { title: string }[];
    expect(notes.length).toBe(before.length + 1);
    expect(notes.some((n) => n.title === "Edit sibling")).toBe(true);

    await selectBySearch(page, "Edit sibling");
    await page.keyboard.press("d");
    await page.keyboard.press("d");
    await page.waitForTimeout(500);
    notes = (await (await request.get("/api/v1/notes")).json()).notes as { title: string }[];
    expect(notes.some((n) => n.title === "Edit sibling")).toBe(false);

    await page.keyboard.press("u");
    await page.waitForTimeout(700);
    notes = (await (await request.get("/api/v1/notes")).json()).notes as { title: string }[];
    expect(notes.some((n) => n.title === "Edit sibling")).toBe(true);
  });
});
