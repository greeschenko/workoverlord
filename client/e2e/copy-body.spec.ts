import { expect, test } from "./fixtures";
import {
  cleanupPrefix,
  createNote,
  openApp,
  runPrefix,
  selectBySearch,
} from "./helpers";

test.use({ permissions: ["clipboard-read", "clipboard-write"] });

const P = runPrefix("Copy");
const BODY = [
  "# Heading",
  "",
  "Some **bold** text and [a link](https://example.com).",
  "",
  "- first item",
  "- second item",
].join("\n");
const PLAIN = [
  "Heading",
  "Some bold text and a link.",
  "- first item\n- second item",
].join("\n\n");

async function clipboard(page: import("@playwright/test").Page): Promise<string> {
  return page.evaluate(() => navigator.clipboard.readText());
}

test.describe("copy body text", () => {
  test.afterAll(async ({ api }) => {
    await cleanupPrefix(api, P);
  });

  test("detail and preview buttons copy the full body as plain text", async ({ page, api }) => {
    const note = await createNote(api, { title: `${P} full`, body: BODY });
    await openApp(page);
    await selectBySearch(page, note.title);

    const detailCopy = page.getByTestId("copy-body-detail");
    await expect(detailCopy).toBeVisible();
    await detailCopy.click();
    await expect(detailCopy).toHaveText("Copied");
    expect(await clipboard(page)).toBe(PLAIN);

    await page.keyboard.press("p");
    await expect(page.getByTestId("preview-body")).toBeVisible();
    await page.evaluate(() => navigator.clipboard.writeText(""));
    const previewCopy = page.getByTestId("copy-body-preview");
    await previewCopy.click();
    await expect(previewCopy).toHaveText("Copied");
    expect(await clipboard(page)).toBe(PLAIN);
    await page.keyboard.press("Escape");
    await expect(page.getByTestId("preview-body")).toHaveCount(0);
  });

  test("preview allows partial selection and Ctrl+Y copies the whole body", async ({ page, api }) => {
    const note = await createNote(api, { title: `${P} partial`, body: BODY });
    await openApp(page);
    await selectBySearch(page, note.title);

    await page.keyboard.press("p");
    const preview = page.getByTestId("preview-body");
    await expect(preview).toBeVisible();
    const bold = preview.getByText("bold", { exact: true });
    await bold.dblclick();
    await page.keyboard.press("Control+c");
    expect(await clipboard(page)).toBe("bold");
    await page.keyboard.press("Escape");
    await expect(preview).toHaveCount(0);

    await page.evaluate(() => navigator.clipboard.writeText(""));
    await page.keyboard.press("Control+y");
    await expect(page.getByTestId("copy-notice")).toContainText("Body copied as plain text");
    expect(await clipboard(page)).toBe(PLAIN);
  });

  test("empty bodies disable copy and report no text on the shortcut", async ({ page, api }) => {
    const note = await createNote(api, { title: `${P} empty` });
    await openApp(page);
    await selectBySearch(page, note.title);

    await expect(page.getByTestId("copy-body-detail")).toHaveCount(0);
    await page.keyboard.press("p");
    await expect(page.getByTestId("copy-body-preview")).toBeDisabled();
    await page.keyboard.press("Escape");
    await expect(page.getByTestId("copy-body-preview")).toHaveCount(0);

    await page.keyboard.press("Control+y");
    await expect(page.getByTestId("error-banner")).toContainText(/no body text/i);
  });
});
