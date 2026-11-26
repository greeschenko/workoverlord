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
