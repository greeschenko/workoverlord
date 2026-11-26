// Pure plans for editing operations. They decide *what* API calls an edit
// needs; the application hook executes them and keeps the undo stack. Keeping
// the decisions out of React makes them testable and keeps the UI dumb.

import { nodeKey, type GraphIndex } from "../model/graph";

export interface PartOfRef {
  from: string;
  to: string;
  kind: "part_of";
}

// siblingParents returns the note ids the note is part_of — the parents a new
// sibling copies. Deterministic order.
export function siblingParents(index: GraphIndex, noteID: string): string[] {
  const out = new Set<string>();
  for (const edge of index.edges) {
    if (edge.kind !== "part_of") continue;
    if (edge.from.kind !== "note" || edge.from.id !== noteID) continue;
    if (edge.to.kind !== "note") continue;
    out.add(edge.to.id);
  }
  return [...out].sort();
}

// movePlan replaces every part_of parent with one target. Moving under the
// only current parent is a no-op. Self/cycle checks stay server-side (409).
export function movePlan(
  noteID: string,
  currentParents: string[],
  newParent: string,
): { remove: PartOfRef[]; add: PartOfRef | null } {
  const unique = [...new Set(currentParents)].sort();
  if (unique.length === 1 && unique[0] === newParent) {
    return { remove: [], add: null };
  }
  return {
    remove: unique.map((parent) => ({ from: noteID, to: parent, kind: "part_of" as const })),
    add: { from: noteID, to: newParent, kind: "part_of" },
  };
}

// descendantNoteIDs returns everything below a note in the part_of tree,
// excluding the note itself — the notes that must not become its new parent.
export function descendantNoteIDs(index: GraphIndex, noteID: string): Set<string> {
  const children = new Map<string, string[]>();
  for (const edge of index.edges) {
    if (edge.kind !== "part_of") continue;
    if (edge.from.kind !== "note" || edge.to.kind !== "note") continue;
    const list = children.get(edge.to.id) ?? [];
    list.push(edge.from.id);
    children.set(edge.to.id, list);
  }

  const seen = new Set<string>();
  const queue = [noteID];
  while (queue.length > 0) {
    const current = queue.shift()!;
    for (const child of children.get(current) ?? []) {
      if (seen.has(child) || child === noteID) continue;
      seen.add(child);
      queue.push(child);
    }
  }
  return seen;
}

// noteNodeKey is the canvas key for a note id (used when selecting a freshly
// created note).
export function noteNodeKey(noteID: string): string {
  return nodeKey({ kind: "note", id: noteID });
}
