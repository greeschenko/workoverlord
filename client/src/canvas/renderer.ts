// Canvas 2D renderer. The whole graph is drawn imperatively — React never
// reconciles individual nodes. Positions are node centres in world space;
// the caller owns pan/zoom and hit-testing (using the rectangles returned by
// drawGraph).

import type { Attachment, Note } from "../api/types";
import { nodeKey, type CanvasEdge, type NodeRef } from "../model/graph";
import { layoutMarkdown, type MdLayout } from "../markdown/layout";
import { parseMarkdown } from "../markdown/markdown";
import { privacyBadge } from "./badges";
import { screenToWorld, type Vec, type Viewport } from "./viewport";

export interface RenderNode {
  key: string;
  ref: NodeRef;
  /** Node centre, world space. */
  pos: Vec;
  note?: Note;
  attachment?: Attachment;
  thumbnail?: HTMLCanvasElement | null;
}

export interface Rect {
  x: number;
  y: number;
  w: number;
  h: number;
  key: string;
}

export interface DrawParams {
  ctx: CanvasRenderingContext2D;
  width: number;
  height: number;
  dpr: number;
  viewport: Viewport;
  nodes: RenderNode[];
  edges: CanvasEdge[];
  /** Derived wiki-link mention edges, drawn under stored relations. */
  wikiEdges?: CanvasEdge[];
  /** Primary selection: gets the strong accent ring. */
  selected?: string | null;
  /** Multi-selection (visual mode); includes the primary when selected. */
  selection?: Set<string>;
  hovered?: string | null;
  /** Positions pinned against arrange; drawn with a small pin marker. */
  pinned?: Set<string>;
  /** Markdown layout cache shared across frames (keyed by node + body). */
  layoutCache?: Map<string, MdLayout>;
}

export interface RenderLod {
  /** Draw note body markdown (hidden at far zoom-out). */
  body: boolean;
  /** Draw type/status/tags footer (hidden at far zoom-out). */
  footer: boolean;
}

export interface WorldBounds {
  x: number;
  y: number;
  w: number;
  h: number;
}

// Progressive zoom LOD: body text drops below 35%, then the compact footer
// below 30%, leaving titles (and stable card geometry) at the far overview.
const LOD_BODY_MIN_ZOOM = 0.35;
const LOD_FOOTER_MIN_ZOOM = 0.3;
// Margin around the viewport kept "visible" so partially visible cards and
// preloaded thumbnails are already drawn while panning.
const VIEW_MARGIN_PX = 64;
const LAYOUT_CACHE_MAX = 4096;
// Conservative upper bound of a note card height for broad-phase culling.
const MAX_NOTE_H = 560;

// visibleWorldBounds converts the CSS-pixel viewport to a world-space
// rectangle. Margin is expressed in screen pixels so the world-space margin
// grows when zoomed out.
export function visibleWorldBounds(
  viewport: Viewport,
  width: number,
  height: number,
  margin = 0,
): WorldBounds {
  const tl = screenToWorld(viewport, { x: 0, y: 0 });
  const br = screenToWorld(viewport, { x: width, y: height });
  const mx = margin / Math.max(viewport.zoom, 0.01);
  return {
    x: tl.x - mx,
    y: tl.y - mx,
    w: br.x - tl.x + mx * 2,
    h: br.y - tl.y + mx * 2,
  };
}

// renderLod selects detail level for a zoom level. Zooming far out drops
// per-line markdown layout first (below 35%), then footer text (below 30%),
// so huge maps stay cheap to paint while moderate zoom keeps full cards;
// titles remain readable and node geometry stays stable.
export function renderLod(zoom: number): RenderLod {
  return {
    body: zoom >= LOD_BODY_MIN_ZOOM,
    footer: zoom >= LOD_FOOTER_MIN_ZOOM,
  };
}

function intersects(a: WorldBounds, b: WorldBounds): boolean {
  return a.x < b.x + b.w && a.x + a.w > b.x && a.y < b.y + b.h && a.y + a.h > b.y;
}

