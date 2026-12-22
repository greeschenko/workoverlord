import { describe, expect, test } from "vitest";
import { selectionRoots, subtreeKeys, subtreeWithAttachments } from "./selection";
import { buildIndex } from "./graph";
import type { GraphSnapshot } from "../api/types";

function note(id: string) {
  return {
    id,
    type: "info" as const,
    title: id,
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

// a ── b ── d
//  └── c
const index = buildIndex(snapshot({
  notes: [note("a"), note("b"), note("c"), note("d")],
  relations: [
    { from: "b", to: "a", kind: "part_of" },
    { from: "c", to: "a", kind: "part_of" },
    { from: "d", to: "b", kind: "part_of" },
  ],
}));

describe("subtreeKeys", () => {
  test("selects a note and its whole subtree", () => {
    expect([...subtreeKeys(index, "note:a")].sort()).toEqual([
      "note:a",
      "note:b",
      "note:c",
      "note:d",
    ]);
  });

  test("nested subtree boundaries are respected", () => {
    expect([...subtreeKeys(index, "note:b")].sort()).toEqual(["note:b", "note:d"]);
    expect([...subtreeKeys(index, "note:c")]).toEqual(["note:c"]);
  });

  test("an attachment selects only itself", () => {
    expect([...subtreeKeys(index, "attachment:f1")]).toEqual(["attachment:f1"]);
  });

  test("subtreeWithAttachments includes files hanging off subtree notes", () => {
    const withFiles = buildIndex(snapshot({
      notes: [note("a"), note("b"), note("c")],
      relations: [{ from: "b", to: "a", kind: "part_of" }],
      attachments: [
        {
          id: "f1",
          note_id: "b",
          filename: "photo.png",
          mime: "image/png",
          size: 10,
          checksum: "f1".padEnd(64, "0"),
          storage_key: "f1".padEnd(64, "0"),
          privacy: "public",
          scrubbed: true,
          width: 10,
          height: 10,
          created_at: "2026-10-01T00:00:00Z",
          updated_at: "2026-10-01T00:00:00Z",
        },
      ],
    }));
    expect([...subtreeWithAttachments(withFiles, subtreeKeys(withFiles, "note:a"))].sort()).toEqual([
      "attachment:f1",
      "note:a",
      "note:b",
    ]);
  });

  test("a key that is not in the index still selects itself", () => {
    expect([...subtreeKeys(index, "note:ghost")]).toEqual(["note:ghost"]);
  });
});

describe("selectionRoots", () => {
  test("keeps only notes without a selected ancestor", () => {
    expect(selectionRoots(index, new Set(["note:a", "note:b", "note:d"]))).toEqual(["note:a"]);
    expect(selectionRoots(index, new Set(["note:b", "note:c"]))).toEqual(["note:b", "note:c"]);
  });

  test("ignores attachments and unknown keys", () => {
    expect(selectionRoots(index, new Set(["note:a", "attachment:f1", "note:ghost"]))).toEqual([
      "note:a",
      "note:ghost",
    ]);
  });

  test("isolated roots stay roots", () => {
    expect(selectionRoots(index, new Set(["note:c", "note:d"]))).toEqual(["note:c", "note:d"]);
  });
});
