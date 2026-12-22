import { describe, expect, test, vi } from "vitest";
import { COMMANDS, commandEnabled, filterCommands, type CommandContext } from "./registry";

function context(overrides: Partial<CommandContext> = {}): CommandContext {
  const noop = () => {};
  return {
    hasSelection: false,
    hasNoteSelection: false,
    arrange: noop,
    fit: noop,
    center: noop,
    reload: noop,
    create: noop,
    rename: noop,
    editBody: noop,
    move: noop,
    deleteSelected: noop,
    undo: noop,
    search: noop,
    selectSubtree: noop,
    clearSelection: noop,
    togglePanel: noop,
    editTags: noop,
    relate: noop,
    togglePin: noop,
    editTask: noop,
    now: noop,
    chat: noop,
    backup: noop,
    backups: noop,
    reminders: noop,
    exportMarkdown: noop,
    exportJSON: noop,
    importArchive: noop,
    convertInfo: noop,
    goalNext: noop,
    execution: noop,
    help: noop,
    properties: noop,
    previewBody: noop,
    copyBody: noop,
    trash: noop,
    ...overrides,
  };
}

describe("command registry", () => {
  test("commands that need a note are disabled without one", () => {
    const idle = context();
    expect(commandEnabled(COMMANDS.find((c) => c.id === "rename")!, idle)).toBe(false);
    expect(commandEnabled(COMMANDS.find((c) => c.id === "delete")!, idle)).toBe(false);
    // Arranging and fitting never need a selection.
    expect(commandEnabled(COMMANDS.find((c) => c.id === "arrange")!, idle)).toBe(true);
  });

  test("note commands become available with a note selected", () => {
    const withNote = context({ hasSelection: true, hasNoteSelection: true });
    expect(commandEnabled(COMMANDS.find((c) => c.id === "body")!, withNote)).toBe(true);
    expect(commandEnabled(COMMANDS.find((c) => c.id === "copy-body")!, withNote)).toBe(true);
    expect(commandEnabled(COMMANDS.find((c) => c.id === "copy-body")!, context())).toBe(false);
    expect(filterCommands("rename", withNote).map((c) => c.id)).toEqual(["rename"]);
    expect(filterCommands("clipboard", withNote).map((c) => c.id)).toEqual(["copy-body"]);
    expect(filterCommands("open trash", withNote).map((c) => c.id)).toEqual(["trash"]);
  });

  test("filters by label, id and keywords, case-insensitively", () => {
    const ctx = context({ hasSelection: true, hasNoteSelection: true });
    expect(filterCommands("ARR", ctx).map((c) => c.id)).toEqual(["arrange", "pin"]);
    expect(filterCommands("zoom", ctx).map((c) => c.id)).toEqual(["fit"]);
    expect(filterCommands("new", ctx).map((c) => c.id)).toEqual([
      "new-child",
      "new-sibling",
      "new-root",
    ]);
    expect(filterCommands("zzz", ctx)).toEqual([]);
  });

  test("an empty query lists every enabled command, in registry order", () => {
    const ctx = context({ hasSelection: true, hasNoteSelection: true });
    const ids = filterCommands("", ctx).map((c) => c.id);
    const expected = COMMANDS.filter((c) => commandEnabled(c, ctx)).map((c) => c.id);
    expect(ids).toEqual(expected);
    expect(ids.length).toBe(COMMANDS.length);
  });

  test("running a command invokes exactly its handler", () => {
    const arrange = vi.fn();
    const undo = vi.fn();
    const ctx = context({ arrange, undo });
    COMMANDS.find((c) => c.id === "arrange")!.run(ctx);
    COMMANDS.find((c) => c.id === "undo")!.run(ctx);
    expect(arrange).toHaveBeenCalledOnce();
    expect(undo).toHaveBeenCalledOnce();
  });
});
