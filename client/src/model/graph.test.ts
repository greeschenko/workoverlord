import { describe, expect, test } from "vitest";
import { buildIndex, nodeKey, parseNodeKey } from "./graph";
import type { GraphSnapshot } from "../api/types";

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

function attachment(id: string, noteID: string) {
  return {
    id,
    note_id: noteID,
    filename: `${id}.png`,
    mime: "image/png",
    size: 10,
    checksum: id.padEnd(64, "0").slice(0, 64),
    storage_key: id.padEnd(64, "0").slice(0, 64),
    privacy: "public",
    scrubbed: true,
    width: 10,
    height: 10,
    created_at: "2026-10-01T00:00:00Z",
    updated_at: "2026-10-01T00:00:00Z",
  };
}

describe("buildIndex", () => {
  test("node keys roundtrip through parseNodeKey", () => {
    for (const ref of [
      { kind: "note" as const, id: "abc123" },
      { kind: "attachment" as const, id: "f00baa" },
    ]) {
      expect(parseNodeKey(nodeKey(ref))).toEqual(ref);
    }
  });

  test("indexes notes and attachments deterministically", () => {
    const index = buildIndex(snapshot({
      notes: [note("b"), note("a")],
      attachments: [attachment("f2", "a"), attachment("f1", "b")],
    }));
    expect(index.nodes.map((n) => `${n.kind}:${n.id}`)).toEqual([
      "note:a",
      "note:b",
      "attachment:f1",
      "attachment:f2",
    ]);
  });

  test("edge set = relations + owner links + explicit links, deduped", () => {
    const index = buildIndex(snapshot({
      notes: [note("a"), note("b")],
      relations: [{ from: "b", to: "a", kind: "part_of" }],
      attachments: [attachment("f1", "a")],
      attachment_links: [
        { attachment_id: "f1", note_id: "a", created_at: "2026-10-01T00:00:00Z" }, // duplicate owner link
        { attachment_id: "f1", note_id: "b", created_at: "2026-10-01T00:00:00Z" },
      ],
    }));
    const keys = index.edges.map((e) => `${e.kind}:${e.from.id}->${e.to.id}`);
    expect(keys).toEqual([
      "part_of:b->a",
      "attached_to:f1->a",
      "attached_to:f1->b",
    ]);
  });

  test("attachments by note include owned and linked, deduped", () => {
    const index = buildIndex(snapshot({
      notes: [note("a"), note("b")],
      attachments: [attachment("f1", "a")],
      attachment_links: [
        { attachment_id: "f1", note_id: "a", created_at: "2026-10-01T00:00:00Z" },
        { attachment_id: "f1", note_id: "b", created_at: "2026-10-01T00:00:00Z" },
      ],
    }));
    expect(index.attachmentsByNote.get("a")?.map((x) => x.id)).toEqual(["f1"]);
    expect(index.attachmentsByNote.get("b")?.map((x) => x.id)).toEqual(["f1"]);
  });

  test("dangling references are skipped", () => {
    const index = buildIndex(snapshot({
      notes: [note("a")],
      relations: [{ from: "a", to: "ghost", kind: "part_of" }],
      attachments: [attachment("f1", "ghost-note")],
    }));
    expect(index.edges).toEqual([]);
    expect(index.nodes.length).toBe(2); // note a + attachment f1 (still a node)
  });

  test("stored positions are keyed by (kind, id)", () => {
    const index = buildIndex(snapshot({
      notes: [note("a")],
      attachments: [attachment("f1", "a")],
      canvas_nodes: [
        { kind: "note", id: "a", x: 10, y: 20, pinned: true, updated_at: "2026-10-01T00:00:00Z" },
        { kind: "attachment", id: "f1", x: -5, y: 7, pinned: false, updated_at: "2026-10-01T00:00:00Z" },
      ],
    }));
    expect(index.stored.get("note:a")).toEqual({ x: 10, y: 20 });
    expect(index.stored.get("attachment:f1")).toEqual({ x: -5, y: 7 });
    expect(index.storedPinned.has("note:a")).toBe(true);
    expect(index.storedPinned.has("attachment:f1")).toBe(false);
  });
});
