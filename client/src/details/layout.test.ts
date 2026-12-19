import { describe, expect, test } from "vitest";
import { buildDetailTree } from "./tree";
import { layoutDetailTree, type DetailRect } from "./layout";
import type { GraphSnapshot, Note } from "../api/types";
import { buildIndex } from "../model/graph";

function note(id: string, extra: Partial<Note> = {}): Note {
  return {
    id,
    type: "info",
    title: id,
    privacy: "public",
    created_at: "2026-10-01T00:00:00Z",
    updated_at: "2026-10-01T00:00:00Z",
    ...extra,
  };
}

function snapshot(partial: Partial<GraphSnapshot>): GraphSnapshot {
  return {
    notes: [],
    relations: [],
    attachments: [],
    attachment_links: [],
    canvas_nodes: [],
    etag: "x",
    ...partial,
  };
}

function overlaps(a: DetailRect, b: DetailRect, margin = 0): boolean {
  return (
    Math.abs(a.x - b.x) < (a.w + b.w) / 2 + margin &&
    Math.abs(a.y - b.y) < (a.h + b.h) / 2 + margin
  );
}

describe("layoutDetailTree", () => {
  const index = buildIndex(
    snapshot({
      notes: [
        note("a", {
          type: "task",
          body: "Some body",
          tags: ["red"],
          task: { status: "pending", importance: 3, effort_min: 20 },
        }),
        note("b", { title: "Beta" }),
      ],
      relations: [{ from: "a", to: "b", kind: "part_of" }],
    }),
  );
  const tree = buildDetailTree(index, "note:a")!;
  const root = { x: 100, y: -50 };

  test("is deterministic and assigns a box to every pseudo-child", () => {
    const first = layoutDetailTree(tree, root);
    const second = layoutDetailTree(tree, root);
    expect([...first.entries()]).toEqual([...second.entries()]);
    expect(first.size).toBe(tree.sections.length + tree.items.filter((n) => n.kind !== "section").length);
    for (const node of [...tree.sections, ...tree.items.filter((n) => n.kind !== "section")]) {
      const rect = first.get(node.id)!;
      expect(rect).toBeDefined();
      expect(rect.w).toBeGreaterThan(0);
      expect(rect.h).toBeGreaterThan(0);
      expect(Number.isFinite(rect.x)).toBe(true);
      expect(Number.isFinite(rect.y)).toBe(true);
    }
  });

  test("places sections around the root and their items further out on the same side", () => {
    const rects = layoutDetailTree(tree, root);
    for (const section of tree.sections) {
      if (section.section === "body") continue;
      const sr = rects.get(section.id)!;
      expect(Math.hypot(sr.x - root.x, sr.y - root.y)).toBeGreaterThan(100);
      const items = tree.items.filter((n) => n.parent === section.id);
      for (const item of items) {
        const ir = rects.get(item.id)!;
        const side = Math.sign(sr.x - root.x);
        expect(Math.sign(ir.x - root.x)).toBe(side);
        expect(Math.abs(ir.x - root.x)).toBeGreaterThan(Math.abs(sr.x - root.x));
      }
    }
  });

  test("renders the body card at double width stacked under its section", () => {
    const bodySection = tree.sections.find((s) => s.section === "body")!;
    const bodyItem = tree.items.find((n) => n.kind === "body")!;
    expect(bodyItem.w).toBe(600);
    const rects = layoutDetailTree(tree, root);
    const sr = rects.get(bodySection.id)!;
    const br = rects.get(bodyItem.id)!;
    expect(br.w).toBe(600);
    expect(br.x).toBeCloseTo(sr.x, 6);
    expect(sr.y).toBeLessThan(br.y);
  });

  test("moves the whole body wing to a side clear of real nodes and other cards", () => {
    const bodySection = tree.sections.find((s) => s.section === "body")!;
    const bodyItem = tree.items.find((n) => n.kind === "body")!;
    const rightBlocker: DetailRect = { x: root.x + 760, y: root.y, w: 360, h: 420 };
    const rects = layoutDetailTree(tree, root, { obstacles: [rightBlocker] });
    const br = rects.get(bodyItem.id)!;
    const sr = rects.get(bodySection.id)!;

    expect(overlaps(br, rightBlocker)).toBe(false);
    expect(overlaps(sr, rightBlocker)).toBe(false);
    // The blocked right side should push the wing to the clear left side.
    expect(br.x).toBeLessThan(root.x);
    for (const [id, rect] of rects) {
      if (id === bodyItem.id || id === bodySection.id) continue;
      expect(overlaps(br, rect), `body overlaps ${id}`).toBe(false);
      expect(overlaps(sr, rect), `body section overlaps ${id}`).toBe(false);
    }
  });

  test("moves the body wing farther out when both sides are blocked", () => {
    const bodySection = tree.sections.find((s) => s.section === "body")!;
    const bodyItem = tree.items.find((n) => n.kind === "body")!;
    const obstacles: DetailRect[] = [
      { x: root.x + 780, y: root.y, w: 420, h: 500 },
      { x: root.x - 780, y: root.y, w: 420, h: 500 },
    ];
    const rects = layoutDetailTree(tree, root, { obstacles });
    const br = rects.get(bodyItem.id)!;
    for (const obstacle of obstacles) {
      expect(overlaps(br, obstacle)).toBe(false);
    }
    expect(Math.abs(br.x - root.x)).toBeGreaterThan(780);
    expect(rects.get(bodySection.id)!.x).toBeCloseTo(br.x, 6);
  });

  test("uses measured size overrides for the body wing and keeps it clear", () => {
    const bodySection = tree.sections.find((s) => s.section === "body")!;
    const bodyItem = tree.items.find((n) => n.kind === "body")!;
    const sizes = new Map([[bodyItem.id, { w: 600, h: 520 }]]);
    const rects = layoutDetailTree(tree, root, { sizes });
    const br = rects.get(bodyItem.id)!;
    expect(br.h).toBe(520);
    expect(overlaps(br, rects.get(bodySection.id)!)).toBe(false);
    expect(rects.get(bodySection.id)!.y).toBeLessThan(br.y);
  });
});
