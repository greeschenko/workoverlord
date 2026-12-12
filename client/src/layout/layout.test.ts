import { describe, expect, test } from "vitest";
import { arrangeLayout, fallbackLayout, type LayoutEdge, type LayoutInput, type Vec } from "./layout";
import type { NodeRef } from "../model/graph";

const note = (id: string): NodeRef => ({ kind: "note", id });
const att = (id: string): NodeRef => ({ kind: "attachment", id });

function input(nodes: NodeRef[], edges: LayoutEdge[] = [], stored = new Map<string, Vec>()): LayoutInput {
  return { nodes, edges, stored };
}

function key(ref: NodeRef): string {
  return `${ref.kind}:${ref.id}`;
}

function cells(positions: Map<string, Vec>): Set<string> {
  const out = new Set<string>();
  for (const p of positions.values()) {
    out.add(`${Math.round(p.x / 60)},${Math.round(p.y / 60)}`);
  }
  return out;
}

function distance(a: Vec, b: Vec): number {
  return Math.hypot(a.x - b.x, a.y - b.y);
}

describe("fallbackLayout", () => {
  test("is deterministic", () => {
    const nodes = [note("a"), note("b"), note("c"), att("f1")];
    const edges: LayoutEdge[] = [
      { from: att("f1"), to: note("a"), kind: "attached_to" },
    ];
    const first = fallbackLayout(input(nodes, edges));
    const second = fallbackLayout(input(nodes, edges));
    expect([...first.entries()]).toEqual([...second.entries()]);
  });

  test("respects stored positions and places the rest", () => {
    const stored = new Map([[key(note("a")), { x: 400, y: -250 }]]);
    const layout = fallbackLayout(input([note("a"), note("b")], [], stored));
    expect(layout.get(key(note("a")))).toEqual({ x: 400, y: -250 });
    expect(layout.size).toBe(2);
    expect(layout.get(key(note("b")))).toBeDefined();
  });

  test("places every node without sharing a cell", () => {
    const nodes = [note("a"), note("b"), note("c"), note("d"), att("f1"), att("f2")];
    const layout = fallbackLayout(input(nodes));
    expect(layout.size).toBe(nodes.length);
    expect(cells(layout).size).toBe(nodes.length);
  });

  test("parks an attachment near its anchor note without overlapping it", () => {
    const edges: LayoutEdge[] = [
      { from: att("f1"), to: note("a"), kind: "attached_to" },
    ];
    const layout = fallbackLayout(input([note("a"), att("f1")], edges));
    const anchor = layout.get(key(note("a")))!;
    const file = layout.get(key(att("f1")))!;
    expect(distance(anchor, file)).toBeGreaterThanOrEqual(200);
    expect(distance(anchor, file)).toBeLessThanOrEqual(360);
  });

  test("keeps multiple attachments apart", () => {
    const edges: LayoutEdge[] = [
      { from: att("f1"), to: note("a"), kind: "attached_to" },
      { from: att("f2"), to: note("a"), kind: "attached_to" },
      { from: att("f3"), to: note("a"), kind: "attached_to" },
    ];
    const layout = fallbackLayout(input([note("a"), att("f1"), att("f2"), att("f3")], edges));
    const f1 = layout.get(key(att("f1")))!;
    const f2 = layout.get(key(att("f2")))!;
    const f3 = layout.get(key(att("f3")))!;
    expect(distance(f1, f2)).toBeGreaterThanOrEqual(150);
    expect(distance(f1, f3)).toBeGreaterThanOrEqual(150);
    expect(distance(f2, f3)).toBeGreaterThanOrEqual(150);
  });
});

describe("arrangeLayout", () => {
  const tree: LayoutEdge[] = [
    { from: note("child"), to: note("root"), kind: "part_of" },
    { from: note("grand"), to: note("child"), kind: "part_of" },
  ];

  test("is deterministic", () => {
    const nodes = [note("root"), note("child"), note("grand")];
    expect([...arrangeLayout(input(nodes, tree)).entries()]).toEqual([
      ...arrangeLayout(input(nodes, tree)).entries(),
    ]);
  });

  test("places every node, including attachments", () => {
    const nodes = [note("root"), note("child"), note("grand"), att("f1")];
    const edges = [...tree, { from: att("f1"), to: note("child"), kind: "attached_to" }];
    expect(arrangeLayout(input(nodes, edges)).size).toBe(nodes.length);
  });

  test("children sit farther from the centre than their parent", () => {
    const nodes = [note("root"), note("child"), note("grand")];
    const layout = arrangeLayout(input(nodes, tree));
    const root = layout.get(key(note("root")))!;
    const child = layout.get(key(note("child")))!;
    const grand = layout.get(key(note("grand")))!;
    // A single root is centred.
    expect(distance(root, { x: 0, y: 0 })).toBeLessThan(1);
    expect(distance(child, root)).toBeGreaterThan(150);
    expect(distance(grand, root)).toBeGreaterThan(distance(child, root));
  });

  test("parks an attachment next to its anchor without overlap", () => {
    const nodes = [note("root"), att("f1")];
    const edges: LayoutEdge[] = [{ from: att("f1"), to: note("root"), kind: "attached_to" }];
    const layout = arrangeLayout(input(nodes, edges));
    const d = distance(layout.get(key(note("root")))!, layout.get(key(att("f1")))!);
    expect(d).toBeGreaterThanOrEqual(200);
    expect(d).toBeLessThanOrEqual(360);
  });

  test("survives a cycle without losing nodes", () => {
    const nodes = [note("a"), note("b")];
    const edges: LayoutEdge[] = [
      { from: note("a"), to: note("b"), kind: "part_of" },
      { from: note("b"), to: note("a"), kind: "part_of" },
    ];
    expect(arrangeLayout(input(nodes, edges)).size).toBe(2);
  });

  test("keeps pinned positions instead of moving them", () => {
    const nodes = [note("root"), note("child"), note("pinned")];
    const pinned = new Map([[key(note("pinned")), { x: 777, y: -333 }]]);
    const layout = arrangeLayout({ ...input(nodes), pinned });
    expect(layout.get(key(note("pinned")))).toEqual({ x: 777, y: -333 });
  });
});

import { placeNear } from "./layout";

describe("placeNear", () => {
  test("places a node near the anchor and avoids occupied slots", () => {
    const anchor = { x: 100, y: 50 };
    const first = placeNear(anchor, [anchor]);
    expect(Math.hypot(first.x - anchor.x, first.y - anchor.y)).toBeGreaterThanOrEqual(259);
    const second = placeNear(anchor, [anchor, first]);
    expect(Math.hypot(second.x - first.x, second.y - first.y)).toBeGreaterThanOrEqual(259);
    expect(second).toEqual(placeNear(anchor, [anchor, first]));
  });
});
