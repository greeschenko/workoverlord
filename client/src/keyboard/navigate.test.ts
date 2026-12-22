import { describe, expect, test } from "vitest";
import {
  centerOn,
  ensureVisible,
  initialNodeKey,
  nextInDirection,
  rootNodeKeys,
  type NavNode,
} from "./navigate";
import { buildIndex } from "../model/graph";
import type { GraphSnapshot } from "../api/types";

const nodes: NavNode[] = [
  { key: "c", x: 0, y: 0 },
  { key: "right", x: 100, y: 0 },
  { key: "far-right", x: 300, y: 0 },
  { key: "down", x: 0, y: 120 },
  { key: "up", x: 0, y: -120 },
  { key: "diagonal", x: 100, y: 100 },
];

describe("nextInDirection", () => {
  test("picks the nearest node along the direction", () => {
    expect(nextInDirection(nodes, "c", "l")).toBe("right");
    expect(nextInDirection(nodes, "c", "j")).toBe("down");
    expect(nextInDirection(nodes, "c", "k")).toBe("up");
  });

  test("ignores nodes behind the cursor", () => {
    expect(
      nextInDirection([{ key: "c", x: 0, y: 0 }, { key: "left", x: -100, y: 0 }], "c", "l"),
    ).toBeNull();
    expect(
      nextInDirection([{ key: "c", x: 0, y: 0 }, { key: "up", x: 0, y: -100 }], "c", "j"),
    ).toBeNull();
  });

  test("penalises sideways drift", () => {
    // The straight-right node is farther than the diagonal one's projection,
    // but the diagonal drifts a full 100px off-axis.
    expect(nextInDirection(nodes, "c", "l")).toBe("right");
  });

  test("breaks ties deterministically by key", () => {
    const tied: NavNode[] = [
      { key: "c", x: 0, y: 0 },
      { key: "z", x: 100, y: 0 },
      { key: "a", x: 100, y: 0 },
    ];
    expect(nextInDirection(tied, "c", "l")).toBe("a");
  });

  test("returns null for a missing origin", () => {
    expect(nextInDirection(nodes, "ghost", "l")).toBeNull();
  });
});

function note(id: string, title = id) {
  return {
    id,
    type: "info" as const,
    title,
    privacy: "public",
    created_at: "2026-10-01T00:00:00Z",
    updated_at: "2026-10-01T00:00:00Z",
  };
}

function snapshot(partial: Partial<GraphSnapshot>): GraphSnapshot {
  return {
    notes: [],
    relations: [],
    attachments: [],
    attachment_links: [],
    canvas_nodes: [],
    wiki_links: [],
    etag: "x",
    ...partial,
  };
}

describe("rootNodeKeys", () => {
  const index = buildIndex(snapshot({
    notes: [note("root-b"), note("root-a"), note("child")],
    relations: [{ from: "child", to: "root-a", kind: "part_of" }],
  }));
  const positions = new Map([
    ["note:root-a", { x: 100, y: 200 }],
    ["note:root-b", { x: 50, y: 100 }],
    ["note:child", { x: 300, y: 300 }],
  ]);

  test("orders roots top-left first", () => {
    expect(rootNodeKeys(index, positions)).toEqual(["note:root-b", "note:root-a"]);
  });

  test("falls back to all nodes when nothing is a root", () => {
    const cyclic = buildIndex(snapshot({
      notes: [note("a"), note("b")],
      relations: [
        { from: "a", to: "b", kind: "part_of" },
        { from: "b", to: "a", kind: "part_of" },
      ],
    }));
    expect(rootNodeKeys(cyclic, new Map([
      ["note:a", { x: 0, y: 0 }],
      ["note:b", { x: 0, y: 10 }],
    ]))).toEqual(["note:a", "note:b"]);
  });
});

describe("initialNodeKey", () => {
  const index = buildIndex(snapshot({
    notes: [note("visible"), note("far"), note("near")],
  }));
  const positions = new Map([
    ["note:visible", { x: 0, y: 0 }],
    ["note:far", { x: 5000, y: 0 }],
    ["note:near", { x: 80, y: 0 }],
  ]);

  test("prefers a visible node nearest the visible-area centre", () => {
    expect(
      initialNodeKey(index, positions, { x: 400, y: 300, zoom: 1 }, { w: 800, h: 600 }),
    ).toBe("note:visible");
  });

  test("ignores off-screen nodes when any node is visible", () => {
    expect(
      initialNodeKey(index, positions, { x: 400, y: 300, zoom: 1 }, { w: 800, h: 600 }),
    ).not.toBe("note:far");
  });

  test("falls back to the nearest node when nothing is visible", () => {
    expect(
      initialNodeKey(index, positions, { x: -4000, y: 300, zoom: 1 }, { w: 800, h: 600 }),
    ).toBe("note:far");
  });

  test("respects the right inset used by the chat overlay", () => {
    const panelIndex = buildIndex(snapshot({ notes: [note("under-panel"), note("left")] }));
    const panelPositions = new Map([
      ["note:under-panel", { x: 600, y: 0 }],
      ["note:left", { x: 0, y: 0 }],
    ]);
    expect(
      initialNodeKey(
        panelIndex,
        panelPositions,
        { x: 500, y: 300, zoom: 1 },
        { w: 1000, h: 600 },
        390,
      ),
    ).toBe("note:left");
  });
});

describe("viewport helpers", () => {
  const viewport = { x: 0, y: 0, zoom: 1 };
  const size = { w: 800, h: 600 };

  test("visible boxes need no adjustment", () => {
    expect(ensureVisible({ x: 100, y: 100, w: 200, h: 80 }, viewport, size, 40)).toBeNull();
  });

  test("boxes past the right edge shift the viewport left", () => {
    const next = ensureVisible({ x: 900, y: 100, w: 200, h: 80 }, viewport, size, 40)!;
    expect(next).not.toBeNull();
    // Right edge now sits exactly at width - margin.
    expect(900 + 200 + next.x).toBe(800 - 40);
  });

  test("boxes above the top edge shift the viewport down", () => {
    const next = ensureVisible({ x: 100, y: -50, w: 200, h: 80 }, viewport, size, 40)!;
    expect(-50 + next.y).toBe(40);
  });

  test("right inset keeps the selection out of the chat overlay", () => {
    const next = ensureVisible({ x: 500, y: 100, w: 200, h: 80 }, viewport, size, 40, 390)!;
    expect(500 + 200 + next.x).toBe(800 - 40 - 390);
  });

  test("centerOn puts the point in the middle", () => {
    const v = centerOn({ x: 300, y: -200 }, 2, size);
    expect(300 * v.zoom + v.x).toBe(400);
    expect(-200 * v.zoom + v.y).toBe(300);
  });
});
