// Deterministic world-space layout for virtual detail children. Sections are
// packed around the focused node on all four sides (left/right/top/bottom),
// using measured card sizes when available so tall cards (notably link
// previews) never cover later sections. Compact cards may overlap real map
// nodes (the map pans/zooms); the wide Body wing keeps clear of both real
// nodes and every other pseudo card.

import type { Vec } from "../canvas/viewport";
import { nodeKey, type GraphIndex } from "../model/graph";
import type { DetailNode, DetailTree } from "./tree";

export interface DetailRect {
  x: number;
  y: number;
  w: number;
  h: number;
}

export type DetailSide = "right" | "left" | "bottom" | "top";

export interface LayoutOptions {
  /** Real map nodes to keep the Body wing clear of. */
  obstacles?: DetailRect[];
  /** Measured sizes keyed by detail node id; overrides node.w/node.h. */
  sizes?: ReadonlyMap<string, { w?: number; h?: number }>;
  /** Approximate selected-node box; keeps lanes clear of the root. */
  rootSize?: { w: number; h: number };
}

type SizeMap = ReadonlyMap<string, { w?: number; h?: number }>;
type Side = DetailSide;

const SIDES: Side[] = ["right", "left", "bottom", "top"];
const SIDE_GAP = 24;
const ITEM_GAP = 12;
const GROUP_GAP = 16;
const WING_MARGIN = 24;
const BODY_SECTION_GAP = 8;
const MAX_ROW_WIDTH = 720;

// Mirrors the canvas node approximations used by ensureVisible/arrange.
const NOTE_W = 260;
const NOTE_MIN_H = 70;
const NOTE_BODY_H = 340;
const FILE_SIZE = 132;

interface PreparedGroup {
  axis: "x" | "y";
  initial: number;
  length: number;
  perpCenter: number;
  perpLength: number;
  boxAt: (axisCenter: number) => DetailRect;
  nodesAt: (axisCenter: number) => { id: string; rect: DetailRect }[];
}

function nodeBox(node: DetailNode, sizes?: SizeMap): { w: number; h: number } {
  const override = sizes?.get(node.id);
  return {
    w: override?.w ?? node.w,
    h: override?.h ?? node.h,
  };
}

// buildDetailObstacles turns live snapshot positions into conservative
// world-space boxes for every node except the selected root.
export function buildDetailObstacles(
  index: GraphIndex,
  positions: Map<string, Vec>,
  excludeKey: string,
): DetailRect[] {
  const out: DetailRect[] = [];
  for (const ref of index.nodes) {
    const key = nodeKey(ref);
    if (key === excludeKey) continue;
    const pos = positions.get(key);
    if (!pos) continue;
    if (ref.kind === "attachment") {
      out.push({ x: pos.x, y: pos.y, w: FILE_SIZE, h: FILE_SIZE });
    } else {
      const note = index.notes.get(ref.id);
      out.push({
        x: pos.x,
        y: pos.y,
        w: NOTE_W,
        h: note?.body?.trim() ? NOTE_BODY_H : NOTE_MIN_H,
      });
    }
  }
  return out;
}

function wrapRows(
  items: DetailNode[],
  sizes?: SizeMap,
): { items: DetailNode[]; w: number; h: number }[] {
  const rows: { items: DetailNode[]; w: number; h: number }[] = [];
  let current: DetailNode[] = [];
  let width = 0;
  let height = 0;
  const flush = () => {
    if (current.length === 0) return;
    rows.push({ items: current, w: width, h: height });
    current = [];
    width = 0;
    height = 0;
  };
  for (const item of items) {
    const size = nodeBox(item, sizes);
    const nextWidth = current.length === 0 ? size.w : width + ITEM_GAP + size.w;
    if (current.length > 0 && nextWidth > MAX_ROW_WIDTH) flush();
    width = current.length === 0 ? size.w : width + ITEM_GAP + size.w;
    height = Math.max(height, size.h);
    current.push(item);
  }
  flush();
  return rows;
}

