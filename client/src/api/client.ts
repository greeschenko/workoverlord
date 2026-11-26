import type { CanvasNodeInput, GraphSnapshot } from "./types";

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
};
