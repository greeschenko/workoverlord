import { describe, expect, test } from "vitest";
import type { Attachment, Note } from "../api/types";
import { drawGraph, renderLod, visibleWorldBounds, type RenderNode } from "./renderer";

function note(id: string, extra: Partial<Note> = {}): Note {
  return {
    id,
    type: "info",
    title: id,
    privacy: "public",
    created_at: "2026-10-01T00:00:00Z",
    updated_at: "2026-10-01T00:00:00Z",
    ...extra,
  };
}

function attachment(id: string): Attachment {
  return {
    id,
    note_id: "n1",
    filename: `${id}.png`,
    mime: "image/png",
    size: 10,
    checksum: id.padEnd(64, "0"),
    storage_key: id.padEnd(64, "0"),
    privacy: "public",
    scrubbed: true,
    width: 10,
    height: 10,
    created_at: "2026-10-01T00:00:00Z",
    updated_at: "2026-10-01T00:00:00Z",
  };
}

interface FakeCtx {
  ctx: CanvasRenderingContext2D;
  texts: string[];
  roundRects: number;
  curves: number;
  dashes: number[][];
}

function fakeCtx(): FakeCtx {
  const texts: string[] = [];
  const state: FakeCtx = {
    ctx: null as unknown as CanvasRenderingContext2D,
    texts,
    roundRects: 0,
    curves: 0,
    dashes: [],
  };
  const noop = () => {};
  const ctx: Record<string, unknown> = {
    setTransform: noop,
    clearRect: noop,
    fillRect: noop,
    save: noop,
    restore: noop,
    translate: noop,
    scale: noop,
    beginPath: noop,
    roundRect: () => {
      state.roundRects++;
    },
    fill: noop,
    stroke: noop,
    moveTo: noop,
    lineTo: noop,
    quadraticCurveTo: () => {
      state.curves++;
    },
    arc: noop,
    closePath: noop,
    clip: noop,
    drawImage: noop,
    setLineDash: (dash: number[]) => {
      state.dashes.push([...dash]);
    },
    fillText: (text: string) => {
      texts.push(text);
    },
    measureText: (text: string) => ({ width: text.length * 6 }),
    font: "",
    fillStyle: "",
    strokeStyle: "",
    lineWidth: 0,
    textAlign: "left",
    textBaseline: "middle",
    shadowColor: "",
    shadowBlur: 0,
  };
  state.ctx = ctx as unknown as CanvasRenderingContext2D;
  return state;
}

function renderNode(key: string, pos: { x: number; y: number }, extra: Partial<RenderNode> = {}): RenderNode {
  const [kind, id] = key.split(":");
  return kind === "attachment"
    ? { key, ref: { kind: "attachment", id }, pos, attachment: attachment(id), ...extra }
    : { key, ref: { kind: "note", id }, pos, note: note(id), ...extra };
}

