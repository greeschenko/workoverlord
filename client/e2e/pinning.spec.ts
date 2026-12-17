import type { Note } from "../src/api/types";
import { expect, test } from "./fixtures";
import {
  cleanupPrefix,
  clickWorld,
  createNote,
  expectPosition,
  expectTitle,
  graph,
  openApp,
  positionOf,
  reloadApp,
  runPrefix,
  selectBySearch,
  setPositions,
} from "./helpers";

const P = runPrefix("Pin");
let a: Note;
let b: Note;

const POS = {
  a: { x: 400, y: 100 },
  b: { x: -400, y: -100 },
};

async function pinnedOf(api: Parameters<typeof createNote>[0], id: string): Promise<boolean> {
  const snap = await graph(api);
  return snap.canvas_nodes.find((n) => n.kind === "note" && n.id === id)?.pinned ?? false;
}

test.describe("pinned positions survive arrange", () => {
  test.beforeAll(async ({ api }) => {
    a = await createNote(api, { title: `${P} alpha` });
    b = await createNote(api, { title: `${P} beta` });
  });

  test.beforeEach(async ({ api }) => {
    await setPositions(api, [
      { id: a.id, ...POS.a },
      { id: b.id, ...POS.b },
    ]);
  });

  test.afterAll(async ({ api }) => {
    await cleanupPrefix(api, P);
  });

  test("S pins a node, arrange leaves it, unpin lets arrange move it", async ({ page, api }) => {
    await openApp(page);
    await clickWorld(page, POS.a);
    await expectTitle(page, a.title);

    await page.keyboard.press("S");
    await expect.poll(() => pinnedOf(api, a.id)).toBe(true);
    await expectPosition(api, a.id, POS.a);
    await page.keyboard.press("Escape"); // clear selection: Ctrl+a then arranges the whole map

    await page.keyboard.press("Control+a");
    await expectPosition(api, a.id, POS.a);
    const movedB = await positionOf(api, b.id);
    expect(Math.hypot(movedB.x - POS.b.x, movedB.y - POS.b.y)).toBeGreaterThan(1);

    await selectBySearch(page, a.title);
    await page.keyboard.press("S");
    await expect.poll(() => pinnedOf(api, a.id)).toBe(false);
    await page.keyboard.press("Escape"); // close detail children
    await page.keyboard.press("Escape"); // clear selection
    await page.keyboard.press("Control+a");
    await expect
      .poll(async () => {
        const p = await positionOf(api, a.id);
        return Math.hypot(p.x - POS.a.x, p.y - POS.a.y);
      })
      .toBeGreaterThan(1);
  });

  test("the detail children expose Pin/Unpin", async ({ page, api }) => {
    await openApp(page);
    await selectBySearch(page, a.title);
    await page.getByRole("button", { name: "Pin", exact: true }).click();
    await expect.poll(() => pinnedOf(api, a.id)).toBe(true);
    await expect(page.getByRole("button", { name: "Unpin", exact: true })).toBeVisible();

    await page.getByRole("button", { name: "Unpin", exact: true }).click();
    await expect.poll(() => pinnedOf(api, a.id)).toBe(false);
    await expect(page.getByRole("button", { name: "Pin", exact: true })).toBeVisible();
  });

  test("pinning persists across a reload", async ({ page, api }) => {
    await openApp(page);
    await clickWorld(page, POS.a);
    await page.keyboard.press("S");
    await expect.poll(() => pinnedOf(api, a.id)).toBe(true);

    await reloadApp(page);
    expect(await pinnedOf(api, a.id)).toBe(true);
    await page.keyboard.press("Control+a");
    await expectPosition(api, a.id, POS.a);
  });
});
