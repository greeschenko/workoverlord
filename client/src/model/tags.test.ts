import { describe, expect, test } from "vitest";
import { allTags, suggestTags } from "./tags";
import { buildIndex } from "./graph";
import type { GraphSnapshot } from "../api/types";

function note(id: string, tags: string[] = []) {
  return {
    id,
    type: "info" as const,
    title: id,
    tags,
    privacy: "public",
    created_at: "2026-10-01T00:00:00Z",
    updated_at: "2026-10-01T00:00:00Z",
  };
}

const index = buildIndex({
  notes: [note("a", ["ux", "media"]), note("b", ["Ux", "backend"]), note("c")],
  relations: [],
  attachments: [],
  attachment_links: [],
  canvas_nodes: [],
    wiki_links: [],
  etag: "x",
} satisfies GraphSnapshot);

describe("allTags", () => {
  test("collects unique tags across notes, sorted case-insensitively", () => {
    expect(allTags(index)).toEqual(["backend", "media", "Ux", "ux"]);
  });
});

describe("suggestTags", () => {
  test("an empty query suggests nothing", () => {
    expect(suggestTags(["ux", "media"], ["ux"], "")).toEqual([]);
  });

  test("filters case-insensitively and excludes already selected tags", () => {
    expect(suggestTags(["ux", "ui", "media"], ["ui"], "u")).toEqual(["ux"]);
  });

  test("caps the suggestion list", () => {
    const many = Array.from({ length: 20 }, (_, i) => `tag${i}`);
    expect(suggestTags(many, [], "tag")).toHaveLength(8);
  });
});
