import { describe, expect, test } from "vitest";
import type { Attachment, GraphSnapshot, Note } from "../api/types";
import { buildIndex } from "../model/graph";
import { buildDetailTree, type DetailNode } from "./tree";

function note(id: string, extra: Partial<Note> = {}): Note {
  return {
    id,
    type: "info",
    title: `Note ${id}`,
    privacy: "public",
    created_at: "2026-10-01T00:00:00Z",
    updated_at: "2026-10-01T00:00:00Z",
    ...extra,
  };
}

function attachment(id: string, noteID: string, extra: Partial<Attachment> = {}): Attachment {
  return {
    id,
    note_id: noteID,
    filename: `${id}.png`,
    mime: "image/png",
    size: 100,
    checksum: id.padEnd(64, "0"),
    storage_key: id.padEnd(64, "0"),
    privacy: "public",
    scrubbed: true,
    width: 10,
    height: 10,
    created_at: "2026-10-01T00:00:00Z",
    updated_at: "2026-10-01T00:00:00Z",
    ...extra,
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

function children(tree: { sections: DetailNode[]; items: DetailNode[] }, section: string): DetailNode[] {
  const sectionNode = tree.sections.find((n) => n.section === section);
  if (!sectionNode) return [];
  return tree.items.filter((n) => n.parent === sectionNode.id);
}

describe("buildDetailTree", () => {
  test("returns null when the selected node is missing", () => {
    const index = buildIndex(snapshot({ notes: [note("a")] }));
    expect(buildDetailTree(index, "note:missing")).toBeNull();
    expect(buildDetailTree(index, "attachment:missing")).toBeNull();
  });

  test("builds nested sections and children for a note with full state", () => {
    const index = buildIndex(
      snapshot({
        notes: [
          note("a", {
            type: "task",
            title: "Alpha",
            body: "Body text",
            tags: ["red", "green"],
            task: { status: "pending", importance: 4, effort_min: 30 },
          }),
          note("b", { title: "Beta" }),
        ],
        relations: [{ from: "a", to: "b", kind: "part_of" }],
        attachments: [attachment("f1", "a")],
      }),
    );
    const tree = buildDetailTree(index, "note:a")!;
    expect(tree.rootKey).toBe("note:a");
    expect(tree.rootTitle).toBe("Alpha");
    expect(tree.sections.map((s) => s.section)).toEqual([
      "properties",
      "task",
      "body",
      "relations",
      "attachments",
      "actions",
    ]);
    // Sections are depth-0 pseudo-children connected to the selected node.
    for (const s of tree.sections) {
      expect(s.kind).toBe("section");
      expect(s.depth).toBe(0);
      expect(s.parent).toBe("note:a");
    }
    // Every leaf is a child of its section with a deterministic id.
    for (const item of tree.items.filter((n) => n.kind !== "section")) {
      expect(item.depth).toBe(1);
      expect(item.parent).toContain(":section:");
      expect(item.id.startsWith("detail:note:a:")).toBe(true);
    }
    expect(tree).toEqual(buildDetailTree(index, "note:a"));

    const props = children(tree, "properties");
    expect(props.map((p) => `${p.kind}:${p.title}:${p.value ?? ""}`)).toEqual([
      "property:title:Alpha",
      "property:type:task",
      "property:privacy:public",
      "tag:#red:",
      "tag:#green:",
    ]);
    expect(props.find((p) => p.testId === "panel-title")?.value).toBe("Alpha");
    expect(props.find((p) => p.kind === "property" && p.title === "type")?.testId).toBe("panel-type");
    expect(props.find((p) => p.kind === "property" && p.title === "privacy")?.testId).toBe("panel-privacy");

    const task = children(tree, "task");
    expect(task.map((t) => t.kind)).toEqual(["meta", "meta", "meta", "meta", "runtime"]);
    expect(task.filter((t) => t.kind === "meta").map((t) => t.title)).toEqual([
      "status",
      "importance",
      "effort",
      "due",
    ]);

    expect(children(tree, "body")).toHaveLength(1);
    const rels = children(tree, "relations");
    expect(rels).toHaveLength(1);
    expect(rels[0].relation).toMatchObject({
      from: "a",
      to: "b",
      kind: "part_of",
      direction: "out",
      title: "Beta",
      otherID: "b",
    });

    const atts = children(tree, "attachments");
    expect(atts.map((a) => a.action ?? a.kind)).toEqual([
      "attach-file",
      "link-existing",
      "add-link",
      "add-drawing",
      "attachment",
    ]);
    expect(atts.find((a) => a.kind === "attachment")?.attachmentID).toBe("f1");

    const actions = children(tree, "actions").map((a) => a.action);
    expect(actions).toEqual([
      "pin",
      "task",
      "rename",
      "body",
      "preview-body",
      "tags",
      "move",
      "relate",
      "properties",
      "delete",
    ]);
  });

  test("adds schedule only when task has recurrence and omits empty task/body sections", () => {
    const recurring = buildIndex(
      snapshot({
        notes: [
          note("r", {
            type: "task",
            task: {
              status: "pending",
              importance: 3,
              effort_min: 10,
              recurrence: { frequency: "daily", interval: 1 },
            },
          }),
        ],
      }),
    );
    const recurringTree = buildDetailTree(recurring, "note:r")!;
    expect(recurringTree.sections.map((s) => s.section)).toEqual([
      "properties",
      "task",
      "relations",
      "attachments",
      "actions",
    ]);
    expect(children(recurringTree, "task").some((n) => n.kind === "schedule")).toBe(true);

    const plain = buildDetailTree(
      buildIndex(snapshot({ notes: [note("p")] })),
      "note:p",
    )!;
    expect(plain.sections.some((s) => s.section === "task")).toBe(false);
    expect(plain.sections.some((s) => s.section === "body")).toBe(false);
    expect(children(plain, "actions").map((a) => a.action)).not.toContain("task");
  });

  test("goal action adds goal-next", () => {
    const index = buildIndex(snapshot({ notes: [note("g", { type: "goal" })] }));
    const tree = buildDetailTree(index, "note:g")!;
    expect(children(tree, "actions").map((a) => a.action)).toContain("goal-next");
  });

  test("builds preview, metadata, actions and usage children for an attachment", () => {
    const index = buildIndex(
      snapshot({
        notes: [note("owner", { title: "Owner note" }), note("user", { title: "Using note" })],
        attachments: [
          attachment("f1", "owner", {
            kind: "link",
            filename: "https://example.com",
            mime: "text/uri-list",
            provider: "generic",
            url: "https://example.com",
            geo: { lat: 50.45, lng: 30.52 },
            title: "Preview of example.com",
          }),
        ],
        attachment_links: [
          { attachment_id: "f1", note_id: "user", created_at: "2026-10-01T00:00:00Z" },
        ],
      }),
    );
    const tree = buildDetailTree(index, "attachment:f1")!;
    expect(tree.rootTitle).toBe("https://example.com");
    expect(tree.sections.map((s) => s.section)).toEqual([
      "preview",
      "metadata",
      "usage",
      "actions",
    ]);
    expect(children(tree, "preview")).toHaveLength(1);
    expect(children(tree, "metadata").map((m) => m.title)).toEqual([
      "kind",
      "mime",
      "provider",
      "pixels",
      "location",
    ]);
    expect(children(tree, "usage").map((u) => `${u.usageKind}:${u.title}`)).toEqual([
      "owner:Owner note",
      "linked:Using note",
    ]);
    expect(children(tree, "actions").map((a) => a.action)).toEqual([
      "pin-position",
      "link-to-note",
      "delete-attachment",
    ]);
  });

  test("drawing attachment exposes edit-drawing action", () => {
    const index = buildIndex(
      snapshot({
        notes: [note("owner")],
        attachments: [attachment("d1", "owner", { kind: "drawing", mime: "image/png" })],
      }),
    );
    const tree = buildDetailTree(index, "attachment:d1")!;
    expect(children(tree, "actions").map((a) => a.action)).toContain("edit-drawing");
  });
});


describe("wiki links detail section", () => {
  test("shows outgoing links and incoming backlinks with statuses", () => {
    const index = buildIndex(
      snapshot({
        notes: [
          note("a", { title: "Alpha", body: "See [[Beta]] and [[Missing]]" }),
          note("b", { title: "Beta", body: "Back to [[Alpha]]" }),
        ],
        wiki_links: [
          { from_id: "a", target: "Beta", label: "Beta", to_id: "b", status: "resolved" },
          { from_id: "a", target: "Missing", label: "Missing", status: "missing" },
          { from_id: "b", target: "Alpha", label: "Alpha", to_id: "a", status: "resolved" },
        ],
      }),
    );
    const tree = buildDetailTree(index, "note:a")!;
    expect(tree.sections.map((s) => s.section)).toContain("links");
    const links = children(tree, "links");
    expect(links.map((n) => `${n.wikiDirection}:${n.title}:${n.wikiStatus}`)).toEqual([
      "out:Beta:resolved",
      "out:Missing:missing",
      "in:Beta:resolved",
    ]);
    expect(links[0].wikiNoteID).toBe("b");
    expect(links[2].wikiNoteID).toBe("b");
  });

  test("omits LINKS when a note has no wiki links or mentions", () => {
    const index = buildIndex(snapshot({ notes: [note("a", { title: "Plain" })] }));
    const tree = buildDetailTree(index, "note:a")!;
    expect(tree.sections.map((s) => s.section)).not.toContain("links");
  });
});
