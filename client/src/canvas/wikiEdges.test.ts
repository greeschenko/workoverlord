import { describe, expect, test } from "vitest";
import type { GraphSnapshot, Note, WikiLink } from "../api/types";
import { buildIndex } from "../model/graph";
import { wikiCanvasEdges } from "./wikiEdges";

function note(id: string, title = id): Note {
  return {
    id,
    type: "info",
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

function link(from: string, to: string, extra: Partial<WikiLink> = {}): WikiLink {
  return {
    from_id: from,
    target: to,
    label: to,
    to_id: to,
    status: "resolved",
    ...extra,
  };
}

function edgeSummary(index: ReturnType<typeof buildIndex>) {
  return wikiCanvasEdges(index).map(
    (e) => `${e.from.kind}:${e.from.id}->${e.to.kind}:${e.to.id}:${e.kind}`,
  );
}

describe("wikiCanvasEdges", () => {
  test("draws only resolved directed note pairs, dedupes repeats and skips explicit relations", () => {
    const index = buildIndex(
      snapshot({
        notes: [note("a"), note("b"), note("c"), note("d")],
        // Explicit relation between a and b (stored in either direction)
        // suppresses the derived wiki edge for the same pair.
        relations: [{ from: "b", to: "a", kind: "part_of" }],
        wiki_links: [
          link("a", "b"),
          link("c", "d"),
          link("c", "d", { label: "alias" }),
          link("c", "missing", { to_id: undefined, status: "missing" }),
          link("c", "dup", { to_id: undefined, status: "ambiguous" }),
          link("c", "c"),
          link("c", "ghost"),
        ],
      }),
    );
    expect(edgeSummary(index)).toEqual(["note:c->note:d:wiki_link"]);
  });

  test("keeps opposite links as two directed arcs sorted deterministically", () => {
    const index = buildIndex(
      snapshot({
        notes: [note("a"), note("b")],
        wiki_links: [link("b", "a"), link("a", "b")],
      }),
    );
    expect(edgeSummary(index)).toEqual([
      "note:a->note:b:wiki_link",
      "note:b->note:a:wiki_link",
    ]);
  });
});