function layoutCacheKey(n: RenderNode): string | null {
  if (n.ref.kind !== "note" || !n.note?.body?.trim()) return null;
  return `${n.key}\u0000${n.note.body}`;
}

export const NOTE_W = 260;
export const NOTE_H = 70;
export const FILE_W = 132;
export const FILE_H = 132;

// Body text: up to 10 layout lines, then "…". The node grows with its content.
const BODY_TOP = 40;
const BODY_MAX_LINES = 10;
const FOOTER_ROW = 15;
const FOOTER_GAP = 6;
const BOTTOM_PAD = 5;

const WIKI_EDGE_COLOR = "rgba(125, 184, 214, 0.8)";
const WIKI_DASH = [3, 4];

const REL_COLORS: Record<string, string> = {
  part_of: "#5f7190",
  depends_on: "#e0af68",
  derived_from: "#bb9af7",
  related_to: "#2ac3de",
  blocked_by: "#e0af68",
  attached_to: "#3c4a5e",
};

const DIRECTED = new Set(["part_of", "depends_on", "derived_from", "blocked_by"]);

const NOTE_TYPES: Record<string, { color: string; label: string }> = {
  info: { color: "#7aa2f7", label: "info" },
  task: { color: "#9ece6a", label: "task" },
  goal: { color: "#e0af68", label: "goal" },
  plan: { color: "#bb9af7", label: "plan" },
  intent: { color: "#2ac3de", label: "intent" },
};

const STATUS_COLORS: Record<string, string> = {
  pending: "#8b98ab",
  in_progress: "#7aa2f7",
  done: "#9ece6a",
  cancelled: "#f7768e",
  blocked: "#e0af68",
};

export function noteBodyLayout(
  ctx: CanvasRenderingContext2D,
  body: string,
): MdLayout | null {
  if (!body.trim()) return null;
  return layoutMarkdown(
    parseMarkdown(body),
    NOTE_W - 24,
    (text, font) => {
      ctx.font = font;
      return ctx.measureText(text).width;
    },
    BODY_MAX_LINES,
  );
}

function noteHeight(layout: MdLayout | null, note?: Note): number {
  const tags = note?.tags && note.tags.length > 0 ? FOOTER_ROW : 0;
  const footer = FOOTER_GAP + FOOTER_ROW + tags + BOTTOM_PAD;
  if (!layout || layout.lines.length === 0) {
    return Math.max(NOTE_H, BODY_TOP + footer);
  }
  const text = layout.lines.reduce(
    (sum, line) => sum + line.height + (line.gapBefore ?? 0),
    0,
  );
  return Math.max(NOTE_H, BODY_TOP + text + (layout.truncated ? 12 : 4) + footer);
}

function sizeOf(node: RenderNode, layout: MdLayout | null): { w: number; h: number } {
  return node.ref.kind === "note"
    ? { w: NOTE_W, h: noteHeight(layout, node.note) }
    : { w: FILE_W, h: FILE_H };
}

