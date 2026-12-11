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

export type AttachmentKind = "file" | "link" | "drawing";
export type LinkProvider = "youtube" | "maps" | "generic";

export interface GeoPoint {
  lat: number;
  lng: number;
  zoom?: number;
}

export interface Attachment {
  id: string;
  note_id: string;
  kind?: AttachmentKind;
  filename: string;
  mime: string;
  size: number;
  checksum: string;
  storage_key: string;
  privacy: string;
  scrubbed: boolean;
  width: number;
  height: number;
  url?: string;
  provider?: LinkProvider;
  title?: string;
  description?: string;
  site_name?: string;
  preview_key?: string;
  preview_mime?: string;
  geo?: GeoPoint;
  source_key?: string;
  source_mime?: string;
  created_at: string;
  updated_at: string;
  deleted_at?: string;
}

export interface AttachmentLink {
  attachment_id: string;
  note_id: string;
  created_at: string;
}

export interface Score {
  importance: number;
  urgency: number;
  unblocks: number;
  goal_relevance: number;
  effort_fit: number;
  total: number;
}

export interface NowCandidate {
  note: Note;
  score: Score;
  reasons: string[];
}

export interface NowExcluded {
  note: Note;
  reason: string;
}

export interface NowResult {
  candidates: NowCandidate[];
  excluded: NowExcluded[];
  generated_at: string;
}

export interface GoalNextResult {
  goal: Note;
  generated_at: string;
  candidates: NowCandidate[];
  excluded: NowExcluded[];
}

export interface TaskInstance {
  id: string;
  note_id: string;
  due_at: string;
  status: string;
  override: boolean;
  created_at: string;
  updated_at: string;
}

export interface Execution {
  id: string;
  note_id: string;
  status: "open" | "done" | "cancelled" | "deferred";
  effort_min: number;
  started_at: string;
  ended_at?: string;
  created_at: string;
  updated_at: string;
}

export interface AIStatus {
  configured: boolean;
  provider?: string;
  tier?: "local" | "cloud";
}

export interface AIContextNote {
  id: string;
  type: NoteType;
  title: string;
  body?: string;
  tags?: string[];
  privacy: string;
  status?: string;
  due_at?: string;
  effort_min?: number;
}

export interface AIContext {
  tier: "local" | "cloud";
  notes: AIContextNote[];
}

export interface TaskProposal {
  id?: string;
  note_id: string;
  reason?: string;
  status?: string;
  importance?: number;
  effort_min?: number;
  due_at?: string;
  recurrence?: { frequency: string; interval: number };
}

export interface PlanProposal {
  id?: string;
  title: string;
  type?: string;
  task?: TaskAttributes;
  parent_id?: string;
  reason?: string;
}

export interface AIProposeResult {
  tasks: TaskProposal[];
  plans: PlanProposal[];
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

export type ImportMode = "merge" | "overwrite";

/** What changed; the server's conflict report for a portable import. */
export interface ImportResult {
  mode: ImportMode;
  notes_created: number;
  notes_updated: number;
  notes_skipped: number;
  relations_added: number;
  relations_skipped: number;
  attachments_created: number;
  attachments_skipped: number;
  blobs_written: number;
  links_added: number;
  links_skipped: number;
  canvas_updated: number;
  canvas_skipped: number;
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