function horizontalGroup(
  section: DetailNode,
  items: DetailNode[],
  side: "right" | "left",
  rootPos: Vec,
  rootHalfW: number,
  sizes?: SizeMap,
): PreparedGroup {
  const sign = side === "right" ? 1 : -1;
  const sectionSize = nodeBox(section, sizes);
  const itemSizes = items.map((item) => nodeBox(item, sizes));
  const maxItemW = itemSizes.reduce((max, size) => Math.max(max, size.w), 0);
  const groupW = sectionSize.w + (items.length > 0 ? SIDE_GAP + maxItemW : 0);
  const itemsH =
    itemSizes.reduce((sum, size) => sum + size.h, 0) +
    Math.max(0, itemSizes.length - 1) * ITEM_GAP;
  const groupH = Math.max(sectionSize.h, itemsH);
  const groupCenterX = rootPos.x + sign * (rootHalfW + SIDE_GAP + groupW / 2);
  const sectionX = rootPos.x + sign * (rootHalfW + SIDE_GAP + sectionSize.w / 2);
  const itemInnerX =
    rootPos.x + sign * (rootHalfW + SIDE_GAP + sectionSize.w + SIDE_GAP);

  const boxAt = (centerY: number): DetailRect => ({
    x: groupCenterX,
    y: centerY,
    w: groupW,
    h: groupH,
  });
  const nodesAt = (centerY: number) => {
    const rects: { id: string; rect: DetailRect }[] = [
      {
        id: section.id,
        rect: { x: sectionX, y: centerY, w: sectionSize.w, h: sectionSize.h },
      },
    ];
    let cursor = centerY - itemsH / 2;
    for (let i = 0; i < items.length; i++) {
      const size = itemSizes[i];
      rects.push({
        id: items[i].id,
        rect: {
          x: itemInnerX + sign * (size.w / 2),
          y: cursor + size.h / 2,
          w: size.w,
          h: size.h,
        },
      });
      cursor += size.h + ITEM_GAP;
    }
    return rects;
  };
  return {
    axis: "y",
    initial: rootPos.y,
    length: groupH,
    perpCenter: groupCenterX,
    perpLength: groupW,
    boxAt,
    nodesAt,
  };
}

function verticalGroup(
  section: DetailNode,
  items: DetailNode[],
  side: "bottom" | "top",
  rootPos: Vec,
  rootHalfH: number,
  sizes?: SizeMap,
): PreparedGroup {
  const sign = side === "bottom" ? 1 : -1;
  const sectionSize = nodeBox(section, sizes);
  const rows = wrapRows(items, sizes);
  const rowsH =
    rows.reduce((sum, row) => sum + row.h, 0) + Math.max(0, rows.length - 1) * ITEM_GAP;
  const maxRowW = rows.reduce((max, row) => Math.max(max, row.w), 0);
  const groupW = Math.max(sectionSize.w, maxRowW);
  const groupH = sectionSize.h + (items.length > 0 ? SIDE_GAP + rowsH : 0);
  const groupCenterY = rootPos.y + sign * (rootHalfH + SIDE_GAP + groupH / 2);
  const sectionY = rootPos.y + sign * (rootHalfH + SIDE_GAP + sectionSize.h / 2);
  const itemInnerY =
    rootPos.y + sign * (rootHalfH + SIDE_GAP + sectionSize.h + SIDE_GAP);

  const boxAt = (centerX: number): DetailRect => ({
    x: centerX,
    y: groupCenterY,
    w: groupW,
    h: groupH,
  });
  const nodesAt = (centerX: number) => {
    const rects: { id: string; rect: DetailRect }[] = [
      {
        id: section.id,
        rect: { x: centerX, y: sectionY, w: sectionSize.w, h: sectionSize.h },
      },
    ];
    let rowCursor = itemInnerY;
    for (const row of rows) {
      const rowCenterY =
        sign > 0 ? rowCursor + row.h / 2 : rowCursor - row.h / 2;
      let itemCursor = centerX - row.w / 2;
      for (const item of row.items) {
        const size = nodeBox(item, sizes);
        rects.push({
          id: item.id,
          rect: {
            x: itemCursor + size.w / 2,
            y: rowCenterY,
            w: size.w,
            h: size.h,
          },
        });
        itemCursor += size.w + ITEM_GAP;
      }
      rowCursor += sign * (row.h + ITEM_GAP);
    }
    return rects;
  };
  return {
    axis: "x",
    initial: rootPos.x,
    length: groupW,
    perpCenter: groupCenterY,
    perpLength: groupH,
    boxAt,
    nodesAt,
  };
}

function prepareSectionGroup(
  section: DetailNode,
  items: DetailNode[],
  side: Side,
  rootPos: Vec,
  rootHalfW: number,
  rootHalfH: number,
  sizes?: SizeMap,
): PreparedGroup {
  if (side === "right" || side === "left") {
    return horizontalGroup(section, items, side, rootPos, rootHalfW, sizes);
  }
  return verticalGroup(section, items, side, rootPos, rootHalfH, sizes);
}

