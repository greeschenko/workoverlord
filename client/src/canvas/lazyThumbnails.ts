// Pure selection of thumbnails that need loading for the current camera.
// The canvas only decodes attachments near the viewport; far-away cards wait
// until they scroll into view so huge maps do not fetch everything at once.

import type { Attachment } from "../api/types";
import type { GraphIndex } from "../model/graph";
import { nodeKey } from "../model/graph";
import type { Vec } from "./viewport";
import type { WorldBounds } from "./renderer";

export interface ThumbnailRequest {
  id: string;
  storageKey: string;
  url: string;
  kind: "link" | "image";
}

export function thumbnailRequestsInBounds(
  index: GraphIndex,
  positions: Map<string, Vec>,
  bounds: WorldBounds,
  fileW: number,
  fileH: number,
  previewURL: (attachmentID: string) => string,
  attachmentURL: (attachmentID: string) => string,
): ThumbnailRequest[] {
  const out: ThumbnailRequest[] = [];
  for (const ref of index.nodes) {
    if (ref.kind !== "attachment") continue;
    const a: Attachment | undefined = index.attachments.get(ref.id);
    if (!a) continue;
    const storageKey = a.kind === "link" ? a.preview_key : a.storage_key;
    if (!storageKey) continue;
    if (a.kind !== "link" && !a.mime.startsWith("image/")) continue;
    const pos = positions.get(nodeKey(ref));
    if (!pos) continue;
    const left = pos.x - fileW / 2;
    const top = pos.y - fileH / 2;
    const near =
      left < bounds.x + bounds.w &&
      left + fileW > bounds.x &&
      top < bounds.y + bounds.h &&
      top + fileH > bounds.y;
    if (!near) continue;
    out.push({
      id: a.id,
      storageKey,
      url: a.kind === "link" ? previewURL(a.id) : attachmentURL(a.id),
      kind: a.kind === "link" ? "link" : "image",
    });
  }
  return out;
}
