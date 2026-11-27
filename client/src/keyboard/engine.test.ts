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

  test("a leading zero is ignored, later zeros are appended", () => {
    expect(run(["0", "j"]).commands).toEqual([{ type: "move", direction: "j", count: 1 }]);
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

  test("a, f, Enter and Escape map to commands", () => {
    expect(run(["a"]).commands).toEqual([{ type: "arrange" }]);
    expect(run(["f"]).commands).toEqual([{ type: "fit" }]);
    expect(run(["Enter"]).commands).toEqual([{ type: "open" }]);
    expect(run(["Escape"]).commands).toEqual([{ type: "close" }]);
  });

  test("Escape clears a pending count", () => {
    const { state } = run(["3", "Escape"]);
    expect(state.count).toBe("");
  });

  test("unknown keys produce nothing", () => {
    expect(run(["x", "q", "?"]).commands).toEqual([]);
  });

  test("colon opens the command palette", () => {
    expect(run([":"]).commands).toEqual([{ type: "command-open" }]);
  });

  test("V selects the current subtree", () => {
    expect(run(["V"]).commands).toEqual([{ type: "select-subtree" }]);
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
});

describe("vim engine — search mode", () => {
  test("slash opens search and typing edits the query without navigating", () => {
    const { commands, state } = run(["/", "v", "i", "m"]);
    expect(commands).toEqual([
      { type: "search-open" },
      { type: "search-input", query: "v" },
      { type: "search-input", query: "vi" },
      { type: "search-input", query: "vim" },
    ]);
    expect(state.mode).toBe("search");
    expect(state.query).toBe("vim");
  });

  test("Enter commits the search and remembers the query", () => {
    const { commands, state } = run(["/", "v", "im", "Enter"]);
    expect(commands.at(-1)).toEqual({ type: "search-commit" });
    expect(state.mode).toBe("normal");
    expect(state.lastQuery).toBe("vim");
  });

  test("n and N cycle matches with a count", () => {
    const { commands } = run(["3", "n"]);
    expect(commands).toEqual([{ type: "search-next", count: 3 }]);
    expect(run(["N"]).commands).toEqual([{ type: "search-prev", count: 1 }]);
  });

  test("Backspace edits the query", () => {
    const { commands } = run(["/", "a", "b", "Backspace"]);
    expect(commands.at(-1)).toEqual({ type: "search-input", query: "a" });
  });

  test("Escape cancels the search and returns to normal", () => {
    const { commands, state } = run(["/", "x", "Escape"]);
    expect(commands.at(-1)).toEqual({ type: "search-cancel" });
    expect(state.mode).toBe("normal");
    expect(state.query).toBe("");
  });

  test("navigation keys are text while searching", () => {
    const { commands } = run(["/", "j", "k"]);
    expect(commands.filter((c) => c.type === "move")).toEqual([]);
    expect(commands.at(-1)).toEqual({ type: "search-input", query: "jk" });
  });
});
