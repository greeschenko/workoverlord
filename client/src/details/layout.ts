// Deterministic world-space layout for virtual detail children. Pseudo-
// children are generally allowed to overlap real nodes and each other — the
// map can pan/zoom — except the wide Body card: it is placed as a separate
// wing on whichever side has free space, pushed beyond any real node or other
// pseudo card in its vertical band.

import type { Vec } from "../canvas/viewport";
import { nodeKey, type GraphIndex } from "../model/graph";
import type { DetailNode, DetailTree } from "./tree";

export interface DetailRect {
  x: number;
  y: number;
  w: number;
  h: number;
}

export interface LayoutOptions {
  /** Real map nodes (and any other obstacles) to keep the Body wing clear of. */
  obstacles?: DetailRect[];
  /** Measured sizes keyed by detail node id; overrides node.w/node.h. */
  sizes?: ReadonlyMap<string, { w?: number; h?: number }>;
  /** Approximate selected-node box; lets the wing clear the root too. */
  rootSize?: { w: number; h: number };
}

const SECTION_X = 245;
const ITEM_X = 500;
const SECTION_GAP = 24;
const ITEM_GAP = 12;
const WING_MARGIN = 24;
const BODY_SECTION_GAP = 8;

// Mirrors the canvas node approximations used by ensureVisible/arrange.
const NOTE_W = 260;
const NOTE_MIN_H = 70;
const NOTE_BODY_H = 340;
const FILE_SIZE = 132;

function nodeBox(
  node: DetailNode,
  sizes?: ReadonlyMap<string, { w?: number; h?: number }>,
): { w: number; h: number } {
  const override = sizes?.get(node.id);
  return {
    w: override?.w ?? node.w,
    h: override?.h ?? node.h,
  };
}

// buildDetailObstacles turns the live snapshot positions into conservative
// world-space boxes for every node except the selected root. The Body wing
// uses them to avoid covering real map elements.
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

function sideSections(
  tree: DetailTree,
  sizes?: ReadonlyMap<string, { w?: number; h?: number }>,
): { left: DetailNode[]; right: DetailNode[] } {
  const sections = tree.sections
    .filter((section) => section.section !== "body")
    .map((section) => {
      const items = tree.items.filter((n) => n.parent === section.id);
      const itemsHeight = items.reduce(
        (sum, item) => sum + nodeBox(item, sizes).h + ITEM_GAP,
        0,
      );
      const height = Math.max(nodeBox(section, sizes).h, itemsHeight) + SECTION_GAP;
      return { section, height };
    });

  // Greedy balancing by total height keeps multi-child sections from
  // pushing a whole side far off-screen. Ties follow deterministic order.
  const ordered = [...sections].sort(
    (a, b) =>
      b.height - a.height ||
      tree.sections.indexOf(a.section) - tree.sections.indexOf(b.section),
  );
  const left: typeof sections = [];
  const right: typeof sections = [];
  let leftH = 0;
  let rightH = 0;
  for (const entry of ordered) {
    if (leftH <= rightH) {
      left.push(entry);
      leftH += entry.height;
    } else {
      right.push(entry);
      rightH += entry.height;
    }
  }
  const order = (list: typeof sections) =>
    list.sort((a, b) => tree.sections.indexOf(a.section) - tree.sections.indexOf(b.section));
  return { left: order(left).map((e) => e.section), right: order(right).map((e) => e.section) };
}

function overlapsAtY(rect: DetailRect, top: number, bottom: number, margin: number): boolean {
  return rect.y + rect.h / 2 > top - margin && rect.y - rect.h / 2 < bottom + margin;
}

