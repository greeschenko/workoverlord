import { describe, expect, test } from "vitest";
import { descendantNoteIDs, movePlan, siblingParents } from "./plans";
import { buildIndex } from "../model/graph";
import type { GraphSnapshot } from "../api/types";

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

const index = buildIndex(snapshot({
  notes: [note("a"), note("b"), note("c"), note("d")],
  relations: [
    { from: "b", to: "a", kind: "part_of" },
    { from: "c", to: "a", kind: "part_of" },
    { from: "d", to: "b", kind: "part_of" },
    { from: "c", to: "d", kind: "related_to" },
  ],
}));

describe("siblingParents", () => {
  test("returns the note's part_of parents, sorted", () => {
    expect(siblingParents(index, "b")).toEqual(["a"]);
    expect(siblingParents(index, "a")).toEqual([]);
  });

  test("ignores non-part_of edges", () => {
    expect(siblingParents(index, "c")).toEqual(["a"]);
  });
});

describe("movePlan", () => {
  test("moving to the same single parent is a no-op", () => {
    expect(movePlan("b", ["a"], "a")).toEqual({ remove: [], add: null });
  });

  test("moving elsewhere removes old parents and adds the new one", () => {
    expect(movePlan("b", ["a"], "c")).toEqual({
      remove: [{ from: "b", to: "a", kind: "part_of" }],
      add: { from: "b", to: "c", kind: "part_of" },
    });
  });

  test("multi-parent notes lose every old edge on a move", () => {
    const plan = movePlan("c", ["a", "d", "a"], "b");
    expect(plan.remove).toEqual([
      { from: "c", to: "a", kind: "part_of" },
      { from: "c", to: "d", kind: "part_of" },
    ]);
    expect(plan.add).toEqual({ from: "c", to: "b", kind: "part_of" });
  });
});

describe("descendantNoteIDs", () => {
  test("finds the whole subtree, excluding the root", () => {
    expect([...descendantNoteIDs(index, "a")].sort()).toEqual(["b", "c", "d"]);
    expect([...descendantNoteIDs(index, "d")]).toEqual([]);
  });

  test("is cycle-safe", () => {
    const cyclic = buildIndex(snapshot({
      notes: [note("x"), note("y")],
      relations: [
        { from: "x", to: "y", kind: "part_of" },
        { from: "y", to: "x", kind: "part_of" },
      ],
    }));
    expect([...descendantNoteIDs(cyclic, "x")].sort()).toEqual(["y"]);
  });
});