export function drawGraph(p: DrawParams): Rect[] {
  const { ctx, width, height, dpr, viewport, nodes, edges, wikiEdges, selected, selection, hovered, pinned, layoutCache } = p;
  const selectedSet = selection ?? new Set<string>(selected ? [selected] : []);

  ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
  ctx.clearRect(0, 0, width, height);
  ctx.fillStyle = "#0f131a";
  ctx.fillRect(0, 0, width, height);

  ctx.save();
  ctx.translate(viewport.x, viewport.y);
  ctx.scale(viewport.zoom, viewport.zoom);

  const bounds = visibleWorldBounds(viewport, width, height, VIEW_MARGIN_PX);
  const lod = renderLod(viewport.zoom);
  const byKey = new Map<string, RenderNode>();
  const layouts = new Map<string, MdLayout>();
  const visibleBoxes = new Map<string, Rect>();
  const visibleNodes: RenderNode[] = [];
  const rects: Rect[] = [];

  for (const n of nodes) {
    byKey.set(n.key, n);
    const isNote = n.ref.kind === "note";
    const hasBody = isNote && Boolean(n.note?.body?.trim());
    const cacheKey = layoutCacheKey(n);

    // Broad phase before laying out markdown: only nodes near the viewport
    // need a fresh layout. Far-away nodes reuse a cached layout if one exists
    // (keeping geometry identical once they scroll into view) or fall back to
    // the base card height, which is never used for hit-testing while offscreen.
    let near: boolean;
    if (isNote) {
      const halfW = NOTE_W / 2;
      const halfH = hasBody ? MAX_NOTE_H / 2 : NOTE_H;
      near =
        n.pos.x + halfW >= bounds.x &&
        n.pos.x - halfW <= bounds.x + bounds.w &&
        n.pos.y + halfH >= bounds.y &&
        n.pos.y - halfH <= bounds.y + bounds.h;
    } else {
      const halfW = FILE_W / 2;
      const halfH = FILE_H / 2;
      near =
        n.pos.x + halfW >= bounds.x &&
        n.pos.x - halfW <= bounds.x + bounds.w &&
        n.pos.y + halfH >= bounds.y &&
        n.pos.y - halfH <= bounds.y + bounds.h;
    }

    let layout: MdLayout | null = null;
    if (hasBody) {
      if (cacheKey && layoutCache?.has(cacheKey)) {
        layout = layoutCache.get(cacheKey) ?? null;
      } else if (near) {
        layout = noteBodyLayout(ctx, n.note?.body ?? "");
        if (layout && cacheKey && layoutCache) {
          if (layoutCache.size >= LAYOUT_CACHE_MAX) layoutCache.clear();
          layoutCache.set(cacheKey, layout);
        }
      }
    }

    const { w, h } = sizeOf(n, layout);
    const rect: Rect = { x: n.pos.x - w / 2, y: n.pos.y - h / 2, w, h, key: n.key };
    rects.push(rect);

    const visible = near && intersects(rect, bounds);
    if (visible) {
      visibleBoxes.set(n.key, rect);
      visibleNodes.push(n);
      if (layout) layouts.set(n.key, layout);
    }
  }

  drawGrid(ctx, viewport, width, height);

  // Constant screen-space stroke widths regardless of zoom.
  const scale = 1 / Math.max(viewport.zoom, 0.35);
  // Mention edges sit behind stored relations so explicit typed edges stay
  // visually dominant when they share the same pair.
  for (const e of wikiEdges ?? []) {
    const fromKey = nodeKey(e.from);
    const toKey = nodeKey(e.to);
    const a = visibleBoxes.get(fromKey);
    const b = visibleBoxes.get(toKey);
    if (!a || !b) continue;
    drawWikiEdge(ctx, a, b, scale);
  }
  for (const e of edges) {
    const fromKey = nodeKey(e.from);
    const toKey = nodeKey(e.to);
    const a = visibleBoxes.get(fromKey);
    const b = visibleBoxes.get(toKey);
    if (!a || !b) continue;
    drawEdge(ctx, a, b, e.kind, scale);
  }

  // Selected nodes last, so their rings are never covered. The primary is
  // drawn after the rest of the selection for its stronger accent.
  const selectedVisible = selected ? visibleBoxes.has(selected) : false;
  for (const n of visibleNodes) {
    if (selectedVisible && n.key === selected) continue;
    const r = visibleBoxes.get(n.key);
    if (r) drawNode(ctx, n, r, selectedSet.has(n.key), false, hovered === n.key, layouts.get(n.key) ?? null, pinned?.has(n.key) ?? false, lod);
  }
  if (selected && selectedVisible) {
    const selectedNode = byKey.get(selected);
    const r = visibleBoxes.get(selected);
    if (selectedNode && r) {
      drawNode(ctx, selectedNode, r, true, true, false, layouts.get(selected) ?? null, pinned?.has(selected) ?? false, lod);
    }
  }

  ctx.restore();
  return rects;
}