// findFreeAxis returns the nearest group-axis center that keeps the group
// box clear of every blocker overlapping it on the perpendicular axis.
function findFreeAxis(
  group: PreparedGroup,
  blockers: DetailRect[],
  gap: number,
): number {
  const axis = group.axis;
  const intervals: [number, number][] = [];
  for (const blocker of blockers) {
    const bPerpCenter = axis === "x" ? blocker.y : blocker.x;
    const bPerpLength = axis === "x" ? blocker.h : blocker.w;
    if (
      Math.abs(bPerpCenter - group.perpCenter) >=
      (bPerpLength + group.perpLength) / 2 + gap
    ) {
      continue;
    }
    const bCenter = axis === "x" ? blocker.x : blocker.y;
    const bLength = axis === "x" ? blocker.w : blocker.h;
    intervals.push([
      bCenter - bLength / 2 - gap,
      bCenter + bLength / 2 + gap,
    ]);
  }
  if (intervals.length === 0) return group.initial;
  intervals.sort((a, b) => a[0] - b[0] || a[1] - b[1]);
  const merged: [number, number][] = [];
  for (const interval of intervals) {
    const last = merged[merged.length - 1];
    if (last && interval[0] <= last[1]) {
      last[1] = Math.max(last[1], interval[1]);
    } else {
      merged.push([interval[0], interval[1]]);
    }
  }

  const half = group.length / 2;
  const candidates: number[] = [];
  candidates.push(Math.min(group.initial, merged[0][0] - half));
  for (let i = 0; i < merged.length - 1; i++) {
    const lo = merged[i][1] + half;
    const hi = merged[i + 1][0] - half;
    if (lo <= hi) {
      candidates.push(Math.min(Math.max(group.initial, lo), hi));
    }
  }
  candidates.push(Math.max(group.initial, merged[merged.length - 1][1] + half));

  let best = candidates[0];
  let bestDist = Math.abs(best - group.initial);
  for (const candidate of candidates.slice(1)) {
    const dist = Math.abs(candidate - group.initial);
    if (dist < bestDist || (Math.abs(dist - bestDist) < 1e-9 && candidate < best)) {
      best = candidate;
      bestDist = dist;
    }
  }
  return best;
}

