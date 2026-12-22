// The client's in-memory graph index. Everything the canvas draws is derived
// from one snapshot: nodes (notes + file nodes), edges (typed relations plus
// attachment reuse), stored positions, and the attachment lists shown in the
// detail pseudo-children.

import type { Attachment, GraphSnapshot, Note, WikiLink } from "../api/types";

export type NodeKind = "note" | "attachment";

export interface NodeRef {
  kind: NodeKind;
  id: string;
}

export function nodeKey(ref: NodeRef): string {
  return `${ref.kind}:${ref.id}`;
}

// parseNodeKey is the inverse of nodeKey. Ids are hex, so the first colon is
// always the kind separator.
export function parseNodeKey(key: string): NodeRef {
  const i = key.indexOf(":");
  return { kind: key.slice(0, i) as NodeKind, id: key.slice(i + 1) };
}

export function noteRef(id: string): NodeRef {
  return { kind: "note", id };
}

export function attachmentRef(id: string): NodeRef {
  return { kind: "attachment", id };
}

export interface CanvasEdge {
  from: NodeRef;
  to: NodeRef;
  // A relation kind (part_of, depends_on, …) or "attached_to" for file nodes.
  kind: string;
}

export interface GraphIndex {
  notes: Map<string, Note>;
  attachments: Map<string, Attachment>;
  // Deterministic: notes by id, then attachments by id.
  nodes: NodeRef[];
  edges: CanvasEdge[];
  // Stored manual positions, keyed by nodeKey.
  stored: Map<string, { x: number; y: number }>;
  // Keys whose stored position is pinned against arrange.
  storedPinned: Set<string>;
  // Owned + explicitly linked attachments, deduped, oldest first.
  attachmentsByNote: Map<string, Attachment[]>;
  // Derived wiki-link projection from note bodies (read-only).
  wikiLinks: WikiLink[];
}

export function buildIndex(snapshot: GraphSnapshot): GraphIndex {
  const notes = new Map(snapshot.notes.map((n) => [n.id, n] as const));
  const attachments = new Map(snapshot.attachments.map((a) => [a.id, a] as const));

  const nodes: NodeRef[] = [
    ...[...notes.keys()].sort().map(noteRef),
    ...[...attachments.keys()].sort().map(attachmentRef),
  ];

  const exists = (ref: NodeRef): boolean =>
    ref.kind === "note" ? notes.has(ref.id) : attachments.has(ref.id);

  const edges: CanvasEdge[] = [];
  const seen = new Set<string>();
  const addEdge = (from: NodeRef, to: NodeRef, kind: string): void => {
    if (!exists(from) || !exists(to)) return;
    const id = `${nodeKey(from)}|${kind}|${nodeKey(to)}`;
    if (seen.has(id)) return;
    seen.add(id);
    edges.push({ from, to, kind });
  };

  for (const r of snapshot.relations) {
    addEdge(noteRef(r.from), noteRef(r.to), r.kind);
  }
  // A file node hangs off its owner note…
  for (const a of snapshot.attachments) {
    addEdge(attachmentRef(a.id), noteRef(a.note_id), "attached_to");
  }
  // …and off every note that explicitly reuses it.
  for (const l of snapshot.attachment_links) {
    addEdge(attachmentRef(l.attachment_id), noteRef(l.note_id), "attached_to");
  }

  const stored = new Map<string, { x: number; y: number }>();
  const storedPinned = new Set<string>();
  for (const c of snapshot.canvas_nodes) {
    const key = nodeKey({ kind: c.kind, id: c.id });
    stored.set(key, { x: c.x, y: c.y });
    if (c.pinned) storedPinned.add(key);
  }

  const attachmentsByNote = new Map<string, Attachment[]>();
  const push = (noteID: string, a: Attachment): void => {
    const list = attachmentsByNote.get(noteID) ?? [];
    if (!list.some((x) => x.id === a.id)) list.push(a);
    attachmentsByNote.set(noteID, list);
  };
  for (const a of snapshot.attachments) push(a.note_id, a);
  for (const l of snapshot.attachment_links) {
    const a = attachments.get(l.attachment_id);
    if (a) push(l.note_id, a);
  }
  for (const list of attachmentsByNote.values()) {
    list.sort((a, b) =>
      a.created_at === b.created_at
        ? a.id.localeCompare(b.id)
        : a.created_at.localeCompare(b.created_at),
    );
  }

  return {
    notes,
    attachments,
    nodes,
    edges,
    stored,
    storedPinned,
    attachmentsByNote,
    wikiLinks: snapshot.wiki_links ?? [],
  };
}
