// Pure helpers shared by the CodeMirror wiki-link autocomplete and tests.

export interface WikiCompletionContext {
  /** Document position right after the opening [[. */
  from: number;
  query: string;
  closedAfter: boolean;
}

export function wikiCompletionContext(text: string, pos: number): WikiCompletionContext | null {
  const lineStart = text.lastIndexOf("\n", Math.max(0, pos - 1)) + 1;
  const lineEndIdx = text.indexOf("\n", pos);
  const lineEnd = lineEndIdx === -1 ? text.length : lineEndIdx;
  const before = text.slice(lineStart, pos);
  const open = before.lastIndexOf("[[");
  if (open < 0) return null;
  const tail = before.slice(open + 2);
  if (tail.includes("]]") || tail.includes("|") || tail.includes("[")) return null;
  const line = text.slice(lineStart, lineEnd);
  if (line.trimStart().startsWith("```")) return null;
  const backticks = (line.slice(0, open).match(/`/g) ?? []).length;
  if (backticks % 2 === 1) return null;
  return {
    from: lineStart + open + 2,
    query: tail,
    closedAfter: text.slice(pos, lineEnd).includes("]]"),
  };
}

export function filterWikiTitles(titles: string[], query: string): string[] {
  const q = query.trim().toLowerCase();
  const seen = new Set<string>();
  const unique: string[] = [];
  for (const title of titles) {
    const trimmed = title.trim();
    if (!trimmed || seen.has(trimmed)) continue;
    seen.add(trimmed);
    unique.push(trimmed);
  }
  const matches = q
    ? unique.filter((title) => title.toLowerCase().includes(q))
    : unique.slice();
  const rank = (title: string): number => (q && title.toLowerCase().startsWith(q) ? 0 : 1);
  return matches.sort((a, b) => {
    const ra = rank(a);
    const rb = rank(b);
    if (ra !== rb) return ra - rb;
    const byLower = a.toLowerCase().localeCompare(b.toLowerCase());
    return byLower !== 0 ? byLower : a.localeCompare(b);
  });
}