export function layoutDetailTree(
  tree: DetailTree,
  rootPos: Vec,
  options: LayoutOptions = {},
): Map<string, DetailRect> {
  const { obstacles = [], sizes, rootSize } = options;
  const out = new Map<string, DetailRect>();
  const { left, right } = sideSections(tree, sizes);

  const placeSide = (sections: DetailNode[], side: -1 | 1) => {
    const bands = sections.map((section) => {
      const items = tree.items.filter((n) => n.parent === section.id);
      const itemHeight = items.reduce(
        (sum, item) => sum + nodeBox(item, sizes).h + ITEM_GAP,
        0,
      );
      return {
        section,
        items,
        height: Math.max(nodeBox(section, sizes).h, itemHeight),
      };
    });
    const total =
      bands.reduce((sum, band) => sum + band.height, 0) +
      Math.max(0, bands.length - 1) * SECTION_GAP;
    let cursor = rootPos.y - total / 2;

    for (const band of bands) {
      const bandCenter = cursor + band.height / 2;
      const sectionSize = nodeBox(band.section, sizes);
      out.set(band.section.id, {
        x: rootPos.x + side * SECTION_X,
        y: bandCenter,
        w: sectionSize.w,
        h: sectionSize.h,
      });

      const itemsHeight =
        band.items.reduce((sum, item) => sum + nodeBox(item, sizes).h + ITEM_GAP, 0) -
        (band.items.length > 0 ? ITEM_GAP : 0);
      let itemCursor = bandCenter - itemsHeight / 2;
      for (const item of band.items) {
        const size = nodeBox(item, sizes);
        out.set(item.id, {
          x: rootPos.x + side * ITEM_X,
          y: itemCursor + size.h / 2,
          w: size.w,
          h: size.h,
        });
        itemCursor += size.h + ITEM_GAP;
      }
      cursor += band.height + SECTION_GAP;
    }
  };

  placeSide(left, -1);
  placeSide(right, 1);

  // The Body section and its wide card form one vertical wing. Unlike the
  // compact state cards (which may overlap), it must sit on a clear side:
  // push it beyond the root, real nodes and every other virtual card whose
  // vertical extent intersects the wing's band.
  const bodySection = tree.sections.find((section) => section.section === "body");
  if (bodySection) {
    const bodyItems = tree.items.filter((n) => n.parent === bodySection.id);
    const sectionSize = nodeBox(bodySection, sizes);
    const itemSizes = bodyItems.map((item) => nodeBox(item, sizes));
    const wingW = Math.max(
      sectionSize.w,
      ...itemSizes.map((size) => size.w),
    );
    const itemsH =
      itemSizes.reduce((sum, size) => sum + size.h, 0) +
      Math.max(0, itemSizes.length - 1) * BODY_SECTION_GAP;
    const wingH = sectionSize.h + (bodyItems.length > 0 ? BODY_SECTION_GAP + itemsH : 0);
    const wingY = rootPos.y;
    const top = wingY - wingH / 2;
    const bottom = wingY + wingH / 2;
    const rootHalfW = (rootSize?.w ?? NOTE_W) / 2;
    const occupied: DetailRect[] = [...obstacles, ...out.values()];

    const sideLeftEdge = (side: -1 | 1): number => {
      if (side > 0) {
        let edge = rootPos.x + rootHalfW;
        for (const rect of occupied) {
          if (overlapsAtY(rect, top, bottom, WING_MARGIN)) {
            edge = Math.max(edge, rect.x + rect.w / 2);
          }
        }
        return edge + WING_MARGIN + wingW / 2;
      }
      let edge = rootPos.x - rootHalfW;
      for (const rect of occupied) {
        if (overlapsAtY(rect, top, bottom, WING_MARGIN)) {
          edge = Math.min(edge, rect.x - rect.w / 2);
        }
      }
      return edge - WING_MARGIN - wingW / 2;
    };

    const rightX = sideLeftEdge(1);
    const leftX = sideLeftEdge(-1);
    const rightDist = Math.abs(rightX - rootPos.x);
    const leftDist = Math.abs(leftX - rootPos.x);
    // Prefer the clear side; when both are blocked go to the nearer free edge.
    const wingX = rightDist <= leftDist ? rightX : leftX;

    const sectionY = top + sectionSize.h / 2;
    out.set(bodySection.id, {
      x: wingX,
      y: sectionY,
      w: sectionSize.w,
      h: sectionSize.h,
    });
    let cursor = top + sectionSize.h + BODY_SECTION_GAP;
    for (let i = 0; i < bodyItems.length; i++) {
      const item = bodyItems[i];
      const size = itemSizes[i];
      out.set(item.id, {
        x: wingX,
        y: cursor + size.h / 2,
        w: size.w,
        h: size.h,
      });
      cursor += size.h + BODY_SECTION_GAP;
    }
  }

  return out;
}
