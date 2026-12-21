import { describe, expect, test } from "vitest";
import { initialEngineState, reduce, type Command } from "./engine";

function run(keys: string[]): { commands: Command[]; state: ReturnType<typeof initialEngineState> } {
  let state = initialEngineState();
  const commands: Command[] = [];
  for (const key of keys) {
    const result = reduce(state, key);
    state = result.state;
    commands.push(...result.commands);
  }
  return { commands, state };
}

describe("vim engine — normal mode", () => {
  test("hjkl move one step by default", () => {
    for (const dir of ["h", "j", "k", "l"] as const) {
      const { commands, state } = run([dir]);
      expect(commands).toEqual([{ type: "move", direction: dir, count: 1 }]);
      expect(state.count).toBe("");
    }
  });

  test("digits accumulate into a count and reset after the command", () => {
    const { commands, state } = run(["3", "j"]);
    expect(commands).toEqual([{ type: "move", direction: "j", count: 3 }]);
    expect(state.count).toBe("");
  });

  test("a leading zero resets the zoom, later zeros are part of the count", () => {
    expect(run(["0"]).commands).toEqual([{ type: "zoom-reset" }]);
    expect(run(["1", "0", "j"]).commands).toEqual([{ type: "move", direction: "j", count: 10 }]);
  });

  test("gg emits first-root and clears the pending prefix", () => {
    const { commands, state } = run(["g", "g"]);
    expect(commands).toEqual([{ type: "first-root" }]);
    expect(state.pending).toBe("");
  });

  test("a stray key after g resets the prefix without a command", () => {
    const { commands, state } = run(["g", "x"]);
    expect(commands).toEqual([]);
    expect(state.pending).toBe("");
  });

  test("zz centres the selection", () => {
    expect(run(["z", "z"]).commands).toEqual([{ type: "center" }]);
  });

  test("G jumps to the last root", () => {
    expect(run(["G"]).commands).toEqual([{ type: "last-root" }]);
  });

  test("S toggles the position pin", () => {
    expect(run(["S"]).commands).toEqual([{ type: "toggle-pin" }]);
  });

  test("a edits task attributes and W opens the now projection", () => {
    expect(run(["a"]).commands).toEqual([{ type: "edit-task" }]);
    expect(run(["W"]).commands).toEqual([{ type: "now-open" }]);
    expect(run(["B"]).commands).toEqual([{ type: "backup" }]);
  });

  test("g-prefixed relation shortcuts pick a kind", () => {
    expect(run(["g", "p"]).commands).toEqual([{ type: "relate-kind", kind: "part_of" }]);
    expect(run(["g", "d"]).commands).toEqual([{ type: "relate-kind", kind: "depends_on" }]);
    expect(run(["g", "r"]).commands).toEqual([{ type: "relate-kind", kind: "related_to" }]);
    expect(run(["g", "f"]).commands).toEqual([{ type: "relate-kind", kind: "derived_from" }]);
  });

  test("g i converts a task to info and g n asks for the goal's next action", () => {
    expect(run(["g", "i"]).commands).toEqual([{ type: "convert-to-info" }]);
    expect(run(["g", "n"]).commands).toEqual([{ type: "goal-next" }]);
  });

  test("execution shortcuts", () => {
    expect(run(["x"]).commands).toEqual([{ type: "execution-toggle" }]);
    expect(run(["X"]).commands).toEqual([{ type: "execution-defer" }]);
    expect(run(["C"]).commands).toEqual([{ type: "execution-cancel" }]);
  });

  test("Ctrl+a arranges; plain a edits task attributes", () => {
    expect(run(["ctrl-a"]).commands).toEqual([{ type: "arrange" }]);
    expect(run(["a"]).commands).toEqual([{ type: "edit-task" }]);
  });

  test("Ctrl+y copies the selected note body", () => {
    expect(run(["ctrl-y"]).commands).toEqual([{ type: "copy-body" }]);
  });

  test("f, R, Enter, Space and Escape map to commands", () => {
    expect(run(["f"]).commands).toEqual([{ type: "fit" }]);
    expect(run(["R"]).commands).toEqual([{ type: "reload" }]);
    expect(run(["Enter"]).commands).toEqual([{ type: "open" }]);
    expect(run([" "]).commands).toEqual([{ type: "toggle-panel" }]);
    expect(run(["Escape"]).commands).toEqual([{ type: "close" }]);
  });

  test("Escape clears a pending count", () => {
    const { state } = run(["3", "Escape"]);
    expect(state.count).toBe("");
  });

  test("unknown keys produce nothing", () => {
    expect(run(["q", "~", "%"]).commands).toEqual([]);
  });

  test("/ opens search, n/N step matches", () => {
    expect(run(["/"]).commands).toEqual([{ type: "search-open" }]);
    expect(run(["3", "n"]).commands).toEqual([{ type: "search-next", count: 3 }]);
    expect(run(["N"]).commands).toEqual([{ type: "search-prev", count: 1 }]);
  });

  test(": opens the command palette", () => {
    expect(run([":"]).commands).toEqual([{ type: "command-open" }]);
  });

  test("V selects the current subtree", () => {
    expect(run(["V"]).commands).toEqual([{ type: "select-subtree" }]);
  });

  test("zoom and pan binds", () => {
    expect(run(["+"]).commands).toEqual([{ type: "zoom-in" }]);
    expect(run(["="]).commands).toEqual([{ type: "zoom-in" }]);
    expect(run(["-"]).commands).toEqual([{ type: "zoom-out" }]);
    expect(run(["0"]).commands).toEqual([{ type: "zoom-reset" }]);
    expect(run(["ArrowLeft"]).commands).toEqual([{ type: "pan", dx: 80, dy: 0 }]);
    expect(run(["ArrowRight"]).commands).toEqual([{ type: "pan", dx: -80, dy: 0 }]);
    expect(run(["ArrowUp"]).commands).toEqual([{ type: "pan", dx: 0, dy: 80 }]);
    expect(run(["ArrowDown"]).commands).toEqual([{ type: "pan", dx: 0, dy: -80 }]);
  });

  test("? opens help", () => {
    expect(run(["?"]).commands).toEqual([{ type: "help" }]);
  });

  test("T opens the trash view", () => {
    expect(run(["T"]).commands).toEqual([{ type: "trash-open" }]);
  });

  test("P opens note properties and p previews the body", () => {
    expect(run(["P"]).commands).toEqual([{ type: "properties" }]);
    expect(run(["p"]).commands).toEqual([{ type: "preview-body" }]);
  });
});

