// The Vim engine: a pure state machine mapping keys to commands. It knows
// nothing about the DOM, the graph or React — the hook feeds it keystrokes and
// executes the emitted commands. Mode vocabulary is fixed now (search) so the
// insert/editing modes of the next stage slot in without changing the shape.

export type EngineMode = "normal" | "search";

export interface EngineState {
  mode: EngineMode;
  /** Digits typed so far ("" = no count). */
  count: string;
  /** Multi-key prefix typed so far ("g", "z"). */
  pending: string;
  /** Live search query (search mode). */
  query: string;
  /** Last committed search query, reused by n/N. */
  lastQuery: string;
}

export type Direction = "h" | "j" | "k" | "l";

export type Command =
  | { type: "move"; direction: Direction; count: number }
  | { type: "first-root" }
  | { type: "last-root" }
  | { type: "center" }
  | { type: "arrange" }
  | { type: "fit" }
  | { type: "open" }
  | { type: "close" }
  | { type: "search-open" }
  | { type: "search-input"; query: string }
  | { type: "search-commit" }
  | { type: "search-cancel" }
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
  | { type: "select-subtree" };

export interface ReduceResult {
  state: EngineState;
  commands: Command[];
}

export function initialEngineState(): EngineState {
  return { mode: "normal", count: "", pending: "", query: "", lastQuery: "" };
}

export function reduce(state: EngineState, key: string): ReduceResult {
  return state.mode === "search" ? reduceSearch(state, key) : reduceNormal(state, key);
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

function reduceNormal(state: EngineState, key: string): ReduceResult {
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
    case "u":
      return { state: reset(state), commands: [{ type: "undo" }] };
    case ":":
      return { state: reset(state), commands: [{ type: "command-open" }] };
    case "V":
      return { state: reset(state), commands: [{ type: "select-subtree" }] };
    case "G":
      return { state: reset(state), commands: [{ type: "last-root" }] };
    case "a":
      return { state: reset(state), commands: [{ type: "arrange" }] };
    case "f":
      return { state: reset(state), commands: [{ type: "fit" }] };
    case "Enter":
      return { state: reset(state), commands: [{ type: "open" }] };
    case "Escape":
      return { state: reset(state), commands: [{ type: "close" }] };
    case "/":
      return {
        state: { ...state, mode: "search", count: "", pending: "", query: "" },
        commands: [{ type: "search-open" }],
      };
    case "n":
      return { state: reset(state), commands: [{ type: "search-next", count }] };
    case "N":
      return { state: reset(state), commands: [{ type: "search-prev", count }] };
    default:
      return { state: reset(state), commands: [] };
  }
}

function reduceSearch(state: EngineState, key: string): ReduceResult {
  switch (key) {
    case "Escape":
      return {
        state: { ...state, mode: "normal", query: "", count: "", pending: "" },
        commands: [{ type: "search-cancel" }],
      };
    case "Enter":
      return {
        state: { ...state, mode: "normal", lastQuery: state.query, query: "", count: "", pending: "" },
        commands: [{ type: "search-commit" }],
      };
    case "Backspace":
    case "Delete": {
      const query = state.query.slice(0, -1);
      return { state: { ...state, query }, commands: [{ type: "search-input", query }] };
    }
    case "Tab":
    case "ArrowLeft":
    case "ArrowRight":
    case "ArrowUp":
    case "ArrowDown":
      return { state, commands: [] };
    default:
      // Printable text (including multi-character input events) is literal.
      if (key.length === 0) return { state, commands: [] };
      return {
        state: { ...state, query: state.query + key },
        commands: [{ type: "search-input", query: state.query + key }],
      };
  }
}
