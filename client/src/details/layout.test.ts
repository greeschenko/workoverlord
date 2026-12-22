import { describe, expect, test } from "vitest";
import { buildDetailTree } from "./tree";
import { layoutDetailTree, type DetailRect } from "./layout";
import type { Attachment, GraphSnapshot, Note } from "../api/types";
import { buildIndex } from "../model/graph";

function note(id: string, extra: Partial<Note> = {}): Note {
  return {
    id,
    type: "info",
    title: id,
    privacy: "public",
    created_at: "2026-10-01T00:00:00Z",
    updated_at: "2026-10-01T00:00:00Z",
    ...extra,
  };
}

function attachment(id: string, noteID: string): Attachment {
  return {
    id,
    note_id: noteID,
    kind: "link",
    filename: "link-youtube.url",
    mime: "text/uri-list",
    size: 0,
    checksum: id.padEnd(64, "0"),
    storage_key: id.padEnd(64, "0"),
    privacy: "public",
    scrubbed: true,
    width: 0,
    height: 0,
    url: "https://www.youtube.com/watch?v=abc123",
    provider: "youtube",
    title: "Preview of youtube.com",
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

function overlaps(a: DetailRect, b: DetailRect, margin = 0): boolean {
  return (
    Math.abs(a.x - b.x) < (a.w + b.w) / 2 + margin &&
    Math.abs(a.y - b.y) < (a.h + b.h) / 2 + margin
  );
}

function expectNoOverlap(rects: Map<string, DetailRect>): void {
  const entries = [...rects.entries()];
  for (let i = 0; i < entries.length; i++) {
    for (let j = i + 1; j < entries.length; j++) {
      const [aID, a] = entries[i];
      const [bID, b] = entries[j];
      expect(overlaps(a, b), `${aID} overlaps ${bID}`).toBe(false);
    }
  }
}

function sideOf(section: DetailRect, root: { x: number; y: number }): string {
  const dx = section.x - root.x;
  const dy = section.y - root.y;
  if (Math.abs(dx) > 140) return dx > 0 ? "right" : "left";
  if (Math.abs(dy) > 40) return dy > 0 ? "bottom" : "top";
  return "center";
}

describe("layoutDetailTree", () => {
  const index = buildIndex(
    snapshot({
      notes: [
        note("a", {
          type: "task",
          body: "Some body",
          tags: ["red"],
          task: { status: "pending", importance: 3, effort_min: 20 },
        }),
        note("b", { title: "Beta" }),
      ],
      relations: [{ from: "a", to: "b", kind: "part_of" }],
    }),
  );
  const tree = buildDetailTree(index, "note:a")!;
  const root = { x: 100, y: -50 };

  test("is deterministic and assigns a box to every pseudo-child", () => {
    const first = layoutDetailTree(tree, root);
    const second = layoutDetailTree(tree, root);
    expect([...first.entries()]).toEqual([...second.entries()]);
    expect(first.size).toBe(tree.sections.length + tree.items.filter((n) => n.kind !== "section").length);
    for (const node of [...tree.sections, ...tree.items.filter((n) => n.kind !== "section")]) {
      const rect = first.get(node.id)!;
      expect(rect).toBeDefined();
      expect(rect.w).toBeGreaterThan(0);
      expect(rect.h).toBeGreaterThan(0);
      expect(Number.isFinite(rect.x)).toBe(true);
      expect(Number.isFinite(rect.y)).toBe(true);
    }
  });

  test("uses left, right, top and bottom sides and keeps every pseudo card apart", () => {
    const rects = layoutDetailTree(tree, root);
    expectNoOverlap(rects);
    const sides = new Set<string>();
    for (const section of tree.sections) {
      if (section.section === "body") continue;
      const sr = rects.get(section.id)!;
      sides.add(sideOf(sr, root));
      const items = tree.items.filter((n) => n.parent === section.id);
      for (const item of items) {
        const ir = rects.get(item.id)!;
        // Items sit further outward from the root than their section.
        const dx = Math.abs(ir.x - root.x);
        const dy = Math.abs(ir.y - root.y);
        const sx = Math.abs(sr.x - root.x);
        const sy = Math.abs(sr.y - root.y);
        expect(Math.max(dx, dy)).toBeGreaterThan(Math.max(sx, sy));
      }
    }
    expect(sides).toEqual(new Set(["left", "right", "top", "bottom"]));
  });

  test("renders the body card at double width and keeps its whole wing clear", () => {
    const bodySection = tree.sections.find((s) => s.section === "body")!;
    const bodyItem = tree.items.find((n) => n.kind === "body")!;
    expect(bodyItem.w).toBe(600);
    const rects = layoutDetailTree(tree, root);
    const sr = rects.get(bodySection.id)!;
    const br = rects.get(bodyItem.id)!;
    expect(br.w).toBe(600);
    expectNoOverlap(rects);
    expect(overlaps(br, sr)).toBe(false);
  });

  test("places the wide body wing clear of real nodes on all four sides", () => {
    const bodyItem = tree.items.find((n) => n.kind === "body")!;
    const bodySection = tree.sections.find((s) => s.section === "body")!;
    const obstacles: DetailRect[] = [
      { x: root.x + 900, y: root.y, w: 420, h: 600 },
      { x: root.x - 900, y: root.y, w: 420, h: 600 },
      { x: root.x, y: root.y + 900, w: 1200, h: 420 },
      { x: root.x, y: root.y - 900, w: 1200, h: 420 },
    ];
    const rects = layoutDetailTree(tree, root, { obstacles });
    const br = rects.get(bodyItem.id)!;
    const sr = rects.get(bodySection.id)!;
    for (const obstacle of obstacles) {
      expect(overlaps(br, obstacle)).toBe(false);
      expect(overlaps(sr, obstacle)).toBe(false);
    }
    expectNoOverlap(rects);
  });

  test("uses the free top/bottom side when left and right are blocked", () => {
    const bodyItem = tree.items.find((n) => n.kind === "body")!;
    const obstacles: DetailRect[] = [
      { x: root.x + 860, y: root.y, w: 420, h: 620 },
      { x: root.x - 860, y: root.y, w: 420, h: 620 },
    ];
    const rects = layoutDetailTree(tree, root, { obstacles });
    const br = rects.get(bodyItem.id)!;
    for (const obstacle of obstacles) expect(overlaps(br, obstacle)).toBe(false);
    // Blocked left/right would push x far out; top/bottom is closer and clear.
    expect(Math.abs(br.x - root.x)).toBeLessThan(860);
    expect(Math.abs(br.y - root.y)).toBeGreaterThan(100);
  });

  test("uses measured size overrides and keeps measured preview cards clear", () => {
    const bodyItem = tree.items.find((n) => n.kind === "body")!;
    const sizes = new Map([[bodyItem.id, { w: 600, h: 520 }]]);
    const rects = layoutDetailTree(tree, root, { sizes });
    expect(rects.get(bodyItem.id)!.h).toBe(520);
    expectNoOverlap(rects);

    const linkIndex = buildIndex(
      snapshot({
        notes: [note("owner", { title: "Owner note" })],
        attachments: [attachment("f1", "owner")],
      }),
    );
    const linkTree = buildDetailTree(linkIndex, "attachment:f1")!;
    const preview = linkTree.items.find((n) => n.kind === "preview")!;
    expect(preview.w).toBe(300);
    const previewRects = layoutDetailTree(linkTree, root, {
      rootSize: { w: 132, h: 132 },
      sizes: new Map([[preview.id, { w: 300, h: 420 }]]),
    });
    expect(previewRects.get(preview.id)!.h).toBe(420);
    expectNoOverlap(previewRects);
  });
});