function drawGrid(
  ctx: CanvasRenderingContext2D,
  viewport: Viewport,
  width: number,
  height: number,
): void {
  const tl = screenToWorld(viewport, { x: 0, y: 0 });
  const br = screenToWorld(viewport, { x: width, y: height });
  const step = viewport.zoom < 0.45 ? 160 : 64;
  const dot = 1.3 / Math.max(viewport.zoom, 0.4);
  ctx.fillStyle = "rgba(130, 150, 180, 0.10)";
  for (let x = Math.ceil(tl.x / step) * step; x <= br.x; x += step) {
    for (let y = Math.ceil(tl.y / step) * step; y <= br.y; y += step) {
      ctx.fillRect(x, y, dot, dot);
    }
  }
}

function edgeCurve(a: Rect, b: Rect): { start: Vec; end: Vec; control: Vec } {
  const ac = { x: a.x + a.w / 2, y: a.y + a.h / 2 };
  const bc = { x: b.x + b.w / 2, y: b.y + b.h / 2 };
  const dx = bc.x - ac.x;
  const dy = bc.y - ac.y;
  const len = Math.hypot(dx, dy) || 1;
  const ux = dx / len;
  const uy = dy / len;
  const start = { x: ac.x + ux * (Math.min(a.w, a.h) / 2), y: ac.y + uy * (Math.min(a.w, a.h) / 2) };
  const end = { x: bc.x - ux * (Math.min(b.w, b.h) / 2), y: bc.y - uy * (Math.min(b.w, b.h) / 2) };
  const bow = Math.min(len * 0.08, 26);
  return {
    start,
    end,
    control: {
      x: (start.x + end.x) / 2 - uy * bow,
      y: (start.y + end.y) / 2 + ux * bow,
    },
  };
}

function drawEdge(
  ctx: CanvasRenderingContext2D,
  a: Rect,
  b: Rect,
  kind: string,
  scale: number,
): void {
  const { start, end, control } = edgeCurve(a, b);
  const color = REL_COLORS[kind] ?? "#4a5668";
  ctx.save();
  ctx.strokeStyle = color;
  ctx.lineWidth = 1.4 * scale;
  if (kind === "attached_to") ctx.setLineDash([5 * scale, 4 * scale]);
  ctx.beginPath();
  ctx.moveTo(start.x, start.y);
  ctx.quadraticCurveTo(control.x, control.y, end.x, end.y);
  ctx.stroke();
  ctx.setLineDash([]);
  if (DIRECTED.has(kind)) drawArrow(ctx, control, end, color, scale);
  ctx.restore();
}

function drawWikiEdge(
  ctx: CanvasRenderingContext2D,
  a: Rect,
  b: Rect,
  scale: number,
): void {
  const { start, end, control } = edgeCurve(a, b);
  ctx.save();
  ctx.strokeStyle = WIKI_EDGE_COLOR;
  ctx.lineWidth = 1.2 * scale;
  ctx.setLineDash(WIKI_DASH.map((part) => part * scale));
  ctx.beginPath();
  ctx.moveTo(start.x, start.y);
  ctx.quadraticCurveTo(control.x, control.y, end.x, end.y);
  ctx.stroke();
  ctx.setLineDash([]);
  drawArrow(ctx, control, end, WIKI_EDGE_COLOR, scale * 0.8);
  ctx.restore();
}

function drawArrow(
  ctx: CanvasRenderingContext2D,
  from: Vec,
  to: Vec,
  color: string,
  scale: number,
): void {
  const angle = Math.atan2(to.y - from.y, to.x - from.x);
  const size = 7 * scale;
  ctx.fillStyle = color;
  ctx.beginPath();
  ctx.moveTo(to.x, to.y);
  ctx.lineTo(to.x - Math.cos(angle - 0.42) * size, to.y - Math.sin(angle - 0.42) * size);
  ctx.lineTo(to.x - Math.cos(angle + 0.42) * size, to.y - Math.sin(angle + 0.42) * size);
  ctx.closePath();
  ctx.fill();
}

