import { useCallback, useEffect, useRef, useState } from "react";
import type { Vec } from "../canvas/viewport";
import type { GraphIndex } from "../model/graph";
import { isEditableTarget } from "./editable";
import { initialEngineState, reduce, type Command, type EngineState } from "./engine";
import { navNodes, nextInDirection, rootNodeKeys } from "./navigate";
import { cycleMatch, filterNodes, searchableNodes } from "./search";

export interface SearchState {
  open: boolean;
  query: string;
  matches: string[];
  active: string | null;
}

export interface VimContext {
  index: GraphIndex | null;
  positions: Map<string, Vec>;
  selected: string | null;
}

export interface VimHandlers {
  onSelect: (key: string | null) => void;
  onCenter: (key: string) => void;
  onArrange: () => void;
  onFit: () => void;
  onClose: () => void;
  onRename: (selected: string | null) => void;
  onEditBody: (selected: string | null) => void;
  onCreate: (mode: "sibling" | "child" | "root", selected: string | null) => void;
  onDelete: (selected: string | null) => void;
  onMove: (selected: string | null) => void;
  onUndo: () => void;
  onCommand: () => void;
  onSelectSubtree: () => void;
}

export interface VimKeyboard {
  engine: EngineState;
  search: SearchState;
  /** Opens search from outside the key engine (command palette). */
  openSearch: () => void;
}

const closedSearch: SearchState = { open: false, query: "", matches: [], active: null };

// useVimKeyboard binds the pure engine to the window. Priority is fixed:
// an open MUI modal owns every key, editable fields own their keys, and only
// then does the engine see the event. Key state lives in refs so the listener
// is registered once and never goes stale.
export function useVimKeyboard(context: VimContext, handlers: VimHandlers): VimKeyboard {
  const [engine, setEngineState] = useState<EngineState>(initialEngineState);
  const [search, setSearchState] = useState<SearchState>(closedSearch);

  const ctxRef = useRef(context);
  ctxRef.current = context;
  const handlersRef = useRef(handlers);
  handlersRef.current = handlers;
  const engineRef = useRef(engine);
  const searchRef = useRef(search);
  const originRef = useRef<string | null>(null);

  const setEngine = (next: EngineState) => {
    engineRef.current = next;
    setEngineState(next);
  };
  const setSearch = (next: SearchState) => {
    searchRef.current = next;
    setSearchState(next);
  };

  // Search is engine-driven for "/", but the palette can open it directly.
  const openSearch = useCallback(() => {
    originRef.current = ctxRef.current.selected;
    setEngine({ ...engineRef.current, mode: "search", query: "", count: "", pending: "" });
    setSearch({ open: true, query: "", matches: [], active: ctxRef.current.selected });
    // eslint-disable-next-line react-hooks/exhaustive-deps -- stable setters
  }, []);

  useEffect(() => {
    const matchesFor = (query: string): string[] => {
      const { index } = ctxRef.current;
      return index ? filterNodes(searchableNodes(index), query) : [];
    };

    const run = (command: Command, state: EngineState) => {
      const ctx = ctxRef.current;
      const h = handlersRef.current;

      switch (command.type) {
        case "move": {
          // With nothing selected, the first move establishes a starting
          // point at the first root instead of doing nothing.
          if (!ctx.selected) {
            const roots = ctx.index ? rootNodeKeys(ctx.index, ctx.positions) : [];
            if (roots[0]) h.onSelect(roots[0]);
            break;
          }
          const nodes = ctx.index ? navNodes(ctx.index, ctx.positions) : [];
          let current = ctx.selected;
          for (let i = 0; i < command.count; i++) {
            const next = current ? nextInDirection(nodes, current, command.direction) : null;
            if (!next) break;
            current = next;
          }
          if (current !== ctx.selected) h.onSelect(current);
          break;
        }
        case "first-root":
        case "last-root": {
          if (!ctx.index) break;
          const roots = rootNodeKeys(ctx.index, ctx.positions);
          const target = command.type === "first-root" ? roots[0] : roots[roots.length - 1];
          if (target) h.onSelect(target);
          break;
        }
        case "center":
        case "open":
          // Enter and zz both focus the selection: keep it centred on screen.
          if (ctx.selected) h.onCenter(ctx.selected);
          break;
        case "close":
          h.onClose();
          break;
        case "arrange":
          h.onArrange();
          break;
        case "fit":
          h.onFit();
          break;
        case "search-open":
          originRef.current = ctx.selected;
          setSearch({ open: true, query: "", matches: [], active: ctx.selected });
          break;
        case "search-input": {
          const matches = matchesFor(command.query);
          const active = matches[0] ?? null;
          setSearch({ open: true, query: command.query, matches, active });
          if (active) h.onSelect(active);
          else if (command.query === "" && originRef.current) h.onSelect(originRef.current);
          break;
        }
        case "search-commit": {
          const current = searchRef.current;
          if (current.matches.length === 0) {
            h.onSelect(originRef.current);
            setSearch(closedSearch);
          } else {
            // Keep the match list for a short "3/7" indicator.
            setSearch({ ...current, open: false, query: "" });
          }
          originRef.current = null;
          break;
        }
        case "search-cancel":
          h.onSelect(originRef.current);
          originRef.current = null;
          setSearch(closedSearch);
          break;
        case "search-next":
        case "search-prev": {
          const matches = matchesFor(state.lastQuery);
          const delta = command.type === "search-next" ? command.count : -command.count;
          const target = cycleMatch(matches, ctx.selected, delta);
          if (target) h.onSelect(target);
          setSearch({ open: false, query: "", matches, active: target });
          break;
        }
        case "edit-title":
          h.onRename(ctx.selected);
          break;
        case "edit-body":
          h.onEditBody(ctx.selected);
          break;
        case "create-sibling":
          h.onCreate("sibling", ctx.selected);
          break;
        case "create-child":
          h.onCreate("child", ctx.selected);
          break;
        case "create-root":
          h.onCreate("root", ctx.selected);
          break;
        case "delete":
          h.onDelete(ctx.selected);
          break;
        case "move-note":
          h.onMove(ctx.selected);
          break;
        case "undo":
          h.onUndo();
          break;
        case "command-open":
          h.onCommand();
          break;
        case "select-subtree":
          h.onSelectSubtree();
          break;
      }
    };

    const onKeyDown = (event: KeyboardEvent) => {
      if (event.defaultPrevented) return;
      if (document.querySelector(".MuiModal-root")) return;
      if (isEditableTarget(event.target)) return;

      const before = engineRef.current;
      // Ctrl/Cmd+P is a palette alias, so it works on layouts without ":".
      const alias =
        before.mode === "normal" && (event.ctrlKey || event.metaKey) && event.key.toLowerCase() === "p";
      const { state, commands } = reduce(before, alias ? ":" : event.key);
      if (commands.length === 0 && state === before) return;

      event.preventDefault();
      setEngine(state);
      for (const command of commands) run(command, state);
    };

    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, []);

  return { engine, search, openSearch };
}
