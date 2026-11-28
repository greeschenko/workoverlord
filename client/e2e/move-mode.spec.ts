import type { Note } from "../src/api/types";
import { expect, test } from "./fixtures";
import {
  addRelation,
  cleanupPrefix,
  clickWorld,
  createNote,
  expectNote,
  expectPosition,
  expectTitle,
  openApp,
  runPrefix,
  setPositions,
} from "./helpers";

const P = runPrefix("Move");
let parent: Note;
let child: Note;

const POS = {
  parent: { x: 0, y: 0 },
  child: { x: 0, y: 140 },
};

test.describe("position mode (M)", () => {
  test.beforeAll(async ({ api }) => {
    parent = await createNote(api, { title: `${P} parent` });
    child = await createNote(api, { title: `${P} child` });
    await addRelation(api, child.id, parent.id, "part_of");
  });

  test.beforeEach(async ({ api }) => {
    await setPositions(api, [
      { id: parent.id, ...POS.parent },
      { id: child.id, ...POS.child },
    ]);
  });

  test.afterAll(async ({ api }) => {
    await cleanupPrefix(api, P);
  });

  test("M enters MOVE, j nudges 24px and Esc leaves", async ({ page, api }) => {
    await openApp(page);
    await clickWorld(page, POS.parent);
    await page.keyboard.press("M");
    await expect(page.getByTestId("status-mode")).toHaveText("MOVE");

    await page.keyboard.press("j");
    await expectPosition(api, parent.id, { x: 0, y: 24 });

    await page.keyboard.press("Escape");
    await expect(page.getByTestId("status-mode")).toHaveText("NORMAL");
    await expectPosition(api, parent.id, { x: 0, y: 24 });
  });

  test("counts multiply the nudge; J uses the 120px step", async ({ page, api }) => {
    await openApp(page);
    await clickWorld(page, POS.parent);
    await page.keyboard.press("M");

    await page.keyboard.press("3");
    await page.keyboard.press("j");
    await expectPosition(api, parent.id, { x: 0, y: 72 });
    await page.keyboard.press("J");
    await expectPosition(api, parent.id, { x: 0, y: 192 });
  });

  test("H J K L are the large-step variants", async ({ page, api }) => {
    await openApp(page);
    await clickWorld(page, POS.parent);
    await page.keyboard.press("M");

    await page.keyboard.press("L");
    await expectPosition(api, parent.id, { x: 120, y: 0 });
    await page.keyboard.press("K");
    await expectPosition(api, parent.id, { x: 120, y: -120 });
    await page.keyboard.press("H");
    await expectPosition(api, parent.id, { x: 0, y: -120 });
    await page.keyboard.press("J");
    await expectPosition(api, parent.id, { x: 0, y: 0 });
  });

  test("a visual selection is nudged together", async ({ page, api }) => {
    await openApp(page);
    await clickWorld(page, POS.parent);
    await page.keyboard.press("V");
    await expect(page.getByTestId("status-selection")).toHaveText("2 selected");
    await page.keyboard.press("M");
    await page.keyboard.press("j");

    await expectPosition(api, parent.id, { x: 0, y: 24 });
    await expectPosition(api, child.id, { x: 0, y: 164 });
  });

  test("editing keys are inert in MOVE mode", async ({ page, api }) => {
    await openApp(page);
    await clickWorld(page, POS.parent);
    await page.keyboard.press("M");

    await page.keyboard.press("d");
    await page.keyboard.press("d");
    await page.keyboard.press("i");
    await page.keyboard.press("t");
    await expect(page.getByPlaceholder("rename")).toHaveCount(0);
    await expect(page.getByPlaceholder(/add tag/i)).toHaveCount(0);
    await expectNote(api, parent.title);
    await expectTitle(page, parent.title);
    await expect(page.getByTestId("status-mode")).toHaveText("MOVE");

    await page.keyboard.press("M");
    await expect(page.getByTestId("status-mode")).toHaveText("NORMAL");
  });
});
