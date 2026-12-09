// Wire types mirroring the Go API's JSON. Kept hand-written and small: the
// backend is the contract, and these types are the client's view of it.

export type NoteType = "info" | "task" | "goal" | "plan" | "intent";

export interface TaskAttributes {
  status: string;
  importance: number;
  effort_min: number;
  due_at?: string;
  recurrence?: {
    frequency: "daily" | "weekly" | "monthly";
    interval: number;
  };
}

export interface Note {
  id: string;
  type: NoteType;
  title: string;
  body?: string;
  tags?: string[];
  task?: TaskAttributes;
  privacy: string;
  preferred_parent?: string;
  created_at: string;
  updated_at: string;
  deleted_at?: string;
}

export interface Relation {
  from: string;
  to: string;
  kind: string;
}

export interface Attachment {
  id: string;
  note_id: string;
  filename: string;
  mime: string;
  size: number;
  checksum: string;
  storage_key: string;
  privacy: string;
  scrubbed: boolean;
  width: number;
  height: number;
  created_at: string;
  updated_at: string;
  deleted_at?: string;
}

export interface AttachmentLink {
  attachment_id: string;
  note_id: string;
  created_at: string;
}

export type CanvasNodeKind = "note" | "attachment";

export interface CanvasNode {
  kind: CanvasNodeKind;
  id: string;
  x: number;
  y: number;
  pinned: boolean;
  updated_at: string;
}

export interface GraphSnapshot {
  notes: Note[];
  relations: Relation[];
  attachments: Attachment[];
  attachment_links: AttachmentLink[];
  canvas_nodes: CanvasNode[];
  etag: string;
}

/** Payload for a bulk position upsert. */
export interface CanvasNodeInput {
  kind: CanvasNodeKind;
  id: string;
  x: number;
  y: number;
  /** Pinned positions survive arrange; omitted means false. */
  pinned?: boolean;
}
