import { expect, type APIRequestContext, type Page } from "@playwright/test";
import type { Attachment, GraphSnapshot, Note, TaskAttributes } from "../src/api/types";

export interface Vec {
  x: number;
  y: number;
}

export interface NewNoteInput {
  title: string;
  type?: string;
  body?: string;
  tags?: string[];
  privacy?: string;
  task?: TaskAttributes;
}

export interface FileInput {
  name: string;
  mime: string;
  buffer: Buffer;
}

// A per-file prefix keeps acceptance runs independent: every note this file
// creates starts with it, and afterAll deletes exactly those notes.
export function runPrefix(label: string): string {
  const stamp = Date.now().toString(36);
  const rand = Math.random().toString(36).slice(2, 6);
  return `${label}-${stamp}${rand}`;
}

// 1×1 PNG. Real image bytes so scrubbing/dimension probing and preview work.
export const PNG_1PX = Buffer.from(
  "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==",
  "base64",
);

export function textFile(name = "notes.txt", content = "acceptance file body"): FileInput {
  return { name, mime: "text/plain", buffer: Buffer.from(content) };
}

export function videoFile(name = "clip.mp4"): FileInput {
  // The client only switches on the MIME for the video element; the server
  // stores bytes verbatim (video scrubbing is pass-through by design).
  return {
    name,
    mime: "video/mp4",
    buffer: Buffer.from([0x00, 0x00, 0x00, 0x18, 0x66, 0x74, 0x79, 0x70, 0x69, 0x73, 0x6f, 0x6d]),
  };
}

export async function createNote(
  api: APIRequestContext,
  input: NewNoteInput,
): Promise<Note> {
  const res = await api.post("/api/v1/notes", {
    data: {
      type: input.type ?? "info",
      title: input.title,
      body: input.body ?? "",
      tags: input.tags ?? [],
      ...(input.privacy ? { privacy: input.privacy } : {}),
      ...(input.task ? { task: input.task } : {}),
    },
  });
  expect(res.status(), await res.text()).toBe(201);
  return (await res.json()) as Note;
}

export async function addRelation(
  api: APIRequestContext,
  from: string,
  to: string,
  kind: string,
): Promise<void> {
  const res = await api.put("/api/v1/relations", { data: { from, to, kind } });
  expect(res.status(), await res.text()).toBe(204);
}

export async function setPositions(
  api: APIRequestContext,
  nodes: { id: string; x: number; y: number; kind?: "note" | "attachment"; pinned?: boolean }[],
): Promise<void> {
  const res = await api.put("/api/v1/canvas/nodes", {
    data: {
      nodes: nodes.map((n) => ({
        kind: n.kind ?? "note",
        id: n.id,
        x: n.x,
        y: n.y,
        pinned: n.pinned ?? false,
      })),
    },
  });
  expect(res.status(), await res.text()).toBe(204);
}

export async function graph(
  api: APIRequestContext,
  includeDeleted = false,
): Promise<GraphSnapshot> {
  const res = await api.get(`/api/v1/graph?include_deleted=${includeDeleted}`);
  expect(res.status(), await res.text()).toBe(200);
  return (await res.json()) as GraphSnapshot;
}

export async function findNote(
  api: APIRequestContext,
  title: string,
): Promise<Note | undefined> {
  const snap = await graph(api);
  return snap.notes.find((n) => n.title === title);
}

export async function expectNote(api: APIRequestContext, title: string): Promise<Note> {
  await expect
    .poll(async () => (await findNote(api, title))?.id ?? null, {
      message: `note ${JSON.stringify(title)} should exist`,
    })
    .not.toBeNull();
  return (await findNote(api, title))!;
}

export async function expectNoNote(api: APIRequestContext, title: string): Promise<void> {
  await expect
    .poll(async () => (await findNote(api, title)) ?? null, {
      message: `note ${JSON.stringify(title)} should be absent`,
    })
    .toBeNull();
}

export async function uploadFile(
  api: APIRequestContext,
  noteID: string,
  file: FileInput,
): Promise<Attachment> {
  const res = await api.post(`/api/v1/notes/${noteID}/attachments`, {
    multipart: {
      file: { name: file.name, mimeType: file.mime, buffer: file.buffer },
    },
  });
  expect(res.status(), await res.text()).toBe(201);
  return (await res.json()) as Attachment;
}

export async function notePositions(
  api: APIRequestContext,
): Promise<Map<string, Vec>> {
  const snap = await graph(api);
  return new Map(
    snap.canvas_nodes.map((n) => [`${n.kind}:${n.id}`, { x: n.x, y: n.y }] as const),
  );
}

export async function positionOf(
  api: APIRequestContext,
  id: string,
  kind: "note" | "attachment" = "note",
): Promise<Vec> {
  const map = await notePositions(api);
  const pos = map.get(`${kind}:${id}`);
  expect(pos, `stored position for ${kind}:${id}`).toBeTruthy();
  return pos!;
}

export async function expectPosition(
  api: APIRequestContext,
  id: string,
  expected: Vec,
  tolerance = 1.5,
): Promise<void> {
  await expect
    .poll(
      async () => {
        const map = await notePositions(api);
        const pos = map.get(`note:${id}`);
        return pos ? Math.hypot(pos.x - expected.x, pos.y - expected.y) : Infinity;
      },
      { message: `position of ${id} should be near ${JSON.stringify(expected)}` },
    )
    .toBeLessThan(tolerance);
}

// Deletes every note (and attachment owned by it) whose title starts with the
// spec prefix, including soft-deleted rows. Runs in afterAll so one spec's
// canvas can never overlap the next spec's nodes.
export async function cleanupPrefix(api: APIRequestContext, prefix: string): Promise<void> {
  await cleanupWhere(api, (title) => title.startsWith(prefix));
}

