import type { Note } from "../src/api/types";
import { expect, test } from "./fixtures";
import {
  addRelation,
  camera,
  canvasPut,
  cleanupPrefix,
  clickWorld,
  createNote,
  doubleClickWorld,
  expectCamera,
  expectTitle,
  graph,
  notePositions,
  openApp,
  positionOf,
  runPrefix,
  setPositions,
  worldPoint,
} from "./helpers";

const P = runPrefix("Nav");
let up: Note;
let left: Note;
let center: Note;
let right: Note;
let farRight: Note;
let down: Note;

const POS = {
  up: { x: 0, y: -300 },
  left: { x: -300, y: 0 },
  center: { x: 0, y: 0 },
  right: { x: 300, y: 0 },
  farRight: { x: 600, y: 0 },
  down: { x: 0, y: 300 },
};

test.describe("canvas navigation and camera", () => {
  test.beforeAll(async ({ api }) => {
    up = await createNote(api, { title: `${P} up` });
    left = await createNote(api, { title: `${P} left` });
    center = await createNote(api, { title: `${P} center` });
    right = await createNote(api, { title: `${P} right` });
    farRight = await createNote(api, { title: `${P} far-right` });
    down = await createNote(api, { title: `${P} down` });
    await setPositions(api, [
      { id: up.id, ...POS.up },
      { id: left.id, ...POS.left },
      { id: center.id, ...POS.center },
      { id: right.id, ...POS.right },
      { id: farRight.id, ...POS.farRight },
      { id: down.id, ...POS.down },
    ]);
  });

  test.beforeEach(async ({ api }) => {
    await setPositions(api, [
      { id: up.id, ...POS.up },
      { id: left.id, ...POS.left },
      { id: center.id, ...POS.center },
      { id: right.id, ...POS.right },
      { id: farRight.id, ...POS.farRight },
      { id: down.id, ...POS.down },
    ]);
  });

  test.afterAll(async ({ api }) => {
    await cleanupPrefix(api, P);
  });

  test("hjkl selects the nearest node in each direction", async ({ page }) => {
    await openApp(page);
    await clickWorld(page, POS.center);
    await expectTitle(page, center.title);

    await page.keyboard.press("l");
    await expectTitle(page, right.title);
    await page.keyboard.press("h");
    await expectTitle(page, center.title);
    await page.keyboard.press("j");
    await expectTitle(page, down.title);
    await page.keyboard.press("k");
    await expectTitle(page, center.title);
  });

  test("counts multiply a navigation step", async ({ page }) => {
    await openApp(page);
    await clickWorld(page, POS.left);
    await expectTitle(page, left.title);

    await page.keyboard.press("2");
    await page.keyboard.press("l");
    await expectTitle(page, right.title);
    await page.keyboard.press("3");
    await page.keyboard.press("h");
    await expectTitle(page, left.title);
  });

  test("gg and G jump to the first and last root", async ({ page }) => {
    await openApp(page);
    await page.keyboard.press("g");
    await page.keyboard.press("g");
    await expectTitle(page, up.title);
    await page.keyboard.press("G");
    await expectTitle(page, down.title);
  });

  test("zz and Enter centre the selection", async ({ page }) => {
    await openApp(page);
    await clickWorld(page, POS.center);
    const box = await page.getByTestId("map").boundingBox();

    await page.keyboard.press("ArrowRight");
    await page.keyboard.press("ArrowRight");
    await page.keyboard.press("z");
    await page.keyboard.press("z");
    await expectCamera(page, { x: box!.width / 2, y: box!.height / 2 }, 2);

    await page.keyboard.press("ArrowLeft");
    await page.keyboard.press("ArrowLeft");
    await page.keyboard.press("Enter");
    await expectCamera(page, { x: box!.width / 2, y: box!.height / 2 }, 2);
  });

  test("arrow keys pan by 80px", async ({ page }) => {
    await openApp(page);
    const before = await camera(page);

    await page.keyboard.press("ArrowRight");
    await expectCamera(page, { x: before.x - 80 }, 1);
    await page.keyboard.press("ArrowLeft");
    await expectCamera(page, { x: before.x }, 1);
    await page.keyboard.press("ArrowUp");
    await expectCamera(page, { y: before.y + 80 }, 1);
    await page.keyboard.press("ArrowDown");
    await expectCamera(page, { y: before.y }, 1);
  });

  test("+ / = / - / 0 control zoom", async ({ page }) => {
    await openApp(page);
    await expectCamera(page, { zoom: 1 }, 0.001);

    await page.keyboard.press("=");
    await expectCamera(page, { zoom: 1.25 }, 0.001);
    await page.keyboard.press("-");
    await expectCamera(page, { zoom: 1 }, 0.001);
    await page.keyboard.press("-");
    await expectCamera(page, { zoom: 0.8 }, 0.001);
    await page.keyboard.press("0");
    await expectCamera(page, { zoom: 1 }, 0.001);
  });

  test("f fits every node inside the canvas", async ({ page, api }) => {
    await openApp(page);
    await page.keyboard.press("f");
    await expect.poll(async () => (await camera(page)).zoom).not.toBe(1);

    const box = await page.getByTestId("map").boundingBox();
    const positions = await notePositions(api);
    for (const note of [up, left, center, right, farRight, down]) {
      const pos = positions.get(`note:${note.id}`)!;
      const point = await worldPoint(page, pos);
      expect(point.x).toBeGreaterThanOrEqual(box!.x);
      expect(point.x).toBeLessThanOrEqual(box!.x + box!.width);
      expect(point.y).toBeGreaterThanOrEqual(box!.y);
      expect(point.y).toBeLessThanOrEqual(box!.y + box!.height);
    }
  });

  test("detail pseudo-children do not reserve a right inset for centring", async ({ page }) => {
    await openApp(page);
    await clickWorld(page, POS.center);
    await doubleClickWorld(page, POS.center);
    await expect(page.getByTestId("detail-children")).toBeVisible();

    const box = await page.getByTestId("map").boundingBox();
    await page.keyboard.press("z");
    await page.keyboard.press("z");
    await expectCamera(
      page,
      { x: box!.width / 2, y: box!.height / 2 },
      2,
    );
  });

  test("Ctrl+a with no selection persists a whole-map arrange", async ({ page, api }) => {
    await openApp(page);
    await page.keyboard.press("Escape");
    const before = (await graph(api)).etag;

    const put = canvasPut(page);
    await page.keyboard.press("Control+a");
    const request = await put;
    const payload = request.postDataJSON() as { nodes: { id: string }[] };

    expect(payload.nodes.length).toBeGreaterThanOrEqual(6);
    const ids = new Set(payload.nodes.map((n) => n.id));
    for (const note of [up, left, center, right, farRight, down]) {
      expect(ids.has(note.id)).toBe(true);
    }
    await expect.poll(async () => (await graph(api)).etag).not.toBe(before);
  });

  test("Ctrl+a with a selection arranges only that subtree", async ({ page, api }) => {
    await addRelation(api, up.id, center.id, "part_of");
    await openApp(page);
    await clickWorld(page, POS.center);
    await expectTitle(page, center.title);

    const foreign = {
      left: await positionOf(api, left.id),
      right: await positionOf(api, right.id),
      farRight: await positionOf(api, farRight.id),
      down: await positionOf(api, down.id),
    };

    const put = canvasPut(page);
    await page.keyboard.press("Control+a");
    const request = await put;
    const payload = request.postDataJSON() as { nodes: { id: string }[] };
    const ids = new Set(payload.nodes.map((n) => n.id));

    expect(ids).toEqual(new Set([center.id, up.id]));
    expect(await positionOf(api, left.id)).toEqual(foreign.left);
    expect(await positionOf(api, right.id)).toEqual(foreign.right);
    expect(await positionOf(api, farRight.id)).toEqual(foreign.farRight);
    expect(await positionOf(api, down.id)).toEqual(foreign.down);
  });

  test("the first hjkl starts from a visible node on a large map", async ({ page, api }) => {
    const far = await createNote(api, { title: `${P} far-away` });
    await setPositions(api, [{ id: far.id, x: 0, y: -6000 }]);

    await openApp(page);
    await page.keyboard.press("j");
    await expectTitle(page, center.title);
  });
});
