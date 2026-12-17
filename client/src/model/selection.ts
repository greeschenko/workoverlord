// Multi-selection helpers. The selection is a set of canvas keys with one
// primary node (the detail pseudo-children, navigation anchor). Visual mode selects a
// whole part_of subtree; move operations only re-parent the roots of the
// selection because descendants follow their parent automatically.

import { descendantNoteIDs } from "../editing/plans";
import { nodeKey, parseNodeKey, type GraphIndex } from "./graph";

export function subtreeKeys(index: GraphIndex, key: string): Set<string> {
  const keys = new Set<string>([key]);
  const ref = parseNodeKey(key);
  if (ref.kind !== "note") return keys;
  for (const id of descendantNoteIDs(index, ref.id)) {
    keys.add(nodeKey({ kind: "note", id }));
  }
  return keys;
}

// subtreeWithAttachments widens a subtree selection with every file node that
// hangs off a note inside it (owner edge or explicit reuse link). Arrange uses
// this so a subtree lands together with its files.
export function subtreeWithAttachments(index: GraphIndex, keys: Set<string>): Set<string> {
  const out = new Set(keys);
  for (const edge of index.edges) {
    if (edge.kind !== "attached_to") continue;
    if (edge.from.kind !== "attachment" || edge.to.kind !== "note") continue;
    if (out.has(nodeKey(edge.to))) out.add(nodeKey(edge.from));
  }
  return out;
}

// selectionRoots returns the selected notes that have no other selected note
// above them in the part_of tree, sorted for deterministic API calls.
export function selectionRoots(index: GraphIndex, keys: Set<string>): string[] {
  const selectedNotes = new Set<string>();
  for (const key of keys) {
    const ref = parseNodeKey(key);
    if (ref.kind === "note") selectedNotes.add(ref.id);
  }
  if (selectedNotes.size === 0) return [];

  const parents = new Map<string, string[]>();
  for (const edge of index.edges) {
    if (edge.kind !== "part_of") continue;
    if (edge.from.kind !== "note" || edge.to.kind !== "note") continue;
    const list = parents.get(edge.from.id) ?? [];
    list.push(edge.to.id);
    parents.set(edge.from.id, list);
  }

  const roots: string[] = [];
  for (const id of selectedNotes) {
    let hasSelectedAncestor = false;
    const seen = new Set<string>();
    const queue = [...(parents.get(id) ?? [])];
    while (queue.length > 0) {
      const parent = queue.shift()!;
      if (seen.has(parent)) continue;
      seen.add(parent);
      if (selectedNotes.has(parent)) {
        hasSelectedAncestor = true;
        break;
      }
      queue.push(...(parents.get(parent) ?? []));
    }
    if (!hasSelectedAncestor) roots.push(nodeKey({ kind: "note", id }));
  }
  return roots.sort();
}
