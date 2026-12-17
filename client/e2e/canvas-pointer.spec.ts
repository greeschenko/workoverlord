import type { Note } from "../src/api/types";
import { expect, test } from "./fixtures";
import {
  addRelation,
  camera,
  cleanupPrefix,
  clickWorld,
  createNote,
  doubleClickWorld,
  dragWorld,
  expectCamera,
  expectPosition,
  expectTitle,
  openApp,
  positionOf,
  reloadApp,
  runPrefix,
  selectBySearch,
  setPositions,
} from "./helpers";

const P = runPrefix("Pointer");
let a: Note;
let b: Note;
let d: Note;

const POS = {
  a: { x: 0, y: 0 },
  b: { x: 150, y: 0 },
  d: { x: 0, y: 140 },
};

test.describe("canvas pointer interaction", () => {
  test.beforeAll(async ({ api }) => {
    a = await createNote(api, { title: `${P} alpha` });
    b = await createNote(api, { title: `${P} beta` });
    d = await createNote(api, { title: `${P} delta` });
    await addRelation(api, d.id, a.id, "part_of");
    await setPositions(api, [
      { id: a.id, ...POS.a },
      { id: b.id, ...POS.b },
      { id: d.id, ...POS.d },
    ]);
  });

  test.beforeEach(async ({ api }) => {
    await setPositions(api, [
      { id: a.id, ...POS.a },
      { id: b.id, ...POS.b },
      { id: d.id, ...POS.d },
    ]);
  });

  test.afterAll(async ({ api }) => {
    await cleanupPrefix(api, P);
  });

  test("clicking a node selects; clicking the background closes details and clears it", async ({ page }) => {
    await openApp(page);
    await clickWorld(page, POS.a);
    await expectTitle(page, a.title);
    await clickWorld(page, POS.b);
    await expectTitle(page, b.title);
    await page.keyboard.press("Space");
    await expect(page.getByTestId("detail-children")).toBeVisible();

    const box = await page.getByTestId("map").boundingBox();
    await page.mouse.click(box!.x + 30, box!.y + 30);
    await expect(page.getByTestId("detail-children")).toHaveCount(0);
    await expectTitle(page, "no selection");
  });

  test("dragging a node persists the exact delta", async ({ page, api }) => {
    await openApp(page);
    await clickWorld(page, POS.a);
    const before = await camera(page);
    await dragWorld(page, POS.a, { x: POS.a.x + 60, y: POS.a.y + 40 });

    await expectPosition(api, a.id, { x: POS.a.x + 60, y: POS.a.y + 40 });
    await expectTitle(page, a.title);
    expect(await camera(page)).toEqual(before);
  });

  test("dragging the background pans the camera without clearing the selection", async ({ page }) => {
    await openApp(page);
    await clickWorld(page, POS.a);
    await expectTitle(page, a.title);
    const before = await camera(page);
    const box = await page.getByTestId("map").boundingBox();

    await page.mouse.move(box!.x + 40, box!.y + 40);
    await page.mouse.down();
    await page.mouse.move(box!.x + 120, box!.y + 90, { steps: 6 });
    await page.mouse.up();

    const after = await camera(page);
    expect(after.x).toBeCloseTo(before.x + 80, 0);
    expect(after.y).toBeCloseTo(before.y + 50, 0);
    await expectTitle(page, a.title);
  });

  test("double-click toggles the detail pseudo-children for that node", async ({ page }) => {
    await openApp(page);
    await doubleClickWorld(page, POS.a);
    await expect(page.getByTestId("detail-children")).toBeVisible();
    await expect(page.getByTestId("panel-title")).toHaveText(a.title);

    await doubleClickWorld(page, POS.a);
    await expect(page.getByTestId("detail-children")).toHaveCount(0);
  });

  test("V plus drag moves the whole subtree and persists it", async ({ page, api }) => {
    await openApp(page);
    await clickWorld(page, POS.a);
    await page.keyboard.press("V");
    await expect(page.getByTestId("status-selection")).toHaveText("2 selected");

    await dragWorld(page, POS.a, { x: POS.a.x + 80, y: POS.a.y + 40 });
    await expectPosition(api, a.id, { x: 80, y: 40 });
    await expectPosition(api, d.id, { x: 80, y: 180 });

    await reloadApp(page);
    await selectBySearch(page, a.title);
    const box = await page.getByTestId("map").boundingBox();
    await expectCamera(
      page,
      { x: box!.width / 2 - 80, y: box!.height / 2 - 40 },
      2,
    );
    expect(await positionOf(api, d.id)).toEqual({ x: 80, y: 180 });
  });
});
