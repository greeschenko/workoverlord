import { describe, expect, test } from "vitest";
import { attachmentsLinkableTo, linkableNotesForAttachment, notesUsingAttachment } from "./links";
import { buildIndex } from "./graph";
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

function attachment(id: string, noteID: string, createdAt = "2026-10-01T00:00:00Z") {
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
    created_at: createdAt,
    updated_at: createdAt,
  };
}

describe("attachment link helpers", () => {
  test("attachmentsLinkableTo excludes owned and explicitly linked files", () => {
    const index = buildIndex(snapshot({
      notes: [note("n1"), note("n2")],
      attachments: [attachment("f1", "n1"), attachment("f2", "n2"), attachment("f3", "n2")],
      attachment_links: [
        { attachment_id: "f2", note_id: "n1", created_at: "2026-10-02T00:00:00Z" },
      ],
    }));
    expect(attachmentsLinkableTo(index, "n1").map((a) => a.id)).toEqual(["f3"]);
  });

  test("notesUsingAttachment separates owner from reused notes", () => {
    const index = buildIndex(snapshot({
      notes: [note("owner"), note("reuser"), note("other")],
      attachments: [attachment("f1", "owner")],
      attachment_links: [
        { attachment_id: "f1", note_id: "reuser", created_at: "2026-10-02T00:00:00Z" },
      ],
    }));
    const usage = notesUsingAttachment(index, "f1");
    expect(usage.owner?.id).toBe("owner");
    expect(usage.linked.map((n) => n.id)).toEqual(["reuser"]);
  });

  test("linkableNotesForAttachment excludes the owner and linked notes", () => {
    const index = buildIndex(snapshot({
      notes: [note("owner"), note("reuser"), note("other")],
      attachments: [attachment("f1", "owner")],
      attachment_links: [
        { attachment_id: "f1", note_id: "reuser", created_at: "2026-10-02T00:00:00Z" },
      ],
    }));
    expect(linkableNotesForAttachment(index, "f1").map((n) => n.id)).toEqual(["other"]);
  });

  test("missing attachment yields empty linkable notes", () => {
    const index = buildIndex(snapshot({ notes: [note("n1")] }));
    expect(linkableNotesForAttachment(index, "ghost")).toEqual([]);
    expect(notesUsingAttachment(index, "ghost").owner).toBeUndefined();
  });
});

import { googleMapsURL, linkLabel, osmEmbedURL, youtubeEmbedURL, youtubeVideoID } from "./links";

describe("rich link helpers", () => {
  test("extracts YouTube ids from common URL shapes", () => {
    expect(youtubeVideoID("https://youtu.be/abc123")).toBe("abc123");
    expect(youtubeVideoID("https://www.youtube.com/watch?v=abc123&t=10")).toBe("abc123");
    expect(youtubeVideoID("https://www.youtube.com/shorts/abc123")).toBe("abc123");
    expect(youtubeVideoID("https://example.com/abc123")).toBeNull();
  });

  test("builds privacy-preserving embed URLs", () => {
    expect(youtubeEmbedURL("https://youtu.be/abc123")).toBe(
      "https://www.youtube-nocookie.com/embed/abc123",
    );
    const osm = osmEmbedURL({ lat: 50.45, lng: 30.52, zoom: 15 });
    expect(osm).toContain("openstreetmap.org/export/embed.html");
    expect(osm).toContain("marker=50.45,30.52");
    expect(googleMapsURL({ lat: 50.45, lng: 30.52 })).toContain("query=50.45,30.52");
  });

  test("labels a link with title, site, or URL", () => {
    const base = attachment("f1", "n1");
    expect(linkLabel({ ...base, kind: "link", title: "Title", url: "https://x" })).toBe("Title");
    expect(linkLabel({ ...base, kind: "link", site_name: "Site", url: "https://x" })).toBe("Site");
    expect(linkLabel({ ...base, kind: "link", url: "https://x" })).toBe("https://x");
    expect(linkLabel(base)).toBe("f1.png");
  });
});
