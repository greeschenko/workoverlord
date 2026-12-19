import { expect, test } from "./fixtures";
import {
  addRelation,
  camera,
  cleanupPrefix,
  clickWorld,
  createNote,
  doubleClickWorld,
  graph,
  openApp,
  runPrefix,
  selectBySearch,
  setPositions,
  textFile,
  uploadFile,
  worldPoint,
} from "./helpers";

const P = runPrefix("Details");

const POS = {
  a: { x: 0, y: 0 },
  b: { x: 420, y: 0 },
};

test.describe("detail pseudo-children", () => {
  test.afterAll(async ({ api }) => {
    await cleanupPrefix(api, P);
  });

  test("only Space or double-click opens them; single click just selects", async ({ page, api }) => {
    const a = await createNote(api, { title: `${P} alpha` });
    const b = await createNote(api, { title: `${P} beta`, body: "beta body" });
    await setPositions(api, [
      { id: a.id, ...POS.a },
      { id: b.id, ...POS.b },
    ]);

    await openApp(page);
    await clickWorld(page, POS.a);
    await expect(page.getByTestId("detail-children")).toHaveCount(0);

    await page.keyboard.press("Space");
    await expect(page.getByTestId("detail-children")).toBeVisible();
    await expect(page.getByTestId("panel-type")).toHaveText("type: info");

    // Esc closes the pseudo-children first and keeps the selection.
    await page.keyboard.press("Escape");
    await expect(page.getByTestId("detail-children")).toHaveCount(0);
    await expect(page.getByTestId("status-title")).toHaveText(a.title);

    // Double-click selects another node and opens its children.
    await doubleClickWorld(page, POS.b);
    await expect(page.getByTestId("detail-children")).toBeVisible();
    await expect(page.getByTestId("panel-title")).toHaveText(b.title);

    // Double-clicking the same node toggles them closed.
    await doubleClickWorld(page, POS.b);
    await expect(page.getByTestId("detail-children")).toHaveCount(0);
  });

  test("renders nested state/action pseudo-children with the magenta virtual accent", async ({ page, api }) => {
    const a = await createNote(api, {
      title: `${P} full`,
      type: "task",
      body: "# Heading\n\nBody text",
      tags: ["red", "green"],
      task: { status: "pending", importance: 4, effort_min: 30 },
    });
    const b = await createNote(api, { title: `${P} target` });
    await addRelation(api, a.id, b.id, "part_of");
    await uploadFile(api, a.id, textFile(`${P}-notes.txt`));
    await setPositions(api, [
      { id: a.id, ...POS.a },
      { id: b.id, ...POS.b },
    ]);
    const before = await graph(api);

    await openApp(page);
    await selectBySearch(page, a.title);
    const layer = page.getByTestId("detail-children");
    await expect(layer).toBeVisible();
    await expect(layer).toHaveAttribute("data-detail-accent", "#ff79c6");

    for (const section of ["properties", "task", "body", "relations", "attachments", "actions"]) {
      await expect(layer.locator(`[data-detail-kind="section"][data-detail-section="${section}"]`)).toHaveCount(1);
    }
    // Leaf nodes are separate children of their section, not just list rows.
    await expect(layer.locator('[data-detail-kind="tag"]')).toHaveCount(2);
    await expect(layer.locator('[data-detail-kind="relation"]')).toContainText("part_of → (outgoing)");
    await expect(layer.locator('[data-detail-kind="attachment"]')).toContainText(`${P}-notes.txt`);
    const meta = layer.locator('[data-detail-kind="meta"]');
    await expect(meta.filter({ hasText: "status" })).toContainText("pending");
    await expect(meta.filter({ hasText: "importance" })).toContainText("4");
    await expect(layer.locator('[data-detail-kind="body"]')).toContainText("Body text");
    await expect(layer.locator('[data-detail-kind="action"][data-detail-action="task"]')).toContainText("Task attrs");
    await expect(layer.locator('[data-detail-kind="action"][data-detail-action="delete"]')).toContainText("Delete");

    const section = layer.locator('[data-detail-kind="section"]').first();
    const leaf = layer.locator('[data-detail-kind="property"]').first();
    const sectionStyle = await section.evaluate((el) => {
      const s = getComputedStyle(el);
      return { borderColor: s.borderColor, borderStyle: s.borderStyle, bg: s.backgroundColor };
    });
    const leafStyle = await leaf.evaluate((el) => {
      const s = getComputedStyle(el);
      return { borderColor: s.borderColor, borderStyle: s.borderStyle, bg: s.backgroundColor };
    });
    expect(sectionStyle.borderColor).toBe("rgb(255, 121, 198)");
    expect(leafStyle.borderColor).toBe("rgb(255, 121, 198)");
    expect(sectionStyle.borderStyle).toBe("dashed");
    expect(leafStyle.borderStyle).toBe("dashed");
    expect(sectionStyle.bg).not.toBe(leafStyle.bg);
    const edge = layer.locator('line[data-detail-edge="root"]').first();
    const edgeStyle = await edge.evaluate((el) => {
      const s = getComputedStyle(el);
      return { stroke: s.stroke, dash: s.strokeDasharray };
    });
    expect(edgeStyle.stroke).toBe("rgb(255, 121, 198)");
    expect(edgeStyle.dash.replace(/px/g, "")).toMatch(/^6[, ]+5$/);

    // They are a client-side projection only: no graph nodes were created.
    const after = await graph(api);
    expect(after.canvas_nodes.length).toBe(before.canvas_nodes.length);
    expect(after.notes.length).toBe(before.notes.length);
    expect(after.relations.length).toBe(before.relations.length);
  });

  test("body pseudo-child is double-width and moves clear of real nodes", async ({ page, api }) => {
    const a = await createNote(api, {
      title: `${P} wide body`,
      body: "# Wide heading\n\nSome body text that should wrap across a wider card.\n\n- one\n- two",
    });
    const right = await createNote(api, { title: `${P} right blocker` });
    const left = await createNote(api, { title: `${P} left blocker` });
    await setPositions(api, [
      { id: a.id, x: 0, y: 0 },
      { id: right.id, x: 900, y: 0 },
      { id: left.id, x: -900, y: 0 },
    ]);
    await openApp(page);
    await selectBySearch(page, a.title);
    const body = page.locator('[data-testid="detail-children"] [data-detail-kind="body"]');
    await expect(body).toBeVisible();
    await expect.poll(async () => (await body.boundingBox())?.width ?? 0).toBeGreaterThanOrEqual(590);
    const bodyBox = (await body.boundingBox())!;
    expect(bodyBox.width).toBeCloseTo(600, 0);

    const blockers = [right, left];
    for (const blocker of blockers) {
      const p = await worldPoint(page, blocker.id === right.id ? { x: 900, y: 0 } : { x: -900, y: 0 });
      const blockerBox = { x: p.x - 130, y: p.y - 35, w: 260, h: 70 };
      const overlaps =
        bodyBox.x < blockerBox.x + blockerBox.w &&
        bodyBox.x + bodyBox.width > blockerBox.x &&
        bodyBox.y < blockerBox.y + blockerBox.h &&
        bodyBox.y + bodyBox.height > blockerBox.y;
      expect(overlaps, `body overlaps ${blocker.title}`).toBe(false);
    }
  });

  test("wheel zoom and background drag pan work over pseudo-child cards", async ({ page, api }) => {
    const a = await createNote(api, {
      title: `${P} pan`,
      type: "task",
      body: "body",
      tags: ["one"],
      task: { status: "pending", importance: 3, effort_min: 10 },
    });
    await setPositions(api, [{ id: a.id, ...POS.a }]);
    await openApp(page);
    await selectBySearch(page, a.title);
    const layer = page.getByTestId("detail-children");

    const card = layer.locator('[data-detail-kind="section"][data-detail-section="relations"]');
    await expect(card).toBeVisible();
    let box = (await card.boundingBox())!;
    const beforeBoxWidth = box.width;
    const beforeZoom = (await camera(page)).zoom;
    await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
    await page.mouse.wheel(0, -120);
    await expect.poll(async () => (await camera(page)).zoom).toBeGreaterThan(beforeZoom);
    const afterZoom = await camera(page);
    box = (await card.boundingBox())!;
    expect(box.width).toBeCloseTo(beforeBoxWidth * (afterZoom.zoom / beforeZoom), 0);

    // Dragging the non-interactive section card pans the whole map.
    await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
    await page.mouse.down();
    await page.mouse.move(box.x + box.width / 2 + 60, box.y + box.height / 2 + 35, { steps: 6 });
    await page.mouse.up();
    const afterPan = await camera(page);
    expect(afterPan.x).toBeCloseTo(afterZoom.x + 60, 0);
    expect(afterPan.y).toBeCloseTo(afterZoom.y + 35, 0);
    const moved = (await card.boundingBox())!;
    expect(moved.x).toBeGreaterThan(box.x + 50);

    // Everything disappears on reload: virtual children are never persisted.
    await page.reload();
    await expect(page.getByTestId("detail-children")).toHaveCount(0);
  });
});
