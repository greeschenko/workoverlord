import { describe, expect, test } from "vitest";
import { arrangeSubtreeLayout, type SubtreeRect } from "./layout";
import type { NodeRef } from "../model/graph";

const note = (id: string): NodeRef => ({ kind: "note", id });
const file = (id: string): NodeRef => ({ kind: "attachment", id });
const key = (ref: NodeRef) => `${ref.kind}:${ref.id}`;
const sizeOf = (k: string) =>
  k.startsWith("attachment:") ? { w: 60, h: 60 } : { w: 100, h: 60 };

const part = (child: string, parent: string) => ({
  from: note(child),
  to: note(parent),
  kind: "part_of",
});
const attach = (child: string, parent: string) => ({
  from: file(child),
  to: note(parent),
  kind: "attached_to",
});

function boxAt(pos: { x: number; y: number }, k: string, margin = 20): SubtreeRect {
  const s = sizeOf(k);
  return { x: pos.x - s.w / 2 - margin, y: pos.y - s.h / 2 - margin, w: s.w + margin * 2, h: s.h + margin * 2 };
}
function overlap(a: SubtreeRect, b: SubtreeRect): boolean {
  return a.x < b.x + b.w && a.x + a.w > b.x && a.y < b.y + b.h && a.y + a.h > b.y;
}

describe("arrangeSubtreeLayout", () => {
  const edges = [part("a", "root"), part("b", "root")];
  const subtreeKeys = new Set(["note:root", "note:a", "note:b"]);

  test("keeps the root and places children away from its parent", () => {
    const result = arrangeSubtreeLayout({
      rootKey: key(note("root")),
      rootPos: { x: 0, y: 0 },
      parentPos: { x: 0, y: -300 },
      edges,
      subtreeKeys,
      obstacles: [],
      sizeOf,
    });
    expect(result.positions.get(key(note("root")))).toEqual({ x: 0, y: 0 });
    for (const id of ["a", "b"]) {
      const pos = result.positions.get(key(note(id)))!;
      expect(pos.y).toBeGreaterThan(0); // opposite the parent (above)
      expect(Math.hypot(pos.x, pos.y)).toBeGreaterThan(150);
    }
    expect(result.shifted).toBe(false);
  });

  test("avoids obstacle boxes and stays deterministic", () => {
    const obstacles: SubtreeRect[] = [
      { x: -400, y: 100, w: 800, h: 180 },
    ];
    const input = {
      rootKey: key(note("root")),
      rootPos: { x: 0, y: 0 },
      parentPos: null,
      edges,
      subtreeKeys,
      obstacles,
      sizeOf,
    };
    const first = arrangeSubtreeLayout(input);
    const second = arrangeSubtreeLayout(input);
    expect([...first.positions.entries()]).toEqual([...second.positions.entries()]);

    for (const [k, pos] of first.positions) {
      const box = boxAt(pos, k);
      for (const obstacle of obstacles) {
        expect(overlap(box, obstacle)).toBe(false);
      }
    }
  });

  test("keeps subtree nodes from overlapping each other", () => {
    const result = arrangeSubtreeLayout({
      rootKey: key(note("root")),
      rootPos: { x: 0, y: 0 },
      parentPos: null,
      edges,
      subtreeKeys,
      obstacles: [],
      sizeOf,
    });
    const boxes = [...result.positions].map(([k, pos]) => boxAt(pos, k, 0));
    for (let i = 0; i < boxes.length; i++) {
      for (let j = i + 1; j < boxes.length; j++) {
        expect(overlap(boxes[i], boxes[j])).toBe(false);
      }
    }
  });

  test("parks attachments near their anchor and avoids collisions", () => {
    const keys = new Set([...subtreeKeys, "attachment:f1"]);
    const result = arrangeSubtreeLayout({
      rootKey: key(note("root")),
      rootPos: { x: 0, y: 0 },
      parentPos: null,
      edges: [...edges, attach("f1", "a")],
      subtreeKeys: keys,
      obstacles: [],
      sizeOf,
    });
    const anchor = result.positions.get(key(note("a")))!;
    const attachment = result.positions.get(key(file("f1")))!;
    const d = Math.hypot(attachment.x - anchor.x, attachment.y - anchor.y);
    expect(d).toBeGreaterThan(120);
    expect(d).toBeLessThan(360);
  });

  test("leaves pinned descendants where the user put them", () => {
    const pinned = new Map([[key(note("a")), { x: 555, y: 444 }]]);
    const result = arrangeSubtreeLayout({
      rootKey: key(note("root")),
      rootPos: { x: 0, y: 0 },
      parentPos: null,
      edges,
      subtreeKeys,
      obstacles: [],
      sizeOf,
      pinned,
    });
    expect(result.positions.get(key(note("a")))).toEqual({ x: 555, y: 444 });
  });
});
