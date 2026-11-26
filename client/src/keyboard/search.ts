// Client-side search over the loaded snapshot: the map's "/" is recall over
// node titles, tags and filenames. The server's full-text search remains
// available for content; this one is instant and needs no round trip.

import { nodeKey, type GraphIndex } from "../model/graph";

export interface SearchableNode {
  key: string;
  title: string;
  tags?: string[];
}

export function filterNodes(nodes: SearchableNode[], query: string): string[] {
  const q = query.trim().toLowerCase();
  if (!q) return [];
  return nodes
    .filter(
      (n) =>
        n.title.toLowerCase().includes(q) ||
        (n.tags ?? []).some((tag) => tag.toLowerCase().includes(q)),
    )
    .sort((a, b) => a.title.localeCompare(b.title) || a.key.localeCompare(b.key))
    .map((n) => n.key);
}

// cycleMatch moves through results with wraparound; an empty set is null.
export function cycleMatch(matches: string[], current: string | null, delta: number): string | null {
  const n = matches.length;
  if (n === 0) return null;
  const index = current ? matches.indexOf(current) : -1;
  if (index < 0) return delta > 0 ? matches[0] : matches[n - 1];
  return matches[(((index + delta) % n) + n) % n];
}

export function searchableNodes(index: GraphIndex): SearchableNode[] {
  const out: SearchableNode[] = [];
  for (const note of index.notes.values()) {
    out.push({ key: nodeKey({ kind: "note", id: note.id }), title: note.title, tags: note.tags });
  }
  for (const attachment of index.attachments.values()) {
    out.push({ key: nodeKey({ kind: "attachment", id: attachment.id }), title: attachment.filename });
  }
  return out;
}
