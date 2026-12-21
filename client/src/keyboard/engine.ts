// The Vim engine: a pure state machine mapping keys to commands. It knows
// nothing about the DOM, the graph or React — the hook feeds it keystrokes and
// executes the emitted commands. Text entry (rename, tags, search, palette)
// lives in inputs outside the engine, so there is exactly one text owner at a
// time and no hidden second mode.

export interface EngineState {
  /** Digits typed so far ("" = no count). */
  count: string;
  /** Multi-key prefix typed so far ("g", "z", "d"). */
  pending: string;
  /** Position mode: hjkl nudges selected nodes instead of navigating. */
  moveMode: boolean;
}

export type Direction = "h" | "j" | "k" | "l";

export type Command =
  | { type: "move"; direction: Direction; count: number }
  | { type: "first-root" }
  | { type: "last-root" }
  | { type: "center" }
  | { type: "arrange" }
  | { type: "fit" }
  | { type: "reload" }
  | { type: "open" }
  | { type: "close" }
  | { type: "toggle-panel" }
  | { type: "search-open" }
  | { type: "search-next"; count: number }
  | { type: "search-prev"; count: number }
  | { type: "edit-title" }
  | { type: "edit-body" }
  | { type: "create-sibling" }
  | { type: "create-root" }
  | { type: "create-child" }
  | { type: "delete" }
  | { type: "move-note" }
  | { type: "undo" }
  | { type: "command-open" }
  | { type: "select-subtree" }
  | { type: "edit-tags" }
  | { type: "relate" }
  | { type: "relate-kind"; kind: "part_of" | "depends_on" | "related_to" | "derived_from" }
  | { type: "convert-to-info" }
  | { type: "goal-next" }
  | { type: "execution-toggle" }
  | { type: "execution-defer" }
  | { type: "execution-cancel" }
  | { type: "toggle-pin" }
  | { type: "edit-task" }
  | { type: "now-open" }
  | { type: "backup" }
  | { type: "nudge"; direction: Direction; step: number }
  | { type: "move-mode"; enabled: boolean }
  | { type: "zoom-in" }
  | { type: "zoom-out" }
  | { type: "zoom-reset" }
  | { type: "pan"; dx: number; dy: number }
  | { type: "help" }
  | { type: "properties" }
  | { type: "preview-body" }
  | { type: "copy-body" }
  | { type: "trash-open" };

export interface ReduceResult {
  state: EngineState;
  commands: Command[];
}

export function initialEngineState(): EngineState {
  return { count: "", pending: "", moveMode: false };
}

function parseCount(count: string): number {
  if (!count) return 1;
  const n = Number.parseInt(count, 10);
  return Number.isFinite(n) && n > 0 ? n : 1;
}

// reset clears the transient parts of normal mode (count and prefix).
function reset(state: EngineState): EngineState {
  return { ...state, count: "", pending: "" };
}

