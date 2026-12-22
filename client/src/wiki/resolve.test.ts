import { describe, expect, test } from "vitest";
import type { Note } from "../api/types";
import { normalizeWikiTarget, resolveWikiTarget } from "./resolve";

function note(id: string, title: string, deleted = false): Note {
  return {
    id,
    type: "info",
    title,
    privacy: "public",
    created_at: "2026-10-01T00:00:00Z",
    updated_at: "2026-10-01T00:00:00Z",
    ...(deleted ? { deleted_at: "2026-10-02T00:00:00Z" } : {}),
  };
}

describe("wiki target resolution", () => {
  test("normalizes whitespace", () => {
    expect(normalizeWikiTarget("  My   Note  ")).toBe("My Note");
    expect(resolveWikiTarget("   ", [note("a", "A")]).status).toBe("missing");
  });

  test("prefers exact case and reports resolved note", () => {
    const notes = [note("a", "Target"), note("b", "target")];
    const resolution = resolveWikiTarget("Target", notes);
    expect(resolution.status).toBe("resolved");
    expect(resolution.note?.id).toBe("a");
    expect(resolveWikiTarget("target", notes).note?.id).toBe("b");
  });

  test("reports ambiguous duplicates sorted by id", () => {
    const notes = [note("b", "Dup"), note("a", "Dup"), note("c", "dup")];
    const resolution = resolveWikiTarget("DUP", notes);
    expect(resolution.status).toBe("ambiguous");
    expect(resolution.matches.map((n) => n.id)).toEqual(["a", "b", "c"]);
    expect(resolveWikiTarget("Dup", notes).status).toBe("ambiguous");
  });

  test("ignores deleted notes and reports missing", () => {
    expect(resolveWikiTarget("Gone", [note("g", "Gone", true)]).status).toBe("missing");
    expect(resolveWikiTarget("Missing", [note("a", "Other")]).matches).toEqual([]);
  });
});
