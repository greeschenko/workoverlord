import { describe, expect, test } from "vitest";
import { cycleMatch, filterNodes, type SearchableNode } from "./search";

const nodes: SearchableNode[] = [
  { key: "note:a", title: "Vim engine", tags: ["ux", "keyboard"] },
  { key: "note:b", title: "Mind map", tags: ["canvas"] },
  { key: "attachment:c", title: "photo.png", tags: [] },
];

describe("filterNodes", () => {
  test("matches titles case-insensitively", () => {
    expect(filterNodes(nodes, "VIM")).toEqual(["note:a"]);
  });

  test("matches tags", () => {
    expect(filterNodes(nodes, "canvas")).toEqual(["note:b"]);
    expect(filterNodes(nodes, "key")).toEqual(["note:a"]);
  });

  test("an empty query matches nothing", () => {
    expect(filterNodes(nodes, "")).toEqual([]);
    expect(filterNodes(nodes, "   ")).toEqual([]);
  });

  test("results are ordered by title", () => {
    expect(filterNodes(nodes, "p").slice(0, 2)).toEqual(["note:b", "attachment:c"]);
  });
});

describe("cycleMatch", () => {
  const matches = ["a", "b", "c"];

  test("starts at the first match when nothing is selected", () => {
    expect(cycleMatch(matches, null, 1)).toBe("a");
    expect(cycleMatch(matches, null, -1)).toBe("c");
  });

  test("wraps in both directions", () => {
    expect(cycleMatch(matches, "c", 1)).toBe("a");
    expect(cycleMatch(matches, "a", -1)).toBe("c");
  });

  test("an empty match set yields null", () => {
    expect(cycleMatch([], "a", 1)).toBeNull();
  });
});
