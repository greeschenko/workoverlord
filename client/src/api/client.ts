import type { DrawingDocument } from "../drawing/types";
import type {
  Attachment,
  ChatBootstrap,
  ChatSession,
  ChatContext,
  ChatEvent,
  ChatModelRef,
  CanvasNodeInput,
  Execution,
  GoalNextResult,
  GraphSnapshot,
  ImportMode,
  ImportResult,
  NowResult,
  Note,
  TaskAttributes,
  TaskInstance,
  TrashView,
  BackupStatus,
  RemindersResponse,
  BackupFileInfo,
  BackupVerification,
  GCReport,
} from "./types";

const BASE = "/api/v1";

export class ApiError extends Error {
  readonly status: number;
  readonly code: string;

  constructor(status: number, code: string, message: string) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
  }
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(BASE + path, init);
  if (!res.ok) {
    let code = "http_error";
    let message = `HTTP ${res.status}`;
    try {
      const body = (await res.json()) as { error?: { code?: string; message?: string } };
      if (body.error?.code) code = body.error.code;
      if (body.error?.message) message = body.error.message;
    } catch {
      // Non-JSON error body: keep the status line.
    }
    throw new ApiError(res.status, code, message);
  }
  if (res.status === 204) return undefined as T;
  return (await res.json()) as T;
}

