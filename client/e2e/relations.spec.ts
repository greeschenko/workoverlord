import type { Relation } from "../src/api/types";
import { expect, test } from "./fixtures";
import {
  addRelation,
  cleanupPrefix,
  createNote,
  expectCamera,
  graph,
  openApp,
  pick,
  runPrefix,
  selectBySearch,
  setPositions,
} from "./helpers";

const P = runPrefix("Rel");

async function relations(api: Parameters<typeof createNote>[0]): Promise<Relation[]> {
  return (await graph(api)).relations;
}

async function hasRelation(
  api: Parameters<typeof createNote>[0],
  from: string,
  to: string,
  kind: string,
): Promise<boolean> {
  const all = await relations(api);
  return all.some((r) => r.from === from && r.to === to && r.kind === kind);
}

test.describe("relations: create, validate, unlink, focus", () => {
  test.afterAll(async ({ api }) => {
    await cleanupPrefix(api, P);
  });

  test("L creates a part_of edge from the selection", async ({ page, api }) => {
    const target = await createNote(api, { title: `${P} parent` });
    const source = await createNote(api, { title: `${P} child` });

    await openApp(page);
    await selectBySearch(page, source.title);
    await page.keyboard.press("L");
    await pick(page, "part_of");
    await pick(page, target.title);

    await expect.poll(() => hasRelation(api, source.id, target.id, "part_of")).toBe(true);
    await expect(page.getByTestId("panel-relations")).toContainText("RELATIONS (1)");
    await expect(page.getByTestId("detail-children")).toContainText("part_of → (outgoing)");
  });

  test("L creates a depends_on edge", async ({ page, api }) => {
    const target = await createNote(api, { title: `${P} dep-target` });
    const source = await createNote(api, { title: `${P} dep-source` });

    await openApp(page);
    await selectBySearch(page, source.title);
    await page.keyboard.press("L");
    await pick(page, "depends_on");
    await pick(page, target.title);

    await expect.poll(() => hasRelation(api, source.id, target.id, "depends_on")).toBe(true);
    await expect(page.getByTestId("detail-children")).toContainText("depends_on → (outgoing)");
  });

  test("L creates a derived_from edge", async ({ page, api }) => {
    const target = await createNote(api, { title: `${P} lineage` });
    const source = await createNote(api, { title: `${P} derived` });

    await openApp(page);
    await selectBySearch(page, source.title);
    await page.keyboard.press("L");
    await pick(page, "derived_from");
    await pick(page, target.title);

    await expect.poll(() => hasRelation(api, source.id, target.id, "derived_from")).toBe(true);
    await expect(page.getByTestId("detail-children")).toContainText("derived_from → (outgoing)");
  });

  test("related_to is stored canonically regardless of pick order", async ({ page, api }) => {
    const first = await createNote(api, { title: `${P} loose-a` });
    const second = await createNote(api, { title: `${P} loose-b` });

    await openApp(page);
    await selectBySearch(page, first.title);
    await page.keyboard.press("L");
    await pick(page, "related_to");
    await pick(page, second.title);

    const expectedFrom = [first.id, second.id].sort()[0];
    const expectedTo = [first.id, second.id].sort()[1];
    await expect
      .poll(() => hasRelation(api, expectedFrom, expectedTo, "related_to"))
      .toBe(true);
    await expect(page.getByTestId("detail-children")).toContainText("related_to");
  });

  test("the part_of target picker excludes self and descendants", async ({ page, api }) => {
    const parent = await createNote(api, { title: `${P} exclude-parent` });
    const child = await createNote(api, { title: `${P} exclude-child` });
    const grand = await createNote(api, { title: `${P} exclude-grand` });
    await addRelation(api, child.id, parent.id, "part_of");
    await addRelation(api, grand.id, child.id, "part_of");

    await openApp(page);
    await selectBySearch(page, parent.title);
    await page.keyboard.press("L");
    await pick(page, "part_of");

    const items = page.getByTestId("picker-item");
    await expect(items.filter({ hasText: parent.title })).toHaveCount(0);
    await expect(items.filter({ hasText: child.title })).toHaveCount(0);
    await expect(items.filter({ hasText: grand.title })).toHaveCount(0);
    await page.keyboard.press("Escape");
  });

  test("removing a relation from detail children is undoable", async ({ page, api }) => {
    const target = await createNote(api, { title: `${P} unlink-target` });
    const source = await createNote(api, { title: `${P} unlink-source` });
    await addRelation(api, source.id, target.id, "part_of");

    await openApp(page);
    await selectBySearch(page, source.title);
    await expect(page.getByTestId("detail-children")).toContainText(target.title);
    await page.getByRole("button", { name: "remove relation" }).click();
    await expect.poll(() => hasRelation(api, source.id, target.id, "part_of")).toBe(false);
    await expect(page.getByTestId("status-undo")).toHaveText(/u:\d+/);

    await page.keyboard.press("u");
    await expect.poll(() => hasRelation(api, source.id, target.id, "part_of")).toBe(true);
    await expect(page.getByTestId("detail-children")).toContainText(target.title);
  });

  test("gp creates a part_of edge without opening the kind picker", async ({ page, api }) => {
    const target = await createNote(api, { title: `${P} shortcut-target` });
    const source = await createNote(api, { title: `${P} shortcut-source` });

    await openApp(page);
    await selectBySearch(page, source.title);
    await page.keyboard.press("g");
    await page.keyboard.press("p");
    // The target picker is already open with part_of preselected.
    await expect(page.getByTestId("picker-input")).toBeVisible();
    await expect(page.getByTestId("detail-children")).toContainText(source.title);
    await pick(page, target.title);

    await expect.poll(() => hasRelation(api, source.id, target.id, "part_of")).toBe(true);
  });

  test("focus on a relation moves the camera but not the selection", async ({ page, api }) => {
    const target = await createNote(api, { title: `${P} focus-target` });
    const source = await createNote(api, { title: `${P} focus-source` });
    await addRelation(api, source.id, target.id, "part_of");
    await setPositions(api, [
      { id: source.id, x: -500, y: 0 },
      { id: target.id, x: 500, y: 0 },
    ]);

    await openApp(page);
    await selectBySearch(page, source.title);
    const box = await page.getByTestId("map").boundingBox();
    await expectCamera(page, { x: box!.width / 2 + 500 }, 2);
    await page.getByRole("button", { name: "focus relation" }).click();

    await expectCamera(page, { x: box!.width / 2 - 500 }, 2);
    await expect(page.getByTestId("status-title")).toHaveText(source.title);
    await expect(page.getByTestId("panel-title")).toHaveText(source.title);
  });
});
