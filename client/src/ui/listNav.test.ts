import { describe, expect, test } from "vitest";
import { filterItems, nextIndex, type PickerItem } from "./listNav";

const items: PickerItem[] = [
  { key: "a", primary: "Vim engine", secondary: "task", keywords: "keyboard" },
  { key: "b", primary: "Mind map", secondary: "info", keywords: "canvas ux" },
  { key: "c", primary: "photo.png", secondary: "file", keywords: "image" },
];

describe("filterItems", () => {
  test("empty query returns everything in order", () => {
    expect(filterItems(items, "").map((i) => i.key)).toEqual(["a", "b", "c"]);
  });

  test("matches primary, secondary and keywords case-insensitively", () => {
    expect(filterItems(items, "VIM").map((i) => i.key)).toEqual(["a"]);
    expect(filterItems(items, "info").map((i) => i.key)).toEqual(["b"]);
    expect(filterItems(items, "canvas").map((i) => i.key)).toEqual(["b"]);
  });

  test("matches separate tag fields used by the one-line search rows", () => {
    const tagged: PickerItem[] = [
      { key: "a", primary: "Release", secondary: "goal", tags: ["product", "ship"] },
      { key: "b", primary: "Notes", secondary: "info", tags: ["docs"] },
    ];
    expect(filterItems(tagged, "ship").map((i) => i.key)).toEqual(["a"]);
    expect(filterItems(tagged, "docs").map((i) => i.key)).toEqual(["b"]);
  });

  test("no match yields an empty list", () => {
    expect(filterItems(items, "zzz")).toEqual([]);
  });
});

describe("nextIndex", () => {
  test("wraps in both directions", () => {
    expect(nextIndex(0, 3, 1)).toBe(1);
    expect(nextIndex(2, 3, 1)).toBe(0);
    expect(nextIndex(0, 3, -1)).toBe(2);
  });

  test("empty lists stay at zero", () => {
    expect(nextIndex(0, 0, 1)).toBe(0);
    expect(nextIndex(5, 0, -1)).toBe(0);
  });

  test("large steps wrap deterministically", () => {
    expect(nextIndex(0, 3, 5)).toBe(2);
    expect(nextIndex(1, 3, -5)).toBe(2);
  });
});
