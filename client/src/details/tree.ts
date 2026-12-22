// Pure description of the virtual "pseudo-children" shown around the selected
// note or attachment. These nodes are never persisted, never part of the
// graph snapshot and never sent to the API/MCP: they are a derived projection
// of the selected element's state and available actions.

import type { Attachment } from "../api/types";
import type { GraphIndex } from "../model/graph";
import { parseNodeKey } from "../model/graph";

export type DetailSection =
  | "properties"
  | "task"
  | "body"
  | "relations"
  | "attachments"
  | "links"
  | "actions"
  | "preview"
  | "metadata"
  | "usage";

export type DetailNodeKind =
  | "section"
  | "property"
  | "tag"
  | "meta"
  | "runtime"
  | "schedule"
  | "body"
  | "relation"
  | "attachment"
  | "wiki"
  | "action"
  | "preview"
  | "usage";

export type DetailActionID =
  | "properties"
  | "pin"
  | "pin-position"
  | "task"
  | "goal-next"
  | "rename"
  | "body"
  | "preview-body"
  | "tags"
  | "move"
  | "relate"
  | "delete"
  | "attach-file"
  | "link-existing"
  | "add-link"
  | "add-drawing"
  | "edit-drawing"
  | "preview-attachment"
  | "link-to-note"
  | "delete-attachment";

export interface DetailRelation {
  from: string;
  to: string;
  kind: string;
  direction: "in" | "out";
  title: string;
  otherID: string;
}

export interface DetailNode {
  id: string;
  parent: string;
  depth: 0 | 1;
  section: DetailSection;
  kind: DetailNodeKind;
  title: string;
  value?: string;
  noteID?: string;
  attachmentID?: string;
  tag?: string;
  action?: DetailActionID;
  relation?: DetailRelation;
  usageKind?: "owner" | "linked";
  testId?: string;
  /** Wiki-link metadata for read-only LINKS/backlinks items. */
  wikiTarget?: string;
  wikiStatus?: "resolved" | "missing" | "ambiguous";
  wikiDirection?: "out" | "in";
  wikiNoteID?: string;
  /** Conservative world-space box used for deterministic placement. */
  w: number;
  h: number;
}

export interface DetailTree {
  rootKey: string;
  rootTitle: string;
  sections: DetailNode[];
  items: DetailNode[];
}

const SECTION_W = 210;
const SECTION_H = 40;

function sectionNode(
  rootKey: string,
  section: DetailSection,
  title: string,
): DetailNode {
  return {
    id: `detail:${rootKey}:section:${section}`,
    parent: rootKey,
    depth: 0,
    section,
    kind: "section",
    title,
    w: SECTION_W,
    h: SECTION_H,
  };
}

function itemNode(
  rootKey: string,
  sectionID: string,
  section: DetailSection,
  key: string,
  patch: Omit<DetailNode, "id" | "parent" | "depth" | "section" | "w" | "h"> & {
    w?: number;
    h?: number;
  },
): DetailNode {
  return {
    id: `detail:${rootKey}:${section}:${key}`,
    parent: `detail:${rootKey}:section:${sectionID}`,
    depth: 1,
    section,
    w: 190,
    h: 40,
    ...patch,
  };
}

function relationRows(index: GraphIndex, noteID: string): DetailRelation[] {
  const rows: DetailRelation[] = [];
  for (const edge of index.edges) {
    if (edge.from.kind !== "note" || edge.to.kind !== "note") continue;
    if (edge.from.id === noteID) {
      rows.push({
        from: edge.from.id,
        to: edge.to.id,
        kind: edge.kind,
        direction: "out",
        title: index.notes.get(edge.to.id)?.title ?? edge.to.id,
        otherID: edge.to.id,
      });
    } else if (edge.to.id === noteID) {
      rows.push({
        from: edge.from.id,
        to: edge.to.id,
        kind: edge.kind,
        direction: "in",
        title: index.notes.get(edge.from.id)?.title ?? edge.from.id,
        otherID: edge.from.id,
      });
    }
  }
  return rows;
}

function attachmentKind(attachment: Attachment): "file" | "link" | "drawing" {
  return attachment.kind ?? "file";
}