// cleanupContaining removes notes whose generated titles include a run marker
// (e.g. AI "Follow-up: <prefix>…" proposals) together with their attachments.
export async function cleanupContaining(
  api: APIRequestContext,
  fragment: string,
): Promise<void> {
  await cleanupWhere(api, (title) => title.includes(fragment));
}

async function cleanupWhere(
  api: APIRequestContext,
  match: (title: string) => boolean,
): Promise<void> {
  const snap = await graph(api, true);
  const ids = new Set(snap.notes.filter((n) => match(n.title)).map((n) => n.id));
  for (const attachment of snap.attachments) {
    if (ids.has(attachment.note_id)) {
      await api.delete(`/api/v1/attachments/${attachment.id}`);
    }
  }
  for (const id of ids) {
    await api.delete(`/api/v1/notes/${id}`);
  }
}

// ---------------------------------------------------------------------------
// UI helpers
// ---------------------------------------------------------------------------

export interface Camera {
  x: number;
  y: number;
  zoom: number;
}

export async function camera(page: Page): Promise<Camera> {
  const map = page.getByTestId("map");
  return {
    x: Number(await map.getAttribute("data-camera-x")),
    y: Number(await map.getAttribute("data-camera-y")),
    zoom: Number(await map.getAttribute("data-zoom")),
  };
}

export async function waitReady(page: Page): Promise<void> {
  await expect(page.getByTestId("map")).toBeVisible();
  await expect(page.getByTestId("status-mode")).toHaveText("NORMAL");
  // The canvas centres the world origin once it knows its size. Waiting for a
  // nonzero camera x means stored positions are rendered in their final place.
  await expect.poll(async () => (await camera(page)).x).toBeGreaterThan(0);
}

export async function openApp(page: Page, path = "/"): Promise<void> {
  await page.goto(path);
  await waitReady(page);
}

export async function reloadApp(page: Page): Promise<void> {
  await page.reload();
  await waitReady(page);
}

export async function worldPoint(page: Page, pos: Vec): Promise<Vec> {
  const box = await page.getByTestId("map").boundingBox();
  expect(box, "canvas bounding box").toBeTruthy();
  const cam = await camera(page);
  return {
    x: box!.x + pos.x * cam.zoom + cam.x,
    y: box!.y + pos.y * cam.zoom + cam.y,
  };
}

export async function clickWorld(page: Page, pos: Vec): Promise<void> {
  const p = await worldPoint(page, pos);
  await page.mouse.click(p.x, p.y);
}

export async function doubleClickWorld(page: Page, pos: Vec): Promise<void> {
  const p = await worldPoint(page, pos);
  await page.mouse.dblclick(p.x, p.y);
}

export async function dragWorld(page: Page, from: Vec, to: Vec, steps = 8): Promise<void> {
  const a = await worldPoint(page, from);
  const b = await worldPoint(page, to);
  await page.mouse.move(a.x, a.y);
  await page.mouse.down();
  await page.mouse.move(b.x, b.y, { steps });
  await page.mouse.up();
}

export async function expectTitle(page: Page, title: string): Promise<void> {
  await expect(page.getByTestId("status-title")).toHaveText(title);
}

export async function expectCamera(
  page: Page,
  expected: Partial<Camera>,
  tolerance = 1.5,
): Promise<void> {
  await expect
    .poll(async () => {
      const cam = await camera(page);
      for (const key of ["x", "y", "zoom"] as const) {
        const want = expected[key];
        if (want !== undefined && Math.abs(cam[key] - want) > tolerance) {
          return `${key}=${cam[key]} (want ${want})`;
        }
      }
      return "ok";
    })
    .toBe("ok");
}

// Opens "/" and picks the item whose text contains `query`. Search confirm
// selects the node, opens the detail panel and centres the camera.
export async function selectBySearch(page: Page, query: string): Promise<void> {
  await page.keyboard.press("/");
  const input = page.getByTestId("picker-input");
  await expect(input).toBeVisible();
  await input.fill(query);
  const item = page.getByTestId("picker-item").filter({ hasText: query }).first();
  await expect(item).toBeVisible();
  await item.click();
  await expect(page.getByTestId("node-panel")).toBeVisible();
}

export async function pick(page: Page, text: string): Promise<void> {
  const item = page.getByTestId("picker-item").filter({ hasText: text }).first();
  await expect(item).toBeVisible();
  await item.click();
}

export async function openPalette(page: Page, query?: string): Promise<void> {
  await page.keyboard.press(":");
  const input = page.getByTestId("picker-input");
  await expect(input).toBeVisible();
  if (query) await input.fill(query);
}

export async function openSearch(page: Page, query?: string): Promise<void> {
  await page.keyboard.press("/");
  const input = page.getByTestId("picker-input");
  await expect(input).toBeVisible();
  if (query) await input.fill(query);
}

export async function openPanel(page: Page): Promise<void> {
  const panel = page.getByTestId("node-panel");
  if ((await panel.count()) === 0) await page.keyboard.press("Space");
  await expect(panel).toBeVisible();
}

export async function closePanel(page: Page): Promise<void> {
  const panel = page.getByTestId("node-panel");
  if ((await panel.count()) > 0) {
    await page.keyboard.press("Escape");
    await expect(panel).toHaveCount(0);
  }
}

export async function panelText(page: Page): Promise<string> {
  return page.getByTestId("node-panel").innerText();
}

export function canvasPut(page: Page) {
  return page.waitForRequest(
    (r) => r.url().includes("/api/v1/canvas/nodes") && r.method() === "PUT",
  );
}
