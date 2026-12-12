import type { DrawingDocument } from "../drawing/types";
import type {
  AIContext,
  AIProposeResult,
  AIStatus,
  Attachment,
  CanvasNodeInput,
  Execution,
  GoalNextResult,
  GraphSnapshot,
  ImportMode,
  ImportResult,
  NowResult,
  Note,
  PlanProposal,
  TaskAttributes,
  TaskInstance,
  TaskProposal,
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

  aiStatus(): Promise<AIStatus> {
    return request("/ai/status");
  },

  aiContext(tier: "local" | "cloud"): Promise<AIContext> {
    return request(`/ai/context?tier=${encodeURIComponent(tier)}`);
  },

  aiProposals(goal: string): Promise<AIProposeResult> {
    return request("/ai/proposals", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ goal }),
    }).then((body) => (body as { proposals: AIProposeResult }).proposals);
  },

  applyTaskProposal(proposal: TaskProposal): Promise<Note> {
    return request("/ai/proposals/apply", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ kind: "task", ...proposal }),
    }).then((body) => (body as { note: Note }).note);
  },

  applyPlanProposal(proposal: PlanProposal): Promise<Note> {
    return request("/ai/proposals/apply", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ kind: "plan", ...proposal }),
    }).then((body) => (body as { note: Note }).note);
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
