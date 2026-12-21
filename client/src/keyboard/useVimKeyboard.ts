import { useEffect, useRef, useState } from "react";
import type { Vec, Viewport } from "../canvas/viewport";
import type { GraphIndex } from "../model/graph";
import { isEditableTarget } from "./editable";
import { initialEngineState, reduce, type Command, type EngineState } from "./engine";
import { initialNodeKey, navNodes, nextInDirection, rootNodeKeys } from "./navigate";

export interface VimContext {
  index: GraphIndex | null;
  positions: Map<string, Vec>;
  selected: string | null;
  viewport: Viewport;
  size: { w: number; h: number };
  /** Width covered by the chat overlay; excluded from "visible" starts. */
  rightInset: number;
}

export interface VimHandlers {
  onSelect: (key: string | null) => void;
  onCenter: (key: string) => void;
  onArrange: () => void;
  onFit: () => void;
  onReload: () => void;
  onClose: () => void;
  onTogglePanel: () => void;
  onSearchOpen: () => void;
  onSearchStep: (delta: number) => void;
  onRename: (selected: string | null) => void;
  onEditBody: (selected: string | null) => void;
  onCreate: (mode: "sibling" | "child" | "root", selected: string | null) => void;
  onDelete: (selected: string | null) => void;
  onMove: (selected: string | null) => void;
  onUndo: () => void;
  onCommand: () => void;
  onSelectSubtree: () => void;
  onEditTags: (selected: string | null) => void;
  onRelate: (selected: string | null) => void;
  onRelateKind: (
    selected: string | null,
    kind: "part_of" | "depends_on" | "related_to" | "derived_from",
  ) => void;
  onTogglePin: () => void;
  onEditTask: (selected: string | null) => void;
  onNow: () => void;
  onBackup: () => void;
  onConvertInfo: (selected: string | null) => void;
  onGoalNext: (selected: string | null) => void;
  onExecution: (mode: "toggle" | "defer" | "cancel") => void;
  onNudge: (direction: "h" | "j" | "k" | "l", step: number) => void;
  onMoveMode: (enabled: boolean) => void;
  onZoom: (factor: number) => void;
  onZoomReset: () => void;
  onPan: (dx: number, dy: number) => void;
  onHelp: () => void;
  onProperties: (selected: string | null) => void;
  onPreviewBody: (selected: string | null) => void;
  onCopyBody: () => void;
  onTrash: () => void;
}

// useVimKeyboard binds the pure engine to the window. Priority is fixed:
// an open MUI modal owns every key, editable fields own their keys, and only
// then does the engine see the event. Key state lives in refs so the listener
// is registered once and never goes stale.
export function useVimKeyboard(context: VimContext, handlers: VimHandlers): { engine: EngineState } {
  const [engine, setEngineState] = useState<EngineState>(initialEngineState);

  const ctxRef = useRef(context);
  ctxRef.current = context;
  const handlersRef = useRef(handlers);
  handlersRef.current = handlers;
  const engineRef = useRef(engine);
  const setEngine = (next: EngineState) => {
    engineRef.current = next;
    setEngineState(next);
  };

  useEffect(() => {
    const run = (command: Command) => {
      const ctx = ctxRef.current;
      const h = handlersRef.current;

      switch (command.type) {
        case "move": {
          // With nothing selected, start from the visible node nearest the
          // centre — not from a root that may be far off-screen.
          if (!ctx.selected) {
            const start = ctx.index
              ? initialNodeKey(
                  ctx.index,
                  ctx.positions,
                  ctx.viewport,
                  ctx.size,
                  ctx.rightInset,
                )
              : null;
            if (start) h.onSelect(start);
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
          if (ctx.selected) h.onCenter(ctx.selected);
          break;
        case "close":
          h.onClose();
          break;
        case "toggle-panel":
          if (ctx.selected) h.onTogglePanel();
          break;
        case "arrange":
          h.onArrange();
          break;
        case "fit":
          h.onFit();
          break;
        case "reload":
          h.onReload();
          break;
        case "search-open":
          h.onSearchOpen();
          break;
        case "search-next":
          h.onSearchStep(command.count);
          break;
        case "search-prev":
          h.onSearchStep(-command.count);
          break;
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
          if (ctx.selected) h.onDelete(ctx.selected);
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
        case "edit-tags":
          h.onEditTags(ctx.selected);
          break;
        case "relate":
          h.onRelate(ctx.selected);
          break;
        case "relate-kind":
          h.onRelateKind(ctx.selected, command.kind);
          break;
        case "toggle-pin":
          h.onTogglePin();
          break;
        case "edit-task":
          h.onEditTask(ctx.selected);
          break;
        case "now-open":
          h.onNow();
          break;
        case "backup":
          h.onBackup();
          break;
        case "convert-to-info":
          h.onConvertInfo(ctx.selected);
          break;
        case "goal-next":
          h.onGoalNext(ctx.selected);
          break;
        case "execution-toggle":
          h.onExecution("toggle");
          break;
        case "execution-defer":
          h.onExecution("defer");
          break;
        case "execution-cancel":
          h.onExecution("cancel");
          break;
        case "nudge":
          h.onNudge(command.direction, command.step);
          break;
        case "move-mode":
          h.onMoveMode(command.enabled);
          break;
        case "zoom-in":
          h.onZoom(1.25);
          break;
        case "zoom-out":
          h.onZoom(0.8);
          break;
        case "zoom-reset":
          h.onZoomReset();
          break;
        case "pan":
          h.onPan(command.dx, command.dy);
          break;
        case "help":
          h.onHelp();
          break;
        case "properties":
          h.onProperties(ctx.selected);
          break;
        case "preview-body":
          h.onPreviewBody(ctx.selected);
          break;
        case "copy-body":
          h.onCopyBody();
          break;
        case "trash-open":
          h.onTrash();
          break;
      }
    };

    const onKeyDown = (event: KeyboardEvent) => {
      if (event.defaultPrevented) return;
      if (document.querySelector(".MuiModal-root")) return;
      if (isEditableTarget(event.target)) return;

      const before = engineRef.current;
      // Ctrl/Cmd+P is a palette alias (layouts without ":"); Ctrl/Cmd+A is
      // arrange, so plain "a" stays free.
      const mod = event.ctrlKey || event.metaKey;
      const lower = event.key.toLowerCase();
      const alias =
        mod && lower === "p"
          ? ":"
          : mod && lower === "a"
            ? "ctrl-a"
            : mod && lower === "y"
              ? "ctrl-y"
              : event.key;
      const { state, commands } = reduce(before, alias);
      if (commands.length === 0 && state === before) return;

      event.preventDefault();
      setEngine(state);
      for (const command of commands) run(command);
    };

    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, []);

  return { engine };
}
