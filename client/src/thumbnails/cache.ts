// Client-side thumbnail cache: decode once, downscale, keep in memory for the
// session and in IndexedDB across sessions, keyed by the content address.
// Thumbnails are never stored on the server (Stage 10 decision) — the API
// still serves full content, which the client shrinks locally.

import { get, set } from "idb-keyval";

const THUMB_SIZE = 192;
const PREFIX = "workoverlord-thumb-v1:";

const memory = new Map<string, HTMLCanvasElement>();
const pending = new Map<string, Promise<HTMLCanvasElement | null>>();
const failed = new Set<string>();

export function cachedThumbnail(storageKey: string): HTMLCanvasElement | undefined {
  return memory.get(storageKey);
}

export function loadThumbnail(storageKey: string, url: string): Promise<HTMLCanvasElement | null> {
  const cached = memory.get(storageKey);
  if (cached) return Promise.resolve(cached);
  if (failed.has(storageKey)) return Promise.resolve(null);
  const inFlight = pending.get(storageKey);
  if (inFlight) return inFlight;

  const job = (async () => {
    try {
      let blob = await get<Blob>(PREFIX + storageKey).catch(() => undefined);
      if (!blob) {
        const res = await fetch(url);
        if (!res.ok) throw new Error(`HTTP ${res.status}`);
        blob = await res.blob();
        await set(PREFIX + storageKey, blob).catch(() => undefined);
      }
      const canvas = await downscale(blob);
      if (canvas) memory.set(storageKey, canvas);
      return canvas;
    } catch {
      failed.add(storageKey);
      return null;
    } finally {
      pending.delete(storageKey);
    }
  })();
  pending.set(storageKey, job);
  return job;
}

async function downscale(blob: Blob): Promise<HTMLCanvasElement | null> {
  const bitmap = await createImageBitmap(blob).catch(() => null);
  if (!bitmap) return null;
  const scale = Math.min(1, THUMB_SIZE / Math.max(bitmap.width, bitmap.height));
  const canvas = document.createElement("canvas");
  canvas.width = Math.max(1, Math.round(bitmap.width * scale));
  canvas.height = Math.max(1, Math.round(bitmap.height * scale));
  const ctx = canvas.getContext("2d");
  if (!ctx) {
    bitmap.close();
    return null;
  }
  ctx.drawImage(bitmap, 0, 0, canvas.width, canvas.height);
  bitmap.close();
  return canvas;
}