describe("vim engine — editing commands", () => {
  test("i and e open title/body editing", () => {
    expect(run(["i"]).commands).toEqual([{ type: "edit-title" }]);
    expect(run(["e"]).commands).toEqual([{ type: "edit-body" }]);
  });

  test("o, O and Tab create notes", () => {
    expect(run(["o"]).commands).toEqual([{ type: "create-sibling" }]);
    expect(run(["O"]).commands).toEqual([{ type: "create-root" }]);
    expect(run(["Tab"]).commands).toEqual([{ type: "create-child" }]);
  });

  test("m moves and u undoes", () => {
    expect(run(["m"]).commands).toEqual([{ type: "move-note" }]);
    expect(run(["u"]).commands).toEqual([{ type: "undo" }]);
  });

  test("dd deletes and clears the pending prefix", () => {
    const { commands, state } = run(["d", "d"]);
    expect(commands).toEqual([{ type: "delete" }]);
    expect(state.pending).toBe("");
  });

  test("d followed by another key resets without a command", () => {
    const { commands, state } = run(["d", "x"]);
    expect(commands).toEqual([]);
    expect(state.pending).toBe("");
  });

  test("t opens tags and L opens relate", () => {
    expect(run(["t"]).commands).toEqual([{ type: "edit-tags" }]);
    expect(run(["L"]).commands).toEqual([{ type: "relate" }]);
  });
});

describe("vim engine — move mode", () => {
  test("M enters the mode and hjkl nudges by 24px", () => {
    const { commands, state } = run(["M", "j"]);
    expect(commands).toEqual([
      { type: "move-mode", enabled: true },
      { type: "nudge", direction: "j", step: 24 },
    ]);
    expect(state.moveMode).toBe(true);
  });

  test("HJKL nudges by 120px", () => {
    const { commands } = run(["M", "H"]);
    expect(commands.at(-1)).toEqual({ type: "nudge", direction: "h", step: 120 });
  });

  test("counts multiply the nudge step", () => {
    expect(run(["M", "3", "j"]).commands.at(-1)).toEqual({
      type: "nudge",
      direction: "j",
      step: 72,
    });
    expect(run(["M", "2", "K"]).commands.at(-1)).toEqual({
      type: "nudge",
      direction: "k",
      step: 240,
    });
  });

  test("editing keys are ignored while moving", () => {
    const { commands } = run(["M", "d", "d", "x"]);
    expect(commands).toEqual([{ type: "move-mode", enabled: true }]);
  });

  test("Escape and M both exit without clearing the selection", () => {
    for (const exit of ["Escape", "M"]) {
      const { commands, state } = run(["M", exit]);
      expect(commands).toEqual([
        { type: "move-mode", enabled: true },
        { type: "move-mode", enabled: false },
      ]);
      expect(state.moveMode).toBe(false);
    }
  });
});
