import { describe, expect, test } from "vitest";
import { buildDetailTree } from "./tree";
import { layoutDetailTree } from "./layout";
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
});