function drawNode(
  ctx: CanvasRenderingContext2D,
  n: RenderNode,
  r: Rect,
  selected: boolean,
  primary: boolean,
  hovered: boolean,
  layout: MdLayout | null,
  pinned: boolean,
  lod: RenderLod,
): void {
  ctx.save();

  ctx.beginPath();
  ctx.roundRect(r.x, r.y, r.w, r.h, 10);

  if (n.ref.kind === "note") {
    ctx.fillStyle = selected ? "#1e2a3d" : "#1a2130";
    ctx.fill();
    if (n.note) drawNoteContent(ctx, n.note, r, layout, pinned, lod);
  } else {
    if (n.thumbnail) {
      ctx.save();
      ctx.clip();
      drawCover(ctx, n.thumbnail, r);
      ctx.restore();
    } else {
      ctx.fillStyle = "#182031";
      ctx.fill();
      drawFileGlyph(ctx, n, r);
    }
    // Filename strip.
    ctx.fillStyle = "rgba(9, 12, 17, 0.82)";
    ctx.fillRect(r.x, r.y + r.h - 24, r.w, 24);
    ctx.font = "11px Inter, system-ui, sans-serif";
    ctx.textBaseline = "middle";
    ctx.fillStyle = "#c9d4e5";
    const label = n.attachment?.title ?? n.attachment?.filename ?? "file";
    ctx.fillText(clip(ctx, label, r.w - 14), r.x + 7, r.y + r.h - 12);
    const privacy = n.attachment ? privacyBadge(n.attachment.privacy) : null;
    if (privacy) drawLock(ctx, r.x + r.w - 15, r.y + 15, privacy.color);
    if (pinned) drawPin(ctx, r.x + 15, r.y + 15, "#e0af68");
  }

  // Border (recreated: the path may have been consumed by clip()).
  ctx.beginPath();
  ctx.roundRect(r.x, r.y, r.w, r.h, 10);
  ctx.lineWidth = primary ? 2 : selected ? 1.6 : 1;
  ctx.strokeStyle = primary
    ? "#7aa2f7"
    : selected
      ? "#587fc4"
      : hovered
        ? "#46586f"
        : "#283243";
  if (primary) {
    ctx.shadowColor = "rgba(122, 162, 247, 0.45)";
    ctx.shadowBlur = 14;
  }
  ctx.stroke();

  ctx.restore();
}

function drawNoteContent(
  ctx: CanvasRenderingContext2D,
  note: Note,
  r: Rect,
  layout: MdLayout | null,
  pinned: boolean,
  lod: RenderLod,
): void {
  const style = NOTE_TYPES[note.type] ?? { color: "#8b98ab", label: note.type };
  const tags = note.tags ?? [];
  const hasTags = tags.length > 0;
  const typeY = r.y + r.h - (hasTags ? FOOTER_ROW + FOOTER_GAP : BOTTOM_PAD) - 7;
  const tagsY = r.y + r.h - BOTTOM_PAD - 6;

  // Title first; the type/tags footer now lives at the bottom of the node.
  ctx.textAlign = "left";
  ctx.textBaseline = "middle";
  ctx.font = "600 13px Inter, system-ui, sans-serif";
  ctx.fillStyle = "#e6edf7";
  const titleWidth = r.w - 24 - (pinned ? 16 : 0);
  ctx.fillText(clip(ctx, note.title, titleWidth), r.x + 12, r.y + 20);

  if (layout && lod.body) {
    let y = r.y + BODY_TOP + 7;
    for (const line of layout.lines) {
      y += line.gapBefore ?? 0;
      let x = r.x + 12;
      ctx.textAlign = "left";
      for (const run of line.runs) {
        ctx.font = run.font;
        ctx.fillStyle = run.color;
        ctx.fillText(run.text, x, y);
        x += ctx.measureText(run.text).width;
      }
      y += line.height;
    }
    if (layout.truncated) {
      ctx.font = "10px Inter, system-ui, sans-serif";
      ctx.fillStyle = "#6f7d91";
      ctx.fillText("…", r.x + 12, y);
    }
  }

  // Footer: a quiet divider, then type/status and the tags on its own line.
  // Hidden at far zoom-out along with body text (LOD), keeping the title.
  if (lod.footer) {
    ctx.strokeStyle = "rgba(72, 88, 111, 0.55)";
    ctx.lineWidth = 1;
    ctx.beginPath();
    ctx.moveTo(r.x + 12, typeY - 9);
    ctx.lineTo(r.x + r.w - 12, typeY - 9);
    ctx.stroke();

    ctx.font = "10px Inter, system-ui, sans-serif";
    ctx.textBaseline = "middle";
    ctx.textAlign = "left";
    ctx.fillStyle =
      note.task ? STATUS_COLORS[note.task.status] ?? style.color : style.color;
    const typeLabel =
      note.type === "task" && note.task
        ? `${style.label.toUpperCase()} · ${note.task.status}`
        : style.label.toUpperCase();
    const privacy = privacyBadge(note.privacy);
    const typeWidth = r.w - 24 - (privacy ? 18 : 0);
    ctx.fillText(clip(ctx, typeLabel, typeWidth), r.x + 12, typeY);
    if (privacy) drawLock(ctx, r.x + r.w - 16, typeY, privacy.color);

    if (hasTags) {
      ctx.font = "10px Inter, system-ui, sans-serif";
      ctx.fillStyle = "#8b98ab";
      ctx.fillText(
        clip(ctx, tags.map((tag) => `#${tag}`).join("  "), r.w - 24),
        r.x + 12,
        tagsY,
      );
    }
  }

  if (pinned) drawPin(ctx, r.x + r.w - 15, r.y + 15, "#e0af68");
}