export function reduce(state: EngineState, key: string): ReduceResult {
  if (state.moveMode) return reduceMove(state, key);

  // A leading 0 resets the zoom; after another digit it is part of the count.
  if (key === "0" && state.count === "") {
    return { state: reset(state), commands: [{ type: "zoom-reset" }] };
  }

  // Digits build a count. A leading zero is not a count on its own.
  if (key.length === 1 && key >= "0" && key <= "9") {
    if (key === "0" && state.count === "") return { state, commands: [] };
    if (state.count.length >= 4) return { state, commands: [] };
    return { state: { ...state, count: state.count + key, pending: "" }, commands: [] };
  }

  const count = parseCount(state.count);

  // Resolve a pending multi-key prefix first.
  if (state.pending === "g") {
    if (key === "g") return { state: reset(state), commands: [{ type: "first-root" }] };
    if (key === "p") {
      return { state: reset(state), commands: [{ type: "relate-kind", kind: "part_of" }] };
    }
    if (key === "d") {
      return { state: reset(state), commands: [{ type: "relate-kind", kind: "depends_on" }] };
    }
    if (key === "r") {
      return { state: reset(state), commands: [{ type: "relate-kind", kind: "related_to" }] };
    }
    if (key === "f") {
      return { state: reset(state), commands: [{ type: "relate-kind", kind: "derived_from" }] };
    }
    if (key === "i") {
      return { state: reset(state), commands: [{ type: "convert-to-info" }] };
    }
    if (key === "n") {
      return { state: reset(state), commands: [{ type: "goal-next" }] };
    }
    return { state: reset(state), commands: [] };
  }
  if (state.pending === "z") {
    if (key === "z") return { state: reset(state), commands: [{ type: "center" }] };
    return { state: reset(state), commands: [] };
  }
  if (state.pending === "d") {
    if (key === "d") return { state: reset(state), commands: [{ type: "delete" }] };
    return { state: reset(state), commands: [] };
  }

  switch (key) {
    case "h":
    case "j":
    case "k":
    case "l":
      return {
        state: reset(state),
        commands: [{ type: "move", direction: key, count }],
      };
    case "g":
    case "z":
    case "d":
      return { state: { ...state, pending: key, count: "" }, commands: [] };
    case "G":
      return { state: reset(state), commands: [{ type: "last-root" }] };
    case "ctrl-a":
      return { state: reset(state), commands: [{ type: "arrange" }] };
    case "ctrl-y":
      return { state: reset(state), commands: [{ type: "copy-body" }] };
    case "f":
      return { state: reset(state), commands: [{ type: "fit" }] };
    case "R":
      return { state: reset(state), commands: [{ type: "reload" }] };
    case " ":
      return { state: reset(state), commands: [{ type: "toggle-panel" }] };
    case "Enter":
      return { state: reset(state), commands: [{ type: "open" }] };
    case "Escape":
      return { state: reset(state), commands: [{ type: "close" }] };
    case "/":
      return { state: reset(state), commands: [{ type: "search-open" }] };
    case "n":
      return { state: reset(state), commands: [{ type: "search-next", count }] };
    case "N":
      return { state: reset(state), commands: [{ type: "search-prev", count }] };
    case "i":
      return { state: reset(state), commands: [{ type: "edit-title" }] };
    case "e":
      return { state: reset(state), commands: [{ type: "edit-body" }] };
    case "o":
      return { state: reset(state), commands: [{ type: "create-sibling" }] };
    case "O":
      return { state: reset(state), commands: [{ type: "create-root" }] };
    case "Tab":
      return { state: reset(state), commands: [{ type: "create-child" }] };
    case "m":
      return { state: reset(state), commands: [{ type: "move-note" }] };
    case "t":
      return { state: reset(state), commands: [{ type: "edit-tags" }] };
    case "L":
      return { state: reset(state), commands: [{ type: "relate" }] };
    case "M":
      return {
        state: { ...reset(state), moveMode: true },
        commands: [{ type: "move-mode", enabled: true }],
      };
    case "u":
      return { state: reset(state), commands: [{ type: "undo" }] };
    case "S":
      return { state: reset(state), commands: [{ type: "toggle-pin" }] };
    case "a":
      return { state: reset(state), commands: [{ type: "edit-task" }] };
    case "x":
      return { state: reset(state), commands: [{ type: "execution-toggle" }] };
    case "X":
      return { state: reset(state), commands: [{ type: "execution-defer" }] };
    case "C":
      return { state: reset(state), commands: [{ type: "execution-cancel" }] };
    case "W":
      return { state: reset(state), commands: [{ type: "now-open" }] };
    case "B":
      return { state: reset(state), commands: [{ type: "backup" }] };
    case "T":
      return { state: reset(state), commands: [{ type: "trash-open" }] };
    case ":":
      return { state: reset(state), commands: [{ type: "command-open" }] };
    case "V":
      return { state: reset(state), commands: [{ type: "select-subtree" }] };
    case "+":
    case "=":
      return { state: reset(state), commands: [{ type: "zoom-in" }] };
    case "-":
      return { state: reset(state), commands: [{ type: "zoom-out" }] };
    case "ArrowLeft":
      return { state: reset(state), commands: [{ type: "pan", dx: 80, dy: 0 }] };
    case "ArrowRight":
      return { state: reset(state), commands: [{ type: "pan", dx: -80, dy: 0 }] };
    case "ArrowUp":
      return { state: reset(state), commands: [{ type: "pan", dx: 0, dy: 80 }] };
    case "ArrowDown":
      return { state: reset(state), commands: [{ type: "pan", dx: 0, dy: -80 }] };
    case "?":
      return { state: reset(state), commands: [{ type: "help" }] };
    case "P":
      return { state: reset(state), commands: [{ type: "properties" }] };
    case "p":
      return { state: reset(state), commands: [{ type: "preview-body" }] };
    default:
      return { state: reset(state), commands: [] };
  }
}

// Position mode: hjkl nudges the selection by 24px (HJKL by 120px), counts
// multiply the step. Only M, Esc, digits and the eight nudge keys are active;
// everything else is ignored so a misplaced key never deletes or renames.
const NUDGE_STEP = 24;
const NUDGE_BIG_STEP = 120;

function reduceMove(state: EngineState, key: string): ReduceResult {
  if (key.length === 1 && key >= "0" && key <= "9") {
    if (key === "0" && state.count === "") return { state, commands: [] };
    if (state.count.length >= 4) return { state, commands: [] };
    return { state: { ...state, count: state.count + key, pending: "" }, commands: [] };
  }

  if (key === "M" || key === "Escape") {
    return {
      state: { count: "", pending: "", moveMode: false },
      commands: [{ type: "move-mode", enabled: false }],
    };
  }

  const count = parseCount(state.count);
  const lower = key.toLowerCase();
  if (lower === "h" || lower === "j" || lower === "k" || lower === "l") {
    const big = key === key.toUpperCase();
    return {
      state: { ...state, count: "", pending: "" },
      commands: [
        {
          type: "nudge",
          direction: lower as Direction,
          step: (big ? NUDGE_BIG_STEP : NUDGE_STEP) * count,
        },
      ],
    };
  }

  return { state: { ...state, count: "", pending: "" }, commands: [] };
}
