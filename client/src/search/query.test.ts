import { describe, expect, test } from "vitest";
import { filterSearchItems, parseSearchInput, removeSearchToken } from "./query";
import type { PickerItem } from "../ui/listNav";

const items: PickerItem[] = [
  {
    key: "note:a",
    primary: "Shipping goal",
    secondary: "goal",
    tags: ["release", "docs"],
    noteType: "goal",
    privacy: "public",
    keywords: "goal release docs shipping body",
  },
  {
    key: "note:b",
    primary: "Shipping task",
    secondary: "task",
    tags: ["release"],
    noteType: "task",
    taskStatus: "in_progress",
    privacy: "local-ai",
    keywords: "task release shipping body",
  },
  {
    key: "attachment:f1",
    primary: "manual.pdf",
    secondary: "file",
    privacy: "public",
    keywords: "application/pdf",
  },
];

describe("search query operators", () => {
  test("parses operators, comma lists, tags with # and free terms", () => {
    const parsed = parseSearchInput("ship type:task,goal tag:#release tag:docs status:in_progress privacy:local-ai");
    expect(parsed.error).toBeNull();
    expect(parsed.terms).toEqual(["ship"]);
    expect(parsed.types).toEqual(["task", "goal"]);
    expect(parsed.tags).toEqual(["release", "docs"]);
    expect(parsed.statuses).toEqual(["in_progress"]);
    expect(parsed.privacies).toEqual(["local-ai"]);
    expect(parsed.tokens).toHaveLength(5);
  });

  test("rejects unknown operators and invalid values with clear errors", () => {
    expect(parseSearchInput("ship unknown:x").error).toMatch(/unknown search operator/i);
    expect(parseSearchInput("ship type:bogus").error).toMatch(/invalid note type/i);
    expect(parseSearchInput("ship status:bogus").error).toMatch(/invalid task status/i);
    expect(parseSearchInput("ship privacy:bogus").error).toMatch(/invalid privacy/i);
    expect(parseSearchInput("ship tag:").error).toMatch(/needs a value/i);
  });

  test("filters notes and attachments by operators and free text", () => {
    expect(filterSearchItems(items, "").map((i) => i.key)).toEqual(items.map((i) => i.key));
    expect(filterSearchItems(items, "type:task").map((i) => i.key)).toEqual(["note:b"]);
    expect(filterSearchItems(items, "tag:release").map((i) => i.key)).toEqual(["note:a", "note:b"]);
    expect(filterSearchItems(items, "tag:release tag:docs").map((i) => i.key)).toEqual(["note:a"]);
    expect(filterSearchItems(items, "status:in_progress").map((i) => i.key)).toEqual(["note:b"]);
    expect(filterSearchItems(items, "privacy:public").map((i) => i.key)).toEqual(["note:a", "attachment:f1"]);
    expect(filterSearchItems(items, "manual type:task").map((i) => i.key)).toEqual([]);
    expect(filterSearchItems(items, "ship type:task").map((i) => i.key)).toEqual(["note:b"]);
    expect(filterSearchItems(items, "ship unknown:x")).toEqual([]);
  });

  test("removes a filter token while preserving other text", () => {
    expect(removeSearchToken("ship type:task tag:release", "type:task")).toBe("ship tag:release");
    expect(removeSearchToken("type:task", "type:task")).toBe("");
  });
});
