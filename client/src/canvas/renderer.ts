// Canvas 2D renderer. The whole graph is drawn imperatively — React never
// reconciles individual nodes. Positions are node centres in world space;
// the caller owns pan/zoom and hit-testing (using the rectangles returned by
// drawGraph).

import type { Attachment, Note } from "../api/types";
import { nodeKey, type CanvasEdge, type NodeRef } from "../model/graph";
import { layoutMarkdown, type MdLayout } from "../markdown/layout";
import { parseMarkdown } from "../markdown/markdown";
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
  /** Primary selection: gets the strong accent ring. */
  selected?: string | null;
  /** Multi-selection (visual mode); includes the primary when selected. */
  selection?: Set<string>;
  hovered?: string | null;
}

export const NOTE_W = 260;
export const NOTE_H = 70;
export const FILE_W = 132;
export const FILE_H = 132;

// Body text: up to 10 layout lines, then "…". The node grows with its content.
const BODY_TOP = 48;
const BODY_MAX_LINES = 10;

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

function noteHeight(layout: MdLayout | null): number {
  if (!layout || layout.lines.length === 0) return NOTE_H;
  const text = layout.lines.reduce((sum, line) => sum + line.height, 0);
  return Math.max(NOTE_H, BODY_TOP + text + (layout.truncated ? 12 : 4));
}

function sizeOf(node: RenderNode, layout: MdLayout | null): { w: number; h: number } {
  return node.ref.kind === "note"
    ? { w: NOTE_W, h: noteHeight(layout) }
    : { w: FILE_W, h: FILE_H };
}

export function drawGraph(p: DrawParams): Rect[] {
  const { ctx, width, height, dpr, viewport, nodes, edges, selected, selection, hovered } = p;
  const selectedSet = selection ?? new Set<string>(selected ? [selected] : []);

  ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
  ctx.clearRect(0, 0, width, height);
  ctx.fillStyle = "#0f131a";
  ctx.fillRect(0, 0, width, height);

  ctx.save();
  ctx.translate(viewport.x, viewport.y);
  ctx.scale(viewport.zoom, viewport.zoom);

  const byKey = new Map<string, RenderNode>();
  const layouts = new Map<string, MdLayout>();
  const rects: Rect[] = [];
  for (const n of nodes) {
    byKey.set(n.key, n);
    const layout = n.ref.kind === "note" && n.note?.body ? noteBodyLayout(ctx, n.note.body) : null;
    if (layout) layouts.set(n.key, layout);
    const { w, h } = sizeOf(n, layout);
    rects.push({ x: n.pos.x - w / 2, y: n.pos.y - h / 2, w, h, key: n.key });
  }
  const box = new Map(rects.map((r) => [r.key, r] as const));

  drawGrid(ctx, viewport, width, height);

  // Constant screen-space stroke widths regardless of zoom.
  const scale = 1 / Math.max(viewport.zoom, 0.35);
  for (const e of edges) {
    const fromKey = nodeKey(e.from);
    const toKey = nodeKey(e.to);
    const a = box.get(fromKey);
    const b = box.get(toKey);
    if (!a || !b) continue;
    drawEdge(ctx, a, b, e.kind, scale);
  }

  // Selected nodes last, so their rings are never covered. The primary is
  // drawn after the rest of the selection for its stronger accent.
  const selectedNode = selected ? byKey.get(selected) : undefined;
  for (const n of nodes) {
    if (n.key === selected) continue;
    const r = box.get(n.key);
    if (r) drawNode(ctx, n, r, selectedSet.has(n.key), false, hovered === n.key, layouts.get(n.key) ?? null);
  }
  if (selectedNode) {
    const r = box.get(selectedNode.key);
    if (r) drawNode(ctx, selectedNode, r, true, true, false, layouts.get(selectedNode.key) ?? null);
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

function drawEdge(
  ctx: CanvasRenderingContext2D,
  a: Rect,
  b: Rect,
  kind: string,
  scale: number,
): void {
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
  const mx = (start.x + end.x) / 2 - uy * bow;
  const my = (start.y + end.y) / 2 + ux * bow;

  const color = REL_COLORS[kind] ?? "#4a5668";
  ctx.save();
  ctx.strokeStyle = color;
  ctx.lineWidth = 1.4 * scale;
  if (kind === "attached_to") ctx.setLineDash([5 * scale, 4 * scale]);
  ctx.beginPath();
  ctx.moveTo(start.x, start.y);
  ctx.quadraticCurveTo(mx, my, end.x, end.y);
  ctx.stroke();
  ctx.setLineDash([]);
  if (DIRECTED.has(kind)) drawArrow(ctx, { x: mx, y: my }, end, color, scale);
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
): void {
  ctx.save();

  ctx.beginPath();
  ctx.roundRect(r.x, r.y, r.w, r.h, 10);

  if (n.ref.kind === "note") {
    ctx.fillStyle = selected ? "#1e2a3d" : "#1a2130";
    ctx.fill();
    if (n.note) drawNoteContent(ctx, n.note, r, layout);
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
    ctx.fillText(clip(ctx, n.attachment?.filename ?? "file", r.w - 14), r.x + 7, r.y + r.h - 12);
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
): void {
  const style = NOTE_TYPES[note.type] ?? { color: "#8b98ab", label: note.type };

  ctx.font = "10px Inter, system-ui, sans-serif";
  ctx.textBaseline = "middle";
  ctx.textAlign = "left";
  ctx.fillStyle = style.color;
  const typeLabel =
    note.type === "task" && note.task
      ? `${style.label.toUpperCase()} · ${note.task.status}`
      : style.label.toUpperCase();
  ctx.fillText(typeLabel, r.x + 12, r.y + 15);

  if (note.privacy !== "public") {
    ctx.fillStyle = "#6f7d91";
    ctx.textAlign = "right";
    ctx.fillText(note.privacy, r.x + r.w - 12, r.y + 15);
    ctx.textAlign = "left";
  }

  ctx.font = "600 13px Inter, system-ui, sans-serif";
  ctx.fillStyle = "#e6edf7";
  ctx.fillText(clip(ctx, note.title, r.w - 24), r.x + 12, r.y + 34);

  if (layout) {
    let y = r.y + BODY_TOP + 7;
    for (const line of layout.lines) {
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
    return;
  }

  ctx.font = "10px Inter, system-ui, sans-serif";
  const footerY = r.y + r.h - 13;
  if (note.task) {
    ctx.fillStyle = STATUS_COLORS[note.task.status] ?? "#8b98ab";
    ctx.beginPath();
    ctx.arc(r.x + 15, footerY, 3, 0, Math.PI * 2);
    ctx.fill();
    ctx.fillStyle = "#7f8da2";
    ctx.fillText(`${note.task.status} · imp ${note.task.importance}`, r.x + 22, footerY);
  } else if (note.tags && note.tags.length > 0) {
    ctx.fillStyle = "#7f8da2";
    ctx.fillText(clip(ctx, note.tags.slice(0, 3).map((t) => `#${t}`).join(" "), r.w - 24), r.x + 12, footerY);
  }
}

function drawFileGlyph(ctx: CanvasRenderingContext2D, n: RenderNode, r: Rect): void {
  const name = n.attachment?.filename ?? "file";
  const dot = name.lastIndexOf(".");
  const ext = dot >= 0 ? name.slice(dot + 1, dot + 5).toUpperCase() : "FILE";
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
