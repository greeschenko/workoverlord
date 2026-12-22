import type { Attachment, Note } from "../src/api/types";
import { expect, test } from "./fixtures";
import {
  cleanupPrefix,
  createNote,
  expectNote,
  openApp,
  openPalette,
  openSearch,
  pick,
  runPrefix,
  selectBySearch,
  textFile,
  uploadFile,
} from "./helpers";

const P = runPrefix("Search");
let alpha: Note;
let beta: Note;
let matchOne: Note;
let matchTwo: Note;
let file: Attachment;

test.describe("search and command palette", () => {
  test.beforeAll(async ({ api }) => {
    alpha = await createNote(api, {
      title: `${P} alpha`,
      type: "goal",
      body: "alpha body",
      tags: ["red", "shared"],
    });
    beta = await createNote(api, {
      title: `${P} beta`,
      body: "beta body",
      tags: ["shared"],
    });
    await createNote(api, { title: `${P} gamma`, tags: ["blue"] });
    matchOne = await createNote(api, { title: `${P} match one` });
    matchTwo = await createNote(api, { title: `${P} match two` });
    file = await uploadFile(api, alpha.id, textFile(`${P}-notes.txt`));
  });

  test.afterAll(async ({ api }) => {
    await cleanupPrefix(api, P);
  });

  test("search by title shows type and tags, then opens detail children", async ({ page }) => {
    await openApp(page);
    await openSearch(page, alpha.title);
    const item = page.getByTestId("picker-item").filter({ hasText: alpha.title }).first();
    await expect(item).toContainText("goal");
    await expect(item).toContainText("#red");
    await item.click();
    await expect(page.getByTestId("status-title")).toHaveText(alpha.title);
    await expect(page.getByTestId("panel-title")).toHaveText(alpha.title);
    await expect(page.getByTestId("detail-children")).toContainText("#red");
  });

  test("search operators filter results, show removable chips and remember recent queries", async ({ page }) => {
    await openApp(page);
    await openSearch(page, "type:info tag:shared");
    await expect(page.getByTestId("picker-item").filter({ hasText: beta.title })).toBeVisible();
    await expect(page.getByTestId("picker-item").filter({ hasText: alpha.title })).toHaveCount(0);
    await expect(page.getByTestId("search-filter-chip")).toHaveCount(2);

    await page
      .getByTestId("search-filter-chip")
      .filter({ hasText: "type:info" })
      .locator(".MuiChip-deleteIcon")
      .click();
    await expect(page.getByTestId("picker-input")).toHaveValue("tag:shared");
    await expect(page.getByTestId("picker-item").filter({ hasText: alpha.title })).toBeVisible();

    await page.getByTestId("picker-item").filter({ hasText: beta.title }).click();
    await expect(page.getByTestId("status-title")).toHaveText(beta.title);
    await page.keyboard.press("/");
    const recent = page.getByTestId("search-recent-chip").filter({ hasText: "tag:shared" });
    await expect(recent).toBeVisible();
    await recent.click();
    await expect(page.getByTestId("picker-input")).toHaveValue("tag:shared");
    await expect(page.getByTestId("picker-item").filter({ hasText: alpha.title })).toBeVisible();
  });

  test("invalid search operator shows a clear query error", async ({ page }) => {
    await openApp(page);
    await openSearch(page, "unknown:value");
    await expect(page.getByTestId("search-query-error")).toContainText(/unknown search operator/i);
    await expect(page.getByText("Invalid search query")).toBeVisible();
  });

  test("search matches tags", async ({ page }) => {
    await openApp(page);
    await openSearch(page, "red");
    const item = page.getByTestId("picker-item").filter({ hasText: alpha.title }).first();
    await expect(item).toBeVisible();
    await item.click();
    await expect(page.getByTestId("detail-children")).toContainText("#red");
  });

  test("search matches files and opens the file detail children", async ({ page }) => {
    await openApp(page);
    await openSearch(page, file.filename);
    await pick(page, file.filename);
    await expect(page.getByTestId("panel-title")).toHaveText(file.filename);
    await expect(page.getByTestId("detail-children")).toContainText("mime");
    await expect(page.getByTestId("detail-children")).toContainText("text/plain");
  });

  test("search with no matches stays open and Esc closes it", async ({ page }) => {
    await openApp(page);
    await openSearch(page, "zzz-definitely-no-match-zzz");
    await expect(page.getByText("No matches")).toBeVisible();
    await expect(page.getByTestId("picker-input")).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(page.getByTestId("picker-input")).toHaveCount(0);
  });

  test("Esc restores the selection that was active before search", async ({ page }) => {
    await openApp(page);
    await selectBySearch(page, alpha.title);
    await page.keyboard.press("Escape"); // close details, keep the selection
    await expect(page.getByTestId("status-title")).toHaveText(alpha.title);

    await openSearch(page, beta.title);
    await expect(page.getByTestId("status-title")).toHaveText(beta.title);
    await page.keyboard.press("Escape");
    await expect(page.getByTestId("status-title")).toHaveText(alpha.title);
  });

  test("n and N cycle through the last search matches", async ({ page }) => {
    await openApp(page);
    await openSearch(page, `${P} match`);
    await pick(page, matchOne.title);
    await expect(page.getByTestId("status-title")).toHaveText(matchOne.title);

    await page.keyboard.press("n");
    await expect(page.getByTestId("status-title")).toHaveText(matchTwo.title);
    await page.keyboard.press("N");
    await expect(page.getByTestId("status-title")).toHaveText(matchOne.title);
  });

  test("the palette filters and runs a command", async ({ page, api }) => {
    await openApp(page);
    await selectBySearch(page, beta.title);
    await page.keyboard.press("Escape"); // palette needs details out of the way, selection stays
    await openPalette(page, "rename");
    await expect(page.getByTestId("picker-item").filter({ hasText: "Rename note" })).toBeVisible();
    await pick(page, "Rename note");

    const input = page.getByPlaceholder("rename");
    await expect(input).toBeVisible();
    await input.fill(`${P} beta renamed`);
    await page.keyboard.press("Enter");
    await expectNote(api, `${P} beta renamed`);
    await expect(page.getByTestId("status-title")).toHaveText(`${P} beta renamed`);
  });

  test("commands that need a note are hidden without a selection", async ({ page }) => {
    await openApp(page);
    await expect(page.getByTestId("status-title")).toHaveText("no selection");
    await openPalette(page, "rename");
    await expect(page.getByText("No matching command")).toBeVisible();
    await page.getByTestId("picker-input").fill("properties");
    await expect(page.getByText("No matching command")).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(page.getByTestId("picker-input")).toHaveCount(0);
  });

  test("Ctrl+P is the palette alias", async ({ page }) => {
    await openApp(page);
    await page.keyboard.press("Control+p");
    await expect(page.getByTestId("picker-input")).toBeVisible();
    await expect(page.getByTestId("picker-item").filter({ hasText: "Arrange map" })).toBeVisible();
    await page.keyboard.press("Escape");
  });

  test("Ctrl+j moves the palette highlight and Enter runs it", async ({ page, api }) => {
    await openApp(page);
    await selectBySearch(page, alpha.title);
    await page.keyboard.press("Escape");
    await openPalette(page, "new");
    await page.keyboard.press("Control+j");
    await page.keyboard.press("Enter");

    const input = page.getByPlaceholder("rename");
    await expect(input).toBeVisible();
    await input.fill(`${P} palette sibling`);
    await page.keyboard.press("Enter");
    await expectNote(api, `${P} palette sibling`);
  });

  test("search rows are one line: title left, type and tags right", async ({ page }) => {
    await openApp(page);
    await openSearch(page, alpha.title);
    const row = page.getByTestId("picker-item").filter({ hasText: alpha.title }).first();
    await expect(row).toBeVisible();
    const title = row.getByTestId("picker-item-title");
    const meta = row.getByTestId("picker-item-meta");
    await expect(title).toHaveText(alpha.title);
    await expect(meta).toHaveText("goal");
    await expect(row).toContainText("#red");

    const t = await title.boundingBox();
    const m = await meta.boundingBox();
    expect(t).toBeTruthy();
    expect(m).toBeTruthy();
    expect(Math.abs(t!.y + t!.height / 2 - (m!.y + m!.height / 2))).toBeLessThan(3);
    expect((await row.boundingBox())!.height).toBeLessThan(44);
  });

  test("Ctrl+j scrolls the active search row into view", async ({ page, api }) => {
    for (let i = 0; i < 18; i++) {
      await createNote(api, { title: `${P} scroll-${String(i).padStart(2, "0")}` });
    }
    await openApp(page);
    await openSearch(page, `${P} scroll`);
    for (let i = 0; i < 12; i++) await page.keyboard.press("Control+j");

    const list = page.getByTestId("picker-list");
    const selected = page.locator('[data-testid="picker-item"].Mui-selected');
    await expect(selected).toBeVisible();
    const listBox = await list.boundingBox();
    const rowBox = await selected.boundingBox();
    expect(listBox).toBeTruthy();
    expect(rowBox).toBeTruthy();
    expect(rowBox!.y).toBeGreaterThanOrEqual(listBox!.y - 1);
    expect(rowBox!.y + rowBox!.height).toBeLessThanOrEqual(listBox!.y + listBox!.height + 1);
    expect(await list.evaluate((el) => el.scrollTop)).toBeGreaterThan(0);
  });
});
