import { describe, expect, test } from "vitest";
import type { Attachment, GraphSnapshot } from "../api/types";
import { buildIndex, nodeKey, attachmentRef } from "../model/graph";
import { thumbnailRequestsInBounds } from "./lazyThumbnails";

function att(id: string, extra: Partial<Attachment> = {}): Attachment {
  return {
    id,
    note_id: "n1",
    filename: `${id}.png`,
    mime: "image/png",
    size: 10,
    checksum: id.padEnd(64, "0"),
    storage_key: `key-${id}`,
    privacy: "public",
    scrubbed: true,
    width: 10,
    height: 10,
    created_at: "2026-10-01T00:00:00Z",
    updated_at: "2026-10-01T00:00:00Z",
    ...extra,
  };
}

const snapshot: GraphSnapshot = {
  etag: "e1",
  notes: [
    {
      id: "n1",
      type: "info",
      title: "Owner",
      privacy: "public",
      created_at: "2026-10-01T00:00:00Z",
      updated_at: "2026-10-01T00:00:00Z",
    },
  ],
  attachments: [
    att("near"),
    att("far"),
    att("link", {
      kind: "link",
      mime: "text/html",
      preview_key: "preview-link",
      filename: "https://example.com",
    }),
    att("generic", { mime: "application/pdf", filename: "doc.pdf" }),
  ],
  relations: [],
  attachment_links: [],
  canvas_nodes: [],
    wiki_links: [],
};

describe("lazy thumbnail selection", () => {
  test("requests only visible image/link attachments near the viewport", () => {
    const index = buildIndex(snapshot);
    const positions = new Map<string, { x: number; y: number }>([
      [nodeKey(attachmentRef("near")), { x: 100, y: 100 }],
      [nodeKey(attachmentRef("far")), { x: 5000, y: 5000 }],
      [nodeKey(attachmentRef("link")), { x: 150, y: 100 }],
      [nodeKey(attachmentRef("generic")), { x: 120, y: 100 }],
    ]);
    const requests = thumbnailRequestsInBounds(
      index,
      positions,
      { x: 0, y: 0, w: 300, h: 300 },
      132,
      132,
      (id) => `/preview/${id}`,
      (id) => `/content/${id}`,
    );
    expect(requests).toEqual([
      { id: "link", storageKey: "preview-link", url: "/preview/link", kind: "link" },
      { id: "near", storageKey: "key-near", url: "/content/near", kind: "image" },
    ]);
  });
});
