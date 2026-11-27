// Tag vocabulary helpers: the pool of tags already used in the graph and the
// filtered suggestions shown while typing in the tags editor.

import type { GraphIndex } from "./graph";

export function allTags(index: GraphIndex): string[] {
  const set = new Set<string>();
  for (const note of index.notes.values()) {
    for (const tag of note.tags ?? []) set.add(tag);
  }
  return [...set].sort((a, b) => {
    const la = a.toLowerCase();
    const lb = b.toLowerCase();
    if (la !== lb) return la < lb ? -1 : 1;
    // Case-insensitive order, then a locale-independent code-unit tie-break.
    return a < b ? -1 : a > b ? 1 : 0;
  });
}

// suggestTags returns existing tags matching the query that are not already
// selected. An empty query suggests nothing (the editor is for adding).
export function suggestTags(all: string[], selected: string[], query: string): string[] {
  const q = query.trim().toLowerCase();
  if (!q) return [];
  const chosen = new Set(selected);
  return all
    .filter((tag) => !chosen.has(tag) && tag.toLowerCase().includes(q))
    .slice(0, 8);
}