function drawLock(ctx: CanvasRenderingContext2D, x: number, y: number, color: string): void {
  ctx.save();
  ctx.strokeStyle = color;
  ctx.fillStyle = color;
  ctx.lineWidth = 1.3;
  ctx.beginPath();
  ctx.arc(x, y - 2, 3.1, Math.PI, 0);
  ctx.stroke();
  ctx.beginPath();
  ctx.roundRect(x - 4.2, y - 1, 8.4, 6.2, 1.2);
  ctx.fill();
  ctx.restore();
}

function drawPin(ctx: CanvasRenderingContext2D, x: number, y: number, color: string): void {
  ctx.save();
  ctx.strokeStyle = color;
  ctx.fillStyle = color;
  ctx.lineWidth = 1.2;
  ctx.beginPath();
  ctx.arc(x, y - 2, 3.2, 0, Math.PI * 2);
  ctx.fill();
  ctx.beginPath();
  ctx.moveTo(x, y + 1);
  ctx.lineTo(x + 4.2, y + 6);
  ctx.stroke();
  ctx.restore();
}

function drawFileGlyph(ctx: CanvasRenderingContext2D, n: RenderNode, r: Rect): void {
  const name = n.attachment?.filename ?? "file";
  const dot = name.lastIndexOf(".");
  const kind = n.attachment?.kind ?? "file";
  const ext =
    kind === "link"
      ? (n.attachment?.provider ?? "link").toUpperCase().slice(0, 4)
      : kind === "drawing"
        ? "DRAW"
        : dot >= 0
          ? name.slice(dot + 1, dot + 5).toUpperCase()
          : "FILE";
  ctx.font = "600 20px Inter, system-ui, sans-serif";
  ctx.textAlign = "center";
  ctx.textBaseline = "middle";
  ctx.fillStyle = "#46586f";
  ctx.fillText(ext, r.x + r.w / 2, r.y + r.h / 2 - 10);
  ctx.textAlign = "left";
}

function drawCover(ctx: CanvasRenderingContext2D, img: HTMLCanvasElement, r: Rect): void {
  const scale = Math.max(r.w / img.width, r.h / img.height);
  const w = img.width * scale;
  const h = img.height * scale;
  ctx.drawImage(img, r.x + (r.w - w) / 2, r.y + (r.h - h) / 2, w, h);
}

function clip(ctx: CanvasRenderingContext2D, text: string, maxWidth: number): string {
  if (ctx.measureText(text).width <= maxWidth) return text;
  let lo = 0;
  let hi = text.length;
  while (lo < hi) {
    const mid = (lo + hi + 1) >> 1;
    if (ctx.measureText(`${text.slice(0, mid)}…`).width <= maxWidth) lo = mid;
    else hi = mid - 1;
  }
  return `${text.slice(0, lo)}…`;
}