function placeBodyWing(
  bodySection: DetailNode,
  bodyItems: DetailNode[],
  rootPos: Vec,
  rootHalfW: number,
  rootHalfH: number,
  obstacles: DetailRect[],
  placed: DetailRect[],
  sizes: SizeMap | undefined,
  out: Map<string, DetailRect>,
): void {
  const sectionSize = nodeBox(bodySection, sizes);
  const itemSizes = bodyItems.map((item) => nodeBox(item, sizes));
  const wingW = Math.max(sectionSize.w, ...itemSizes.map((size) => size.w));
  const itemsH =
    itemSizes.reduce((sum, size) => sum + size.h, 0) +
    Math.max(0, itemSizes.length - 1) * BODY_SECTION_GAP;
  const wingH = sectionSize.h + (bodyItems.length > 0 ? BODY_SECTION_GAP + itemsH : 0);
  const blockers = [...obstacles, ...placed];

  const candidate = (side: Side): { centerX: number; centerY: number; cost: number } => {
    if (side === "right" || side === "left") {
      const sign = side === "right" ? 1 : -1;
      let edge = rootPos.x + sign * rootHalfW;
      const top = rootPos.y - wingH / 2;
      const bottom = rootPos.y + wingH / 2;
      for (const rect of blockers) {
        const overlapY =
          rect.y + rect.h / 2 > top - WING_MARGIN &&
          rect.y - rect.h / 2 < bottom + WING_MARGIN;
        if (!overlapY) continue;
        edge =
          sign > 0
            ? Math.max(edge, rect.x + rect.w / 2)
            : Math.min(edge, rect.x - rect.w / 2);
      }
      const centerX = edge + sign * (WING_MARGIN + wingW / 2);
      return { centerX, centerY: rootPos.y, cost: Math.abs(centerX - rootPos.x) };
    }
    const sign = side === "bottom" ? 1 : -1;
    let edge = rootPos.y + sign * rootHalfH;
    const left = rootPos.x - wingW / 2;
    const right = rootPos.x + wingW / 2;
    for (const rect of blockers) {
      const overlapX =
        rect.x + rect.w / 2 > left - WING_MARGIN &&
        rect.x - rect.w / 2 < right + WING_MARGIN;
      if (!overlapX) continue;
      edge =
        sign > 0
          ? Math.max(edge, rect.y + rect.h / 2)
          : Math.min(edge, rect.y - rect.h / 2);
    }
    const centerY = edge + sign * (WING_MARGIN + wingH / 2);
    return { centerX: rootPos.x, centerY, cost: Math.abs(centerY - rootPos.y) };
  };

  let chosenSide: Side = SIDES[0];
  let chosen = candidate(chosenSide);
  for (const side of SIDES.slice(1)) {
    const next = candidate(side);
    if (next.cost < chosen.cost) {
      chosenSide = side;
      chosen = next;
    }
  }

  const { centerX, centerY } = chosen;
  const rects: { id: string; rect: DetailRect }[] = [];
  if (chosenSide === "top") {
    const groupTop = centerY - wingH / 2;
    const sectionY = centerY + wingH / 2 - sectionSize.h / 2;
    rects.push({
      id: bodySection.id,
      rect: { x: centerX, y: sectionY, w: sectionSize.w, h: sectionSize.h },
    });
    let cursor = groupTop;
    for (let i = 0; i < bodyItems.length; i++) {
      const size = itemSizes[i];
      rects.push({
        id: bodyItems[i].id,
        rect: { x: centerX, y: cursor + size.h / 2, w: size.w, h: size.h },
      });
      cursor += size.h + BODY_SECTION_GAP;
    }
  } else {
    const sectionY = centerY - wingH / 2 + sectionSize.h / 2;
    rects.push({
      id: bodySection.id,
      rect: { x: centerX, y: sectionY, w: sectionSize.w, h: sectionSize.h },
    });
    let cursor = centerY - wingH / 2 + sectionSize.h + BODY_SECTION_GAP;
    for (let i = 0; i < bodyItems.length; i++) {
      const size = itemSizes[i];
      rects.push({
        id: bodyItems[i].id,
        rect: { x: centerX, y: cursor + size.h / 2, w: size.w, h: size.h },
      });
      cursor += size.h + BODY_SECTION_GAP;
    }
  }
  for (const entry of rects) out.set(entry.id, entry.rect);
}

export function layoutDetailTree(
  tree: DetailTree,
  rootPos: Vec,
  options: LayoutOptions = {},
): Map<string, DetailRect> {
  const { obstacles = [], sizes } = options;
  const rootSize = options.rootSize ?? { w: NOTE_W, h: NOTE_MIN_H };
  const rootHalfW = rootSize.w / 2;
  const rootHalfH = rootSize.h / 2;
  const rootBox: DetailRect = {
    x: rootPos.x,
    y: rootPos.y,
    w: rootSize.w,
    h: rootSize.h,
  };
  const out = new Map<string, DetailRect>();
  const placed: DetailRect[] = [];

  const bodySection = tree.sections.find((section) => section.section === "body");

  // Compact sections: greedily pick the side with the smallest axis shift
  // from the root. Empty sides all have cost 0, so the first four sections
  // naturally fill right/left/bottom/top (priority order right, left, bottom,
  // top) before crowding any side.
  for (const section of tree.sections) {
    if (section === bodySection) continue;
    const items = tree.items.filter((node) => node.parent === section.id);
    let best: {
      side: Side;
      group: PreparedGroup;
      center: number;
      cost: number;
    } | null = null;
    for (const side of SIDES) {
      const group = prepareSectionGroup(
        section,
        items,
        side,
        rootPos,
        rootHalfW,
        rootHalfH,
        sizes,
      );
      const center = findFreeAxis(group, [...placed, rootBox], GROUP_GAP);
      const cost = Math.abs(center - group.initial);
      if (!best || cost < best.cost) {
        best = { side, group, center, cost };
      }
    }
    if (!best) continue;
    const rects = best.group.nodesAt(best.center);
    for (const entry of rects) {
      out.set(entry.id, entry.rect);
      placed.push(entry.rect);
    }
  }

  if (bodySection) {
    const bodyItems = tree.items.filter((node) => node.parent === bodySection.id);
    placeBodyWing(
      bodySection,
      bodyItems,
      rootPos,
      rootHalfW,
      rootHalfH,
      obstacles,
      placed,
      sizes,
      out,
    );
  }

  return out;
}