function buildNoteTree(index: GraphIndex, rootKey: string, noteID: string): DetailTree | null {
  const note = index.notes.get(noteID);
  if (!note) return null;
  const sections: DetailNode[] = [];
  const items: DetailNode[] = [];

  const addSection = (section: DetailSection, title: string): string => {
    const node = sectionNode(rootKey, section, title);
    sections.push(node);
    return node.id;
  };

  // PROPERTIES -------------------------------------------------------------
  addSection("properties", "PROPERTIES");
  items.push(
    itemNode(rootKey, "properties", "properties", "title", {
      kind: "property",
      title: "title",
      value: note.title,
      noteID: note.id,
      testId: "panel-title",
      w: 280,
    }),
    itemNode(rootKey, "properties", "properties", "type", {
      kind: "property",
      title: "type",
      value: note.type,
      noteID: note.id,
      action: "properties",
      testId: "panel-type",
      w: 180,
    }),
    itemNode(rootKey, "properties", "properties", "privacy", {
      kind: "property",
      title: "privacy",
      value: note.privacy,
      noteID: note.id,
      action: "properties",
      testId: "panel-privacy",
      w: 200,
    }),
  );
  for (const tag of note.tags ?? []) {
    items.push(
      itemNode(rootKey, "properties", "properties", `tag:${tag}`, {
        kind: "tag",
        title: `#${tag}`,
        tag,
        noteID: note.id,
        w: Math.min(240, Math.max(110, 46 + tag.length * 8)),
      }),
    );
  }
  if ((note.tags ?? []).length === 0) {
    items.push(
      itemNode(rootKey, "properties", "properties", "tags-empty", {
        kind: "property",
        title: "tags",
        value: "none",
        noteID: note.id,
        action: "tags",
        w: 150,
      }),
    );
  }

  // TASK -------------------------------------------------------------------
  if (note.task) {
    addSection("task", "TASK");
    const task = note.task;
    items.push(
      itemNode(rootKey, "task", "task", "meta:status", {
        kind: "meta",
        title: "status",
        value: task.status,
        noteID: note.id,
        w: 170,
      }),
      itemNode(rootKey, "task", "task", "meta:importance", {
        kind: "meta",
        title: "importance",
        value: String(task.importance),
        noteID: note.id,
        w: 170,
      }),
      itemNode(rootKey, "task", "task", "meta:effort", {
        kind: "meta",
        title: "effort",
        value: `${task.effort_min} min`,
        noteID: note.id,
        w: 170,
      }),
      itemNode(rootKey, "task", "task", "meta:due", {
        kind: "meta",
        title: "due",
        value: task.due_at ? new Date(task.due_at).toLocaleString() : "—",
        noteID: note.id,
        w: 230,
      }),
      itemNode(rootKey, "task", "task", "runtime", {
        kind: "runtime",
        title: "SESSION",
        noteID: note.id,
        w: 300,
        h: 130,
      }),
    );
    if (task.recurrence) {
      items.push(
        itemNode(rootKey, "task", "task", "schedule", {
          kind: "schedule",
          title: "SCHEDULE",
          noteID: note.id,
          w: 300,
          h: 120,
        }),
      );
    }
  }

  // BODY -------------------------------------------------------------------
  if (note.body?.trim()) {
    addSection("body", "BODY");
    items.push(
      itemNode(rootKey, "body", "body", "body", {
        kind: "body",
        title: "BODY",
        value: note.body,
        noteID: note.id,
        w: 600,
        h: 220,
      }),
    );
  }

  // LINKS / WIKI BACKLINKS ------------------------------------------------
  const outgoingLinks = index.wikiLinks.filter((link) => link.from_id === note.id);
  const incomingLinks: typeof index.wikiLinks = [];
  const incomingSeen = new Set<string>();
  for (const link of index.wikiLinks) {
    if (
      link.status === "resolved" &&
      link.to_id === note.id &&
      link.from_id !== note.id &&
      !incomingSeen.has(link.from_id)
    ) {
      incomingSeen.add(link.from_id);
      incomingLinks.push(link);
    }
  }
  if (outgoingLinks.length > 0 || incomingLinks.length > 0) {
    addSection("links", "LINKS");
    outgoingLinks.forEach((link, i) => {
      items.push(
        itemNode(rootKey, "links", "links", `wiki:out:${i}:${link.target}:${link.label}`, {
          kind: "wiki",
          title: link.label || link.target,
          value: link.label && link.label !== link.target ? link.target : undefined,
          noteID: note.id,
          wikiTarget: link.target,
          wikiStatus: link.status,
          wikiDirection: "out",
          wikiNoteID: link.to_id,
          w: 280,
          h: 52,
        }),
      );
    });
    incomingLinks.forEach((link, i) => {
      const source = index.notes.get(link.from_id);
      items.push(
        itemNode(rootKey, "links", "links", `wiki:in:${i}:${link.from_id}`, {
          kind: "wiki",
          title: source?.title ?? link.target,
          noteID: note.id,
          wikiTarget: source?.title ?? link.target,
          wikiStatus: "resolved",
          wikiDirection: "in",
          wikiNoteID: link.from_id,
          w: 280,
          h: 52,
        }),
      );
    });
  }

  // RELATIONS --------------------------------------------------------------
  addSection("relations", "RELATIONS");
  let relationIndex = 0;
  for (const relation of relationRows(index, note.id)) {
    relationIndex++;
    items.push(
      itemNode(
        rootKey,
        "relations",
        "relations",
        `relation:${relationIndex}:${relation.from}|${relation.kind}|${relation.to}`,
        {
          kind: "relation",
          title: relation.title,
          noteID: note.id,
          relation,
          w: 280,
          h: 64,
        },
      ),
    );
  }
  // ATTACHMENTS ------------------------------------------------------------
  addSection("attachments", "ATTACHMENTS");
  const attachmentActions: { id: DetailActionID; title: string; testId?: string }[] = [
    { id: "attach-file", title: "Attach file" },
    { id: "link-existing", title: "Link existing" },
    { id: "add-link", title: "Add link", testId: "add-link" },
    { id: "add-drawing", title: "Draw", testId: "add-drawing" },
  ];
  for (const a of attachmentActions) {
    items.push(
      itemNode(rootKey, "attachments", "attachments", `action:${a.id}`, {
        kind: "action",
        title: a.title,
        action: a.id,
        noteID: note.id,
        testId: a.testId,
        w: 190,
      }),
    );
  }
  for (const a of index.attachmentsByNote.get(note.id) ?? []) {
    items.push(
      itemNode(rootKey, "attachments", "attachments", `attachment:${a.id}`, {
        kind: "attachment",
        title: a.kind === "link" ? (a.title ?? a.filename) : a.filename,
        attachmentID: a.id,
        noteID: note.id,
        w: 300,
        h: 68,
      }),
    );
  }

  // ACTIONS ----------------------------------------------------------------
  addSection("actions", "ACTIONS");
  const actions: { id: DetailActionID; title: string; testId?: string }[] = [
    { id: "pin", title: "pin" },
    ...(note.task ? [{ id: "task" as const, title: "Task attrs", testId: "task-edit" }] : []),
    ...(note.type === "goal" ? [{ id: "goal-next" as const, title: "Next action", testId: "goal-next" }] : []),
    { id: "rename", title: "Rename" },
    { id: "body", title: "Body" },
    { id: "preview-body", title: "Preview", testId: "detail-preview-body" },
    { id: "tags", title: "Tags" },
    { id: "move", title: "Move" },
    { id: "relate", title: "Relate" },
    { id: "properties", title: "Properties", testId: "open-properties" },
    { id: "delete", title: "Delete", testId: "delete-note" },
  ];
  for (const a of actions) {
    items.push(
      itemNode(rootKey, "actions", "actions", `action:${a.id}`, {
        kind: "action",
        title: a.title,
        action: a.id,
        noteID: note.id,
        testId: a.testId,
        w: a.id === "pin" ? 130 : 180,
      }),
    );
  }

  return { rootKey, rootTitle: note.title, sections, items };
}

