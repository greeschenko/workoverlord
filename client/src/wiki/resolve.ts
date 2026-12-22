// Pure client mirror of the server wiki-title resolution rule: whitespace is
// collapsed, exact-case matches win, then case-insensitive matches; multiple
// candidates are ambiguous, deleted notes are ignored.

import type { Note, WikiLinkStatus } from "../api/types";

export interface WikiResolution {
  status: WikiLinkStatus;
  note?: Note;
  matches: Note[];
}

export function normalizeWikiTarget(raw: string): string {
  return raw.trim().replace(/\s+/g, " ");
}

export function resolveWikiTarget(target: string, notes: Iterable<Note>): WikiResolution {
  const normalized = normalizeWikiTarget(target);
  if (!normalized) return { status: "missing", matches: [] };
  const live = [...notes]
    .filter((note) => !note.deleted_at)
    .sort((a, b) => a.id.localeCompare(b.id));
  const folded = normalized.toLowerCase();
  const exact = live.filter((note) => normalizeWikiTarget(note.title) === normalized);
  const candidates =
    exact.length > 0
      ? exact
      : live.filter((note) => normalizeWikiTarget(note.title).toLowerCase() === folded);
  if (candidates.length === 0) return { status: "missing", matches: [] };
  if (candidates.length === 1) return { status: "resolved", note: candidates[0], matches: candidates };
  return { status: "ambiguous", matches: candidates };
}
