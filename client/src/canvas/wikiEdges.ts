// Derived canvas edges for resolved wiki links. They never enter the stored
// relation graph (graph.edge semantics, detail RELATIONS and arrange stay
// untouched); the map just draws a subtle arrow between notes when one body
// mentions another via [[Title]].

import type { CanvasEdge, GraphIndex } from "../model/graph";

export const WIKI_EDGE_KIND = "wiki_link";

function pairKey(a: string, b: string): string {
  return a < b ? `${a}\u0000${b}` : `${b}\u0000${a}`;
}

export function wikiCanvasEdges(index: GraphIndex): CanvasEdge[] {
  const related = new Set<string>();
  for (const edge of index.edges) {
    if (edge.from.kind !== "note" || edge.to.kind !== "note") continue;
    related.add(pairKey(edge.from.id, edge.to.id));
  }
  const seen = new Set<string>();
  const out: CanvasEdge[] = [];
  for (const link of index.wikiLinks) {
    if (link.status !== "resolved" || !link.to_id) continue;
    const fromID = link.from_id;
    const toID = link.to_id;
    if (fromID === toID) continue;
    if (!index.notes.has(fromID) || !index.notes.has(toID)) continue;
    if (related.has(pairKey(fromID, toID))) continue;
    const direction = `${fromID}\u0000${toID}`;
    if (seen.has(direction)) continue;
    seen.add(direction);
    out.push({
      from: { kind: "note", id: fromID },
      to: { kind: "note", id: toID },
      kind: WIKI_EDGE_KIND,
    });
  }
  out.sort((a, b) => {
    const fromCmp = a.from.id.localeCompare(b.from.id);
    return fromCmp !== 0 ? fromCmp : a.to.id.localeCompare(b.to.id);
  });
  return out;
}