function buildAttachmentTree(
  index: GraphIndex,
  rootKey: string,
  attachmentID: string,
): DetailTree | null {
  const attachment = index.attachments.get(attachmentID);
  if (!attachment) return null;
  const sections: DetailNode[] = [];
  const items: DetailNode[] = [];

  const addSection = (section: DetailSection, title: string): void => {
    sections.push(sectionNode(rootKey, section, title));
  };

  const kind = attachmentKind(attachment);

  // PREVIEW ----------------------------------------------------------------
  addSection("preview", "PREVIEW");
  items.push(
    itemNode(rootKey, "preview", "preview", "preview", {
      kind: "preview",
      title: attachment.title ?? attachment.filename,
      attachmentID: attachment.id,
      testId: "link-card-title",
      w: 300,
      h: kind === "link" ? 230 : 220,
    }),
  );

  // METADATA ---------------------------------------------------------------
  addSection("metadata", "METADATA");
  const meta: [string, string][] = [
    ["kind", kind],
    ["mime", attachment.mime],
  ];
  if (kind === "link") meta.push(["provider", attachment.provider ?? "link"]);
  else meta.push(["size", `${attachment.size} B`]);
  meta.push([
    "pixels",
    attachment.width ? `${attachment.width}×${attachment.height}` : "—",
  ]);
  if (kind === "link" && attachment.geo) {
    meta.push([
      "location",
      `${attachment.geo.lat.toFixed(4)}, ${attachment.geo.lng.toFixed(4)}`,
    ]);
  } else if (kind !== "link") {
    meta.push(["scrubbed", attachment.scrubbed ? "yes" : "no"]);
  }
  for (const [key, value] of meta) {
    items.push(
      itemNode(rootKey, "metadata", "metadata", `meta:${key}`, {
        kind: "meta",
        title: key,
        value,
        attachmentID: attachment.id,
        w: 190,
      }),
    );
  }

  // USAGE ------------------------------------------------------------------
  const owner = index.notes.get(attachment.note_id);
  // Explicit reuse links are reflected in attachmentsByNote; exclude the
  // owner note (rendered first as the privacy origin).
  const linked = [...index.notes.values()]
    .filter(
      (n) =>
        n.id !== attachment.note_id &&
        (index.attachmentsByNote.get(n.id) ?? []).some((a) => a.id === attachment.id),
    )
    .sort((a, b) => a.title.localeCompare(b.title) || a.id.localeCompare(b.id));
  addSection("usage", "USED BY");
  if (owner) {
    items.push(
      itemNode(rootKey, "usage", "usage", `owner:${owner.id}`, {
        kind: "usage",
        title: owner.title,
        noteID: owner.id,
        attachmentID: attachment.id,
        usageKind: "owner",
        w: 270,
        h: 50,
      }),
    );
  }
  for (const n of linked) {
    items.push(
      itemNode(rootKey, "usage", "usage", `linked:${n.id}`, {
        kind: "usage",
        title: n.title,
        noteID: n.id,
        attachmentID: attachment.id,
        usageKind: "linked",
        w: 270,
        h: 50,
      }),
    );
  }

  // ACTIONS ----------------------------------------------------------------
  addSection("actions", "ACTIONS");
  const actions: { id: DetailActionID; title: string; testId?: string }[] = [
    { id: "pin-position", title: "Pin position" },
    ...(kind !== "link"
      ? [{ id: "preview-attachment" as const, title: "Preview", testId: "preview-attachment" }]
      : []),
    ...(kind === "drawing"
      ? [{ id: "edit-drawing" as const, title: "Edit drawing", testId: "edit-drawing" }]
      : []),
    { id: "link-to-note", title: "Link to note" },
    {
      id: "delete-attachment",
      title: "Delete attachment",
      testId: "delete-attachment",
    },
  ];
  for (const a of actions) {
    items.push(
      itemNode(rootKey, "actions", "actions", `action:${a.id}`, {
        kind: "action",
        title: a.title,
        action: a.id,
        attachmentID: attachment.id,
        testId: a.testId,
        w: a.id === "delete-attachment" ? 220 : 190,
      }),
    );
  }

  return {
    rootKey,
    rootTitle: attachment.filename,
    sections,
    items,
  };
}

export function buildDetailTree(index: GraphIndex, selected: string | null): DetailTree | null {
  if (!selected) return null;
  const ref = parseNodeKey(selected);
  if (ref.kind === "note") return buildNoteTree(index, selected, ref.id);
  if (ref.kind === "attachment") return buildAttachmentTree(index, selected, ref.id);
  return null;
}