describe("renderer visibility and LOD", () => {
  test("visibleWorldBounds converts the viewport to a world-space rectangle with margin", () => {
    const bounds = visibleWorldBounds({ x: 100, y: 50, zoom: 0.5 }, 800, 600, 20);
    // screen (0,0) -> world (-200,-100); screen (800,600) -> world (1400,1100)
    expect(bounds.x).toBe(-240);
    expect(bounds.y).toBe(-140);
    expect(bounds.w).toBe(1680);
    expect(bounds.h).toBe(1280);
  });

  test("renderLod hides body/footer progressively only at far zoom-out", () => {
    expect(renderLod(1)).toEqual({ body: true, footer: true });
    expect(renderLod(0.6)).toEqual({ body: true, footer: true });
    expect(renderLod(0.4)).toEqual({ body: true, footer: true });
    expect(renderLod(0.35)).toEqual({ body: true, footer: true });
    // Body drops first; the compact footer stays through 0.30.
    expect(renderLod(0.34)).toEqual({ body: false, footer: true });
    expect(renderLod(0.3)).toEqual({ body: false, footer: true });
    expect(renderLod(0.29)).toEqual({ body: false, footer: false });
    expect(renderLod(0.2)).toEqual({ body: false, footer: false });
  });

  test("drawGraph skips offscreen nodes and edges", () => {
    const fake = fakeCtx();
    const nodes: RenderNode[] = [];
    for (let i = 0; i < 300; i++) {
      nodes.push(renderNode(`note:n${i}`, { x: (i + 1) * 500, y: 0 }, { note: note(`n${i}`, { title: `Title ${i}` }) }));
    }
    const visible = renderNode("note:visible", { x: 0, y: 0 }, { note: note("visible", { title: "Visible title" }) });
    nodes.push(visible);
    const edges = [
      { from: { kind: "note" as const, id: "visible" }, to: { kind: "note" as const, id: "n1" }, kind: "related_to" },
      { from: { kind: "note" as const, id: "n100" }, to: { kind: "note" as const, id: "n101" }, kind: "related_to" },
    ];
    const rects = drawGraph({
      ctx: fake.ctx,
      width: 400,
      height: 300,
      dpr: 1,
      viewport: { x: 200, y: 150, zoom: 1 },
      nodes,
      edges,
      selected: null,
    });
    // All rects stay available for hit-testing, but only visible nodes draw.
    expect(rects).toHaveLength(301);
    expect(fake.texts).toContain("Visible title");
    expect(fake.texts.filter((t) => t.startsWith("Title ")).length).toBe(0);
    // One title + footer label + edge maybe; far fewer than 301*2 roundRects.
    expect(fake.roundRects).toBeLessThan(20);
  });

  test("offscreen note bodies are not laid out until they enter the viewport", () => {
    const fake = fakeCtx();
    const nodes = [
      renderNode("note:far", { x: 5000, y: 0 }, { note: note("far", { title: "Far", body: "Far body copy" }) }),
    ];
    const cache = new Map();
    drawGraph({
      ctx: fake.ctx,
      width: 400,
      height: 300,
      dpr: 1,
      viewport: { x: 200, y: 150, zoom: 1 },
      nodes,
      edges: [],
      layoutCache: cache,
    });
    expect(cache.size).toBe(0);
    expect(fake.texts).not.toContain("Far");

    // Pan so the far card enters the viewport: layout is computed lazily.
    drawGraph({
      ctx: fake.ctx,
      width: 400,
      height: 300,
      dpr: 1,
      viewport: { x: 200 - 5000, y: 150, zoom: 1 },
      nodes,
      edges: [],
      layoutCache: cache,
    });
    expect(cache.size).toBe(1);
    expect(fake.texts).toContain("Far");
  });

  test("drawGraph draws dashed directed wiki edges and culls offscreen endpoints", () => {
    const fake = fakeCtx();
    const nodes = [
      renderNode("note:a", { x: 0, y: 0 }, { note: note("a", { title: "A" }) }),
      renderNode("note:b", { x: 200, y: 0 }, { note: note("b", { title: "B" }) }),
      renderNode("note:far", { x: 5000, y: 0 }, { note: note("far", { title: "Far" }) }),
    ];
    drawGraph({
      ctx: fake.ctx,
      width: 500,
      height: 300,
      dpr: 1,
      viewport: { x: 250, y: 150, zoom: 1 },
      nodes,
      edges: [],
      wikiEdges: [
        { from: { kind: "note", id: "a" }, to: { kind: "note", id: "b" }, kind: "wiki_link" },
        { from: { kind: "note", id: "a" }, to: { kind: "note", id: "far" }, kind: "wiki_link" },
      ],
    });
    expect(fake.curves).toBe(1);
    expect(fake.dashes.some((d) => d.length === 2 && d[0] > 0 && d[1] > 0)).toBe(true);
  });

  test("drawGraph applies LOD to note body/footer at low zoom and caches layouts", () => {
    const fake = fakeCtx();
    const body = "# Heading\n\nBody copy with **bold** and #hashtag";
    const nodes = [renderNode("note:a", { x: 0, y: 0 }, { note: note("a", { title: "Title A", body, tags: ["tag"] }) })];
    const cache = new Map();
    const base = {
      ctx: fake.ctx,
      width: 400,
      height: 300,
      dpr: 1,
      nodes,
      edges: [],
      selected: "note:a",
      layoutCache: cache,
    };
    drawGraph({ ...base, viewport: { x: 200, y: 150, zoom: 1 } });
    expect(fake.texts).toContain("Title A");
    expect(fake.texts).toContain("Heading");
    const joined = fake.texts.join("|");
    expect(joined).toContain("Body");
    expect(joined).toContain("copy");
    expect(joined).toContain("#tag");
    expect(cache.size).toBe(1);

    // Second frame at 0.30 reuses the cache: body text drops first, footer
    // stays visible.
    fake.texts.length = 0;
    drawGraph({ ...base, viewport: { x: 200, y: 150, zoom: 0.3 } });
    expect(fake.texts).toContain("Title A");
    const joinedLod = fake.texts.join("|");
    expect(joinedLod).not.toContain("Heading");
    expect(joinedLod).not.toContain("Body");
    expect(joinedLod).not.toContain("copy");
    expect(joinedLod).toContain("#tag");

    // Below 0.30 the footer drops as well; only the title remains.
    fake.texts.length = 0;
    drawGraph({ ...base, viewport: { x: 200, y: 150, zoom: 0.25 } });
    expect(fake.texts).toContain("Title A");
    const joinedFar = fake.texts.join("|");
    expect(joinedFar).not.toContain("#tag");
    expect(joinedFar).not.toContain("INFO");
    expect(cache.size).toBe(1);
  });
});
