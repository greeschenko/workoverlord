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

export type CanvasNodeKind = "note" | "attachment";

export interface CanvasNode {
  kind: CanvasNodeKind;
  id: string;
  x: number;
  y: number;
  pinned: boolean;
  updated_at: string;
}

export type WikiLinkStatus = "resolved" | "missing" | "ambiguous";

export interface WikiLink {
  from_id: string;
  target: string;
  label: string;
  to_id?: string;
  status: WikiLinkStatus;
}

export interface GraphSnapshot {
  notes: Note[];
  relations: Relation[];
  attachments: Attachment[];
  attachment_links: AttachmentLink[];
  canvas_nodes: CanvasNode[];
  wiki_links: WikiLink[];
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

export interface ChatStatus {
  available: boolean;
  reason?: string;
  workspace?: string;
  session_id?: string;
}

export interface ChatModelRef {
  id: string;
  provider_id: string;
  variant?: string;
}

export interface ChatModel {
  id: string;
  provider_id: string;
  model_id: string;
  name: string;
  variants?: string[];
}

export interface ChatSession {
  id: string;
  title?: string;
  agent?: string;
  model?: ChatModelRef;
  created_at?: number;
  updated_at?: number;
}

export interface ChatTool {
  id: string;
  name: string;
  status: string;
}

export interface ChatMessage {
  id: string;
  role: "user" | "assistant";
  text: string;
  tools?: ChatTool[];
  created_at?: number;
}

export interface ChatPermission {
  id: string;
  action: string;
  message?: string;
  resources?: string[];
}

export interface ChatBootstrap {
  status: ChatStatus;
  session?: ChatSession;
  sessions?: ChatSession[];
  models: ChatModel[];
  model?: ChatModelRef;
  messages: ChatMessage[];
}

export interface ChatMapPoint {
  x: number;
  y: number;
}

export interface ChatContext {
  map_point?: ChatMapPoint;
  note_ids?: string[];
}

export interface ChatEvent {
  type: "delta" | "tool" | "permission" | "done" | "error";
  text?: string;
  tool?: ChatTool;
  permission?: ChatPermission;
  error?: string;
}

export interface TrashAttachment extends Attachment {
  owner_title?: string;
  owner_deleted: boolean;
}

export interface TrashView {
  notes: Note[];
  attachments: TrashAttachment[];
}

export interface BackupStatus {
  enabled: boolean;
  directory: string;
  interval_hours: number;
  keep: number;
  last_backup_at?: string;
  last_backup_file?: string;
  last_backup_size?: number;
  next_backup_at?: string;
  last_error?: string;
}

export interface GCReport {
  purged_attachments: number;
  deleted_blobs: number;
  freed_bytes: number;
}

export interface BackupFileInfo {
  path?: string;
  name: string;
  size: number;
  created_at: string;
}

export interface BackupVerification {
  valid: boolean;
  name: string;
  size: number;
  blob_count: number;
  checked_blobs: number;
  errors: string[];
}

export interface Reminder {
  key: string;
  note_id: string;
  title: string;
  status: string;
  due_at: string;
  overdue: boolean;
  minutes_until_due: number;
  importance: number;
  tags?: string[];
  blocked?: boolean;
}

export interface RemindersResponse {
  generated_at: string;
  within_minutes: number;
  reminders: Reminder[];
}
