import type { Note, Relation } from "../src/api/types";
import { expect, test } from "./fixtures";
import {
  addRelation,
  cleanupPrefix,
  createNote,
  graph,
  runPrefix,
  setPositions,
  textFile,
  uploadFile,
} from "./helpers";

const P = runPrefix("API");

async function apiError(
  res: import("@playwright/test").APIResponse,
  status: number,
  code: string,
) {
  expect(res.status()).toBe(status);
  expect(res.headers()["content-type"] ?? "").toContain("application/json");
  const body = (await res.json()) as { error: { code: string; message: string } };
  expect(body.error.code).toBe(code);
  expect(body.error.message.length).toBeGreaterThan(0);
}

test.describe("HTTP API contract", () => {
  test.afterAll(async ({ api }) => {
    await cleanupPrefix(api, P);
  });

  test("the snapshot is complete, stable and changes on a write", async ({ api }) => {
    const before = await graph(api);
    expect(Array.isArray(before.notes)).toBe(true);
    expect(Array.isArray(before.relations)).toBe(true);
    expect(Array.isArray(before.attachments)).toBe(true);
    expect(Array.isArray(before.attachment_links)).toBe(true);
    expect(Array.isArray(before.canvas_nodes)).toBe(true);
    expect(before.etag).toMatch(/^[0-9a-f]{16}$/);
    expect((await graph(api)).etag).toBe(before.etag);

    const note = await createNote(api, { title: `${P} snapshot` });
    await setPositions(api, [{ id: note.id, x: 12, y: -34 }]);

    const after = await graph(api);
    expect(after.etag).not.toBe(before.etag);
    expect(after.canvas_nodes.find((n) => n.id === note.id)?.x).toBe(12);
  });

  test("note create/update validates and trims", async ({ api }) => {
    const created = await createNote(api, { title: `  ${P} padded  ` });
    expect(created.title).toBe(`${P} padded`);
    expect(created.type).toBe("info");
    expect(created.privacy).toBe("public");
    expect(created.body).toBeUndefined();
    expect(created.tags).toBeUndefined();

    const patched = await api.patch(`/api/v1/notes/${created.id}`, {
      data: { title: `${P} patched`, body: "body text" },
    });
    expect(patched.status()).toBe(200);
    expect(((await patched.json()) as Note).title).toBe(`${P} patched`);

    await apiError(
      await api.patch(`/api/v1/notes/${created.id}`, { data: { title: "   " } }),
      400,
      "empty_title",
    );
    await apiError(
      await api.post("/api/v1/notes", { data: { type: "bogus", title: `${P} bad` } }),
      400,
      "invalid_note_type",
    );
    await apiError(await api.get("/api/v1/notes/does-not-exist"), 404, "not_found");
  });

  test("relation validation uses stable error codes", async ({ api }) => {
    const a = await createNote(api, { title: `${P} rel-a` });
    const b = await createNote(api, { title: `${P} rel-b` });

    await apiError(
      await api.put("/api/v1/relations", { data: { from: a.id, to: a.id, kind: "part_of" } }),
      409,
      "self_relation",
    );
    await apiError(
      await api.put("/api/v1/relations", { data: { from: a.id, to: b.id, kind: "blocks" } }),
      400,
      "derived_relation",
    );
    await apiError(
      await api.put("/api/v1/relations", { data: { from: a.id, to: b.id, kind: "nonsense" } }),
      400,
      "invalid_relation",
    );

    await addRelation(api, a.id, b.id, "part_of");
    await apiError(
      await api.put("/api/v1/relations", { data: { from: a.id, to: b.id, kind: "part_of" } }),
      409,
      "duplicate_relation",
    );
    await apiError(
      await api.put("/api/v1/relations", { data: { from: b.id, to: a.id, kind: "part_of" } }),
      409,
      "cycle",
    );
  });

  test("list filters, soft delete, include_deleted and restore with relations", async ({ api }) => {
    const task = await createNote(api, {
      title: `${P} filter-task`,
      type: "task",
      tags: ["alpha"],
    });
    const info = await createNote(api, { title: `${P} filter-info`, tags: ["beta"] });
    const parent = await createNote(api, { title: `${P} filter-parent` });
    const child = await createNote(api, { title: `${P} filter-child` });
    await addRelation(api, child.id, parent.id, "part_of");

    const byType = (await (await api.get("/api/v1/notes?type=task")).json()) as {
      notes: Note[];
    };
    expect(byType.notes.some((n) => n.id === task.id)).toBe(true);
    expect(byType.notes.some((n) => n.id === info.id)).toBe(false);

    const byTag = (await (await api.get("/api/v1/notes?tag=alpha")).json()) as {
      notes: Note[];
    };
    expect(byTag.notes.some((n) => n.id === task.id)).toBe(true);

    expect((await api.delete(`/api/v1/notes/${child.id}`)).status()).toBe(204);
    const live = (await (await api.get("/api/v1/notes")).json()) as { notes: Note[] };
    expect(live.notes.some((n) => n.id === child.id)).toBe(false);
    const all = (await (await api.get("/api/v1/notes?include_deleted=true")).json()) as {
      notes: Note[];
    };
    expect(all.notes.find((n) => n.id === child.id)?.deleted_at).toBeTruthy();

    const withDeleted = await graph(api, true);
    expect(
      withDeleted.relations.some(
        (r: Relation) => r.from === child.id && r.to === parent.id && r.kind === "part_of",
      ),
    ).toBe(true);

    expect((await api.get(`/api/v1/notes/${child.id}`)).status()).toBe(200);
    const restored = await api.post(`/api/v1/notes/${child.id}/restore`);
    expect(restored.status()).toBe(200);
    expect(((await restored.json()) as Note).deleted_at).toBeUndefined();
    const after = (await (await api.get("/api/v1/notes")).json()) as { notes: Note[] };
    expect(after.notes.some((n) => n.id === child.id)).toBe(true);
  });

  test("full-text search validates the query and ranks title/body matches", async ({ api }) => {
    const word = `zebra${Date.now().toString(36)}`;
    const note = await createNote(api, {
      title: `${P} searchable`,
      body: `A distinctive ${word} inside the body`,
      tags: ["searchtag"],
    });

    const res = await api.get(`/api/v1/search?q=${encodeURIComponent(word)}`);
    expect(res.status()).toBe(200);
    const result = (await res.json()) as {
      query: string;
      hits: { note: Note; score: number; fields: string[] }[];
    };
    const hit = result.hits.find((h) => h.note.id === note.id);
    expect(hit).toBeTruthy();
    expect(hit!.score).toBeGreaterThan(0);
    expect(hit!.fields).toContain("body");

    await apiError(await api.get("/api/v1/search?q="), 400, "invalid_search_query");
    await apiError(
      await api.get(`/api/v1/search?q=${word}&type=bogus`),
      400,
      "invalid_note_type",
    );
  });

  test("/now ranks actionable tasks, explains exclusions and never writes", async ({ api }) => {
    const ready = await createNote(api, { title: `${P} ready-task`, type: "task" });
    const blocker = await createNote(api, { title: `${P} blocker-task`, type: "task" });
    const blocked = await createNote(api, { title: `${P} blocked-task`, type: "task" });
    await addRelation(api, blocked.id, blocker.id, "depends_on");

    const before = (await graph(api)).etag;
    const res = await api.get("/api/v1/now");
    expect(res.status()).toBe(200);
    const now = (await res.json()) as {
      candidates: { note: Note; score: { total: number }; reasons: string[] }[];
      excluded: { note: Note; reason: string }[];
      generated_at: string;
    };

    const candidate = now.candidates.find((c) => c.note.id === ready.id);
    expect(candidate).toBeTruthy();
    expect(candidate!.reasons.length).toBeGreaterThan(0);
    expect(candidate!.score.total).toBeGreaterThan(0);

    const excluded = now.excluded.find((e) => e.note.id === blocked.id);
    expect(excluded?.reason).toBe("blocked");
    expect(now.generated_at).toBeTruthy();
    expect((await graph(api)).etag).toBe(before);
  });

  test("AI context prunes by privacy tier", async ({ api }) => {
    const pub = await createNote(api, { title: `${P} public-note`, privacy: "public" });
    const local = await createNote(api, { title: `${P} local-note`, privacy: "local-ai" });
    const cloudBlocked = await createNote(api, {
      title: `${P} cloud-forbidden`,
      privacy: "cloud-forbidden",
    });

    const localCtx = (await (await api.get("/api/v1/ai/context?tier=local")).json()) as {
      tier: string;
      notes: Note[];
    };
    expect(localCtx.tier).toBe("local");
    const localIds = localCtx.notes.map((n) => n.id);
    expect(localIds).toContain(pub.id);
    expect(localIds).toContain(local.id);
    expect(localIds).not.toContain(cloudBlocked.id);

    const cloudCtx = (await (await api.get("/api/v1/ai/context?tier=cloud")).json()) as {
      notes: Note[];
    };
    const cloudIds = cloudCtx.notes.map((n) => n.id);
    expect(cloudIds).toContain(pub.id);
    expect(cloudIds).not.toContain(local.id);
    expect(cloudIds).not.toContain(cloudBlocked.id);

    await apiError(await api.get("/api/v1/ai/context?tier=quantum"), 400, "invalid_ai_tier");
  });

  test("attachment bytes support Range, deletion hides them, GC reports", async ({ api }) => {
    const note = await createNote(api, { title: `${P} range-owner` });
    const attachment = await uploadFile(api, note.id, textFile(`${P}-range.txt`, "0123456789"));

    const ranged = await api.get(`/api/v1/attachments/${attachment.id}/content`, {
      headers: { Range: "bytes=0-4" },
    });
    expect(ranged.status()).toBe(206);
    expect(ranged.headers()["content-range"] ?? "").toContain("bytes 0-4/");
    expect((await ranged.body()).toString()).toBe("01234");

    expect((await api.delete(`/api/v1/attachments/${attachment.id}`)).status()).toBe(204);
    await apiError(
      await api.get(`/api/v1/attachments/${attachment.id}/content`),
      404,
      "not_found",
    );

    const gc = await api.post("/api/v1/admin/gc");
    expect(gc.status()).toBe(200);
    const report = (await gc.json()) as Record<string, number>;
    expect(typeof report.purged_attachments).toBe("number");
    expect(typeof report.deleted_blobs).toBe("number");
    expect(typeof report.freed_bytes).toBe("number");

    await apiError(
      await api.put("/api/v1/canvas/nodes", {
        data: { nodes: [{ kind: "bogus", id: note.id, x: 0, y: 0 }] },
      }),
      400,
      "invalid_canvas_node",
    );
  });

  test("the graph projection is reachable through the node-scoped endpoints", async ({ api }) => {    const parent = await createNote(api, { title: `${P} walk-parent` });
    const child = await createNote(api, { title: `${P} walk-child` });
    await addRelation(api, child.id, parent.id, "part_of");

    const roots = (await (await api.get("/api/v1/notes/roots")).json()) as { nodes: Note[] };
    expect(roots.nodes.some((n) => n.id === parent.id)).toBe(true);
    expect(roots.nodes.some((n) => n.id === child.id)).toBe(false);

    const kids = (await (
      await api.get(`/api/v1/notes/${parent.id}/children`)
    ).json()) as { nodes: Note[] };
    expect(kids.nodes.map((n) => n.id)).toContain(child.id);

    const parents = (await (
      await api.get(`/api/v1/notes/${child.id}/parents`)
    ).json()) as { nodes: Note[] };
    expect(parents.nodes.map((n) => n.id)).toContain(parent.id);

    const scoped = (await (
      await api.get(`/api/v1/notes/${parent.id}/graph?depth=1`)
    ).json()) as { nodes: Note[]; edges: Relation[] };
    expect(scoped.nodes.map((n) => n.id)).toContain(child.id);
    expect(scoped.edges.length).toBeGreaterThan(0);
  });
});