export const api = {
  snapshot(includeDeleted = false): Promise<GraphSnapshot> {
    return request(`/graph?include_deleted=${includeDeleted}`);
  },

  trash(): Promise<TrashView> {
    return request("/trash");
  },

  backupStatus(): Promise<BackupStatus> {
    return request("/admin/backup/status");
  },

  reminders(): Promise<RemindersResponse> {
    return request("/reminders");
  },

  listBackups(): Promise<BackupFileInfo[]> {
    return request("/admin/backups").then(
      (body) => (body as { backups: BackupFileInfo[] }).backups,
    );
  },

  createBackupNow(): Promise<BackupFileInfo> {
    return request("/admin/backups", { method: "POST" });
  },

  verifyBackup(name: string): Promise<BackupVerification> {
    return request(`/admin/backups/${encodeURIComponent(name)}/verify`, { method: "POST" });
  },

  deleteBackup(name: string): Promise<void> {
    return request(`/admin/backups/${encodeURIComponent(name)}`, { method: "DELETE" });
  },

  backupDownloadURL(name: string): string {
    return `${BASE}/admin/backups/${encodeURIComponent(name)}`;
  },

  runGC(): Promise<GCReport> {
    return request("/admin/gc", { method: "POST" });
  },

  exportURL(format: "json" | "markdown"): string {
    return `${BASE}/admin/export?format=${format}`;
  },

  importArchive(file: File, mode: ImportMode): Promise<ImportResult> {
    return request(`/admin/import?mode=${mode}`, { method: "POST", body: file });
  },

  putCanvasNodes(nodes: CanvasNodeInput[]): Promise<void> {
    return request("/canvas/nodes", {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ nodes }),
    });
  },

  attachmentURL(id: string): string {
    return `${BASE}/attachments/${id}/content`;
  },

  deleteAttachment(id: string): Promise<void> {
    return request(`/attachments/${encodeURIComponent(id)}`, { method: "DELETE" });
  },

  restoreAttachment(id: string): Promise<Attachment> {
    return request(`/attachments/${encodeURIComponent(id)}/restore`, { method: "POST" });
  },

  previewURL(id: string): string {
    return `${BASE}/attachments/${id}/preview`;
  },

  createLink(noteID: string, url: string, title?: string): Promise<Attachment> {
    return request(`/notes/${encodeURIComponent(noteID)}/links`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ url, ...(title ? { title } : {}) }),
    });
  },

  refreshLink(id: string): Promise<Attachment> {
    return request(`/attachments/${encodeURIComponent(id)}/refresh`, { method: "POST" });
  },

  createDrawing(noteID: string, image: Blob, source: DrawingDocument): Promise<Attachment> {
    const form = new FormData();
    form.append("image", image, "drawing.png");
    form.append("source", JSON.stringify(source));
    return request(`/notes/${encodeURIComponent(noteID)}/drawings`, {
      method: "POST",
      body: form,
    });
  },

  updateDrawing(id: string, image: Blob, source: DrawingDocument): Promise<Attachment> {
    const form = new FormData();
    form.append("image", image, "drawing.png");
    form.append("source", JSON.stringify(source));
    return request(`/attachments/${encodeURIComponent(id)}/drawing`, {
      method: "PUT",
      body: form,
    });
  },

  drawingSource(id: string): Promise<DrawingDocument> {
    return request(`/attachments/${encodeURIComponent(id)}/source`);
  },

  uploadAttachment(noteID: string, file: File): Promise<Attachment> {
    const form = new FormData();
    form.append("file", file, file.name);
    // No Content-Type header: the browser sets the multipart boundary.
    return request(`/notes/${encodeURIComponent(noteID)}/attachments`, {
      method: "POST",
      body: form,
    });
  },

  linkAttachment(attachmentID: string, noteID: string): Promise<void> {
    return request(`/attachments/${encodeURIComponent(attachmentID)}/links`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ note_id: noteID }),
    });
  },

  unlinkAttachment(attachmentID: string, noteID: string): Promise<void> {
    return request(
      `/attachments/${encodeURIComponent(attachmentID)}/links/${encodeURIComponent(noteID)}`,
      { method: "DELETE" },
    );
  },

  createNote(input: { type: string; title: string }): Promise<Note> {
    return request("/notes", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(input),
    });
  },

  updateNote(
    id: string,
    patch: { title?: string; body?: string; tags?: string[]; privacy?: string },
  ): Promise<Note> {
    return request(`/notes/${encodeURIComponent(id)}`, {
      method: "PATCH",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(patch),
    });
  },

  deleteNote(id: string): Promise<void> {
    return request(`/notes/${encodeURIComponent(id)}`, { method: "DELETE" });
  },

  restoreNote(id: string): Promise<Note> {
    return request(`/notes/${encodeURIComponent(id)}/restore`, { method: "POST" });
  },

  convertType(id: string, type: string): Promise<Note> {
    return request(`/notes/${encodeURIComponent(id)}/type`, {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ type }),
    });
  },

  replaceTask(id: string, task: TaskAttributes): Promise<Note> {
    return request(`/notes/${encodeURIComponent(id)}/task`, {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(task),
    });
  },

  demoteNote(id: string): Promise<Note> {
    return request(`/notes/${encodeURIComponent(id)}/demote`, { method: "POST" });
  },

  now(params: { limit?: number; tags?: string[]; availableMinutes?: number } = {}): Promise<NowResult> {
    const query = new URLSearchParams();
    if (params.limit !== undefined) query.set("limit", String(params.limit));
    if (params.tags && params.tags.length > 0) query.set("tags", params.tags.join(","));
    if (params.availableMinutes !== undefined) {
      query.set("available_minutes", String(params.availableMinutes));
    }
    const qs = query.toString();
    return request(`/now${qs ? `?${qs}` : ""}`);
  },

  goalNext(id: string, limit?: number): Promise<GoalNextResult> {
    const qs = limit !== undefined ? `?limit=${limit}` : "";
    return request(`/goals/${encodeURIComponent(id)}/next${qs}`);
  },

  listInstances(noteID: string): Promise<TaskInstance[]> {
    return request(`/notes/${encodeURIComponent(noteID)}/instances`).then(
      (body) => (body as { instances: TaskInstance[] }).instances,
    );
  },

  materializeInstances(noteID: string, horizon?: string): Promise<TaskInstance[]> {
    const qs = horizon ? `?horizon=${encodeURIComponent(horizon)}` : "";
    return request(`/notes/${encodeURIComponent(noteID)}/instances/materialize${qs}`, {
      method: "POST",
    }).then((body) => (body as { instances: TaskInstance[] }).instances);
  },

  completeInstance(id: string): Promise<TaskInstance> {
    return request(`/instances/${encodeURIComponent(id)}/complete`, { method: "POST" });
  },

  cancelInstance(id: string): Promise<TaskInstance> {
    return request(`/instances/${encodeURIComponent(id)}/cancel`, { method: "POST" });
  },

  listExecutions(noteID: string): Promise<Execution[]> {
    return request(`/notes/${encodeURIComponent(noteID)}/executions`).then(
      (body) => (body as { executions: Execution[] }).executions,
    );
  },

  startExecution(noteID: string): Promise<Execution> {
    return request(`/notes/${encodeURIComponent(noteID)}/executions`, { method: "POST" });
  },

  endExecution(
    noteID: string,
    status: "done" | "cancelled" | "deferred",
    effortMin: number,
  ): Promise<Execution> {
    return request(`/notes/${encodeURIComponent(noteID)}/executions/end`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ status, effort_min: effortMin }),
    });
  },

  reopenExecution(id: string): Promise<Execution> {
    return request(`/executions/${encodeURIComponent(id)}/reopen`, { method: "POST" });
  },

  chatStatus(): Promise<{ available: boolean; reason?: string; workspace?: string; session_id?: string }> {
    return request("/chat/status");
  },

  chatBootstrap(): Promise<ChatBootstrap> {
    return request("/chat/bootstrap");
  },

  chatNewSession(title?: string): Promise<ChatSession> {
    const body = title ? JSON.stringify({ title }) : "{}";
    return request("/chat/sessions", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body,
    }).then((res) => (res as { session: ChatSession }).session);
  },

  chatSelectSession(id: string): Promise<ChatSession> {
    return request(`/chat/sessions/${encodeURIComponent(id)}/select`, { method: "POST" }).then(
      (res) => (res as { session: ChatSession }).session,
    );
  },

  chatSetModel(model: ChatModelRef): Promise<{ model: ChatModelRef }> {
    return request("/chat/model", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(model),
    });
  },

  chatStop(): Promise<void> {
    return request("/chat/stop", { method: "POST" });
  },

  chatReplyPermission(requestID: string, decision: "once" | "always" | "reject"): Promise<void> {
    return request(`/chat/permissions/${encodeURIComponent(requestID)}`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ decision }),
    });
  },

  async chatStream(
    text: string,
    context: ChatContext,
    onEvent: (event: ChatEvent) => void,
    signal?: AbortSignal,
  ): Promise<void> {
    const hasContext =
      context.map_point !== undefined || (context.note_ids !== undefined && context.note_ids.length > 0);
    const res = await fetch(`${BASE}/chat/messages`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(hasContext ? { text, context } : { text }),
      signal,
    });
    if (!res.ok) {
      let code = "http_error";
      let message = `HTTP ${res.status}`;
      try {
        const body = (await res.json()) as { error?: { code?: string; message?: string } };
        if (body.error?.code) code = body.error.code;
        if (body.error?.message) message = body.error.message;
      } catch {
        // Non-JSON error body: keep the status line.
      }
      throw new ApiError(res.status, code, message);
    }
    if (!res.body) return;
    const reader = res.body.getReader();
    const decoder = new TextDecoder();
    let buffer = "";
    const dispatch = (block: string) => {
      let eventName = "message";
      const dataLines: string[] = [];
      for (const line of block.split(/\r?\n/)) {
        if (line.startsWith("event:")) eventName = line.slice(6).trim();
        else if (line.startsWith("data:")) dataLines.push(line.slice(5).trimStart());
      }
      if (dataLines.length === 0) return;
      let parsed: unknown;
      try {
        parsed = JSON.parse(dataLines.join("\n"));
      } catch {
        return;
      }
      if (parsed && typeof parsed === "object") {
        const ev = parsed as ChatEvent;
        onEvent({ ...ev, type: (ev.type || eventName) as ChatEvent["type"] });
      }
    };
    while (true) {
      const { done, value } = await reader.read();
      if (done) break;
      buffer += decoder.decode(value, { stream: true });
      let idx = buffer.indexOf("\n\n");
      while (idx >= 0) {
        const block = buffer.slice(0, idx);
        buffer = buffer.slice(idx + 2);
        dispatch(block);
        idx = buffer.indexOf("\n\n");
      }
    }
    buffer += decoder.decode();
    if (buffer.trim()) dispatch(buffer);
  },

  addRelation(from: string, to: string, kind: string): Promise<void> {
    return request("/relations", {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ from, to, kind }),
    });
  },

  removeRelation(from: string, to: string, kind: string): Promise<void> {
    const query = new URLSearchParams({ from, to, kind }).toString();
    return request(`/relations?${query}`, { method: "DELETE" });
  },
};
