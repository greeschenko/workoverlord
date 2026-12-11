// Link helpers for the attachment pickers: what may be reused on a note, and
// which notes already use a file node. Pure functions over the graph index so
// the dialogs stay dumb and the rules are testable.

import type { Attachment, Note } from "../api/types";
import type { GraphIndex } from "./graph";

export interface AttachmentUsage {
  owner?: Note;
  linked: Note[];
}

function byCreatedAt(a: Attachment, b: Attachment): number {
  return a.created_at === b.created_at ? a.id.localeCompare(b.id) : a.created_at.localeCompare(b.created_at);
}

// attachmentsLinkableTo lists stored files that the note does not already own
// or reuse — the candidates for "link existing file".
export function attachmentsLinkableTo(index: GraphIndex, noteID: string): Attachment[] {
  const have = new Set((index.attachmentsByNote.get(noteID) ?? []).map((a) => a.id));
  return [...index.attachments.values()].filter((a) => !have.has(a.id)).sort(byCreatedAt);
}

// notesUsingAttachment splits the notes a file node appears on into its origin
// (owner, whose privacy it inherited) and explicit reuse links.
export function notesUsingAttachment(index: GraphIndex, attachmentID: string): AttachmentUsage {
  const attachment = index.attachments.get(attachmentID);
  const owner = attachment ? index.notes.get(attachment.note_id) : undefined;

  const ids = new Set<string>();
  for (const edge of index.edges) {
    if (edge.kind !== "attached_to") continue;
    if (edge.from.kind !== "attachment" || edge.from.id !== attachmentID) continue;
    if (edge.to.kind !== "note") continue;
    ids.add(edge.to.id);
  }
  const linked = [...ids]
    .filter((id) => id !== attachment?.note_id)
    .map((id) => index.notes.get(id))
    .filter((n): n is Note => !!n)
    .sort((a, b) => a.id.localeCompare(b.id));

  return { owner, linked };
}

// linkableNotesForAttachment lists notes that do not yet own or reuse the file.
// An unknown attachment yields no candidates: offering a link that the server
// would reject (404) is worse than offering nothing.
export function linkableNotesForAttachment(index: GraphIndex, attachmentID: string): Note[] {
  if (!index.attachments.has(attachmentID)) return [];
  const { owner, linked } = notesUsingAttachment(index, attachmentID);
  const have = new Set<string>(linked.map((n) => n.id));
  if (owner) have.add(owner.id);
  return [...index.notes.values()]
    .filter((n) => !have.has(n.id))
    .sort((a, b) => a.title.localeCompare(b.title));
}

// Video/map helpers for rich link cards. Pure URL transformations: the client
// only constructs an embed URL after the user explicitly clicks, so opening a
// note never contacts a third party by itself.

export function youtubeVideoID(rawURL: string): string | null {
  let u: URL;
  try {
    u = new URL(rawURL);
  } catch {
    return null;
  }
  const host = u.hostname.toLowerCase().replace(/^www\./, "");
  if (host === "youtu.be") {
    return u.pathname.split("/").filter(Boolean)[0] ?? null;
  }
  if (!host.endsWith("youtube.com") && !host.endsWith("youtube-nocookie.com")) return null;
  if (u.searchParams.get("v")) return u.searchParams.get("v");
  const match = u.pathname.match(/\/(?:embed|shorts|live)\/([^/?#]+)/);
  return match?.[1] ?? null;
}

export function youtubeEmbedURL(rawURL: string): string | null {
  const id = youtubeVideoID(rawURL);
  return id ? `https://www.youtube-nocookie.com/embed/${encodeURIComponent(id)}` : null;
}

export function osmEmbedURL(geo: { lat: number; lng: number; zoom?: number }): string {
  const span = geo.zoom && geo.zoom > 0 ? Math.min(0.5, 2 ** (16 - geo.zoom) * 0.01) : 0.02;
  const west = Math.max(-180, geo.lng - span);
  const east = Math.min(180, geo.lng + span);
  const south = Math.max(-90, geo.lat - span);
  const north = Math.min(90, geo.lat + span);
  const bbox = [west, south, east, north].join(",");
  return `https://www.openstreetmap.org/export/embed.html?bbox=${bbox}&layer=mapnik&marker=${geo.lat},${geo.lng}`;
}

export function googleMapsURL(geo: { lat: number; lng: number }): string {
  return `https://www.google.com/maps/search/?api=1&query=${geo.lat},${geo.lng}`;
}

export function linkLabel(attachment: Attachment): string {
  return attachment.title?.trim() || attachment.site_name || attachment.url || attachment.filename;
}
