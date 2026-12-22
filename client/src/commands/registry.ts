// Command palette registry. Pure data: each command declares its label,
// shortcut, search keywords, prerequisites and the handler to invoke through
// the context the application supplies. Filtering and enablement are pure so
// the palette is testable without a DOM.

export type CreationMode = "sibling" | "child" | "root";

export interface CommandContext {
  hasSelection: boolean;
  hasNoteSelection: boolean;
  arrange: () => void;
  fit: () => void;
  center: () => void;
  reload: () => void;
  create: (mode: CreationMode) => void;
  rename: () => void;
  editBody: () => void;
  move: () => void;
  deleteSelected: () => void;
  undo: () => void;
  search: () => void;
  selectSubtree: () => void;
  clearSelection: () => void;
  editTags: () => void;
  relate: () => void;
  togglePin: () => void;
  editTask: () => void;
  now: () => void;
  chat: () => void;
  backup: () => void;
  backups: () => void;
  reminders: () => void;
  exportMarkdown: () => void;
  exportJSON: () => void;
  importArchive: () => void;
  convertInfo: () => void;
  goalNext: () => void;
  execution: (mode: "toggle" | "defer" | "cancel") => void;
  togglePanel: () => void;
  help: () => void;
  properties: () => void;
  previewBody: () => void;
  copyBody: () => void;
  trash: () => void;
}

export interface AppCommand {
  id: string;
  label: string;
  /** Vim shortcut shown on the right, purely informational. */
  keys?: string;
  keywords?: string[];
  /** Prerequisites beyond the base context. */
  needs?: "selection" | "note";
  run: (ctx: CommandContext) => void;
}

export const COMMANDS: AppCommand[] = [
  {
    id: "arrange",
    label: "Arrange map",
    keys: "Ctrl+a",
    keywords: ["layout", "radial", "tree", "auto"],
    run: (ctx) => ctx.arrange(),
  },
  {
    id: "fit",
    label: "Fit to view",
    keys: "f",
    keywords: ["zoom", "frame"],
    run: (ctx) => ctx.fit(),
  },
  {
    id: "center",
    label: "Center selection",
    keys: "zz",
    keywords: ["focus", "scroll"],
    needs: "selection",
    run: (ctx) => ctx.center(),
  },
  {
    id: "reload",
    label: "Reload snapshot",
    keys: "R",
    keywords: ["refresh", "fetch", "sync"],
    run: (ctx) => ctx.reload(),
  },
  {
    id: "panel",
    label: "Toggle detail children",
    keys: "Space",
    keywords: ["details", "pseudo", "children", "state", "panel", "info"],
    run: (ctx) => ctx.togglePanel(),
  },
  {
    id: "search",
    label: "Search nodes",
    keys: "/",
    keywords: ["find", "filter", "title", "tag"],
    run: (ctx) => ctx.search(),
  },
  {
    id: "select-subtree",
    label: "Select subtree",
    keys: "V",
    keywords: ["visual", "multi", "select", "selection"],
    needs: "note",
    run: (ctx) => ctx.selectSubtree(),
  },
  {
    id: "clear-selection",
    label: "Clear selection",
    keys: "Esc",
    keywords: ["deselect", "none", "cancel"],
    needs: "selection",
    run: (ctx) => ctx.clearSelection(),
  },
  {
    id: "new-child",
    label: "New child note",
    keys: "Tab",
    keywords: ["create", "add", "under"],
    run: (ctx) => ctx.create("child"),
  },
  {
    id: "new-sibling",
    label: "New sibling note",
    keys: "o",
    keywords: ["create", "add", "same parent"],
    run: (ctx) => ctx.create("sibling"),
  },
  {
    id: "new-root",
    label: "New root note",
    keys: "O",
    keywords: ["create", "add", "top level"],
    run: (ctx) => ctx.create("root"),
  },
  {
    id: "rename",
    label: "Rename note",
    keys: "i",
    keywords: ["title", "edit"],
    needs: "note",
    run: (ctx) => ctx.rename(),
  },
  {
    id: "body",
    label: "Edit body",
    keys: "e",
    keywords: ["markdown", "text", "content"],
    needs: "note",
    run: (ctx) => ctx.editBody(),
  },
  {
    id: "move",
    label: "Move under…",
    keys: "m",
    keywords: ["reparent", "parent", "relink"],
    needs: "note",
    run: (ctx) => ctx.move(),
  },
  {
    id: "tags",
    label: "Edit tags",
    keys: "t",
    keywords: ["labels", "tag", "keywords"],
    needs: "note",
    run: (ctx) => ctx.editTags(),
  },
  {
    id: "relate",
    label: "Relate to…",
    keys: "L",
    keywords: ["link", "relation", "connect", "edge"],
    needs: "note",
    run: (ctx) => ctx.relate(),
  },
  {
    id: "pin",
    label: "Pin/unpin position",
    keys: "S",
    keywords: ["stick", "freeze", "lock", "arrange", "layout"],
    needs: "selection",
    run: (ctx) => ctx.togglePin(),
  },
  {
    id: "now",
    label: "What should I do now?",
    keys: "W",
    keywords: ["schedule", "agenda", "next", "priority", "scheduler"],
    run: (ctx) => ctx.now(),
  },
  {
    id: "backup",
    label: "Download backup",
    keys: "B",
    keywords: ["backup", "archive", "export", "data", "restore"],
    run: (ctx) => ctx.backup(),
  },
  {
    id: "backups",
    label: "Manage backups",
    keywords: ["backup", "archives", "verify", "download", "delete", "rolling"],
    run: (ctx) => ctx.backups(),
  },
  {
    id: "reminders",
    label: "Reminders",
    keywords: ["notifications", "due", "overdue", "snooze", "bell", "alerts"],
    run: (ctx) => ctx.reminders(),
  },
  {
    id: "task-attributes",
    label: "Edit task attributes",
    keys: "a",
    keywords: ["status", "importance", "effort", "due", "recurrence", "task"],
    needs: "note",
    run: (ctx) => ctx.editTask(),
  },
  {
    id: "export-markdown",
    label: "Export Markdown archive",
    keywords: ["export", "portable", "markdown", "zip", "backup", "download"],
    run: (ctx) => ctx.exportMarkdown(),
  },
  {
    id: "export-json",
    label: "Export JSON graph",
    keywords: ["export", "portable", "json", "download"],
    run: (ctx) => ctx.exportJSON(),
  },
  {
    id: "import-archive",
    label: "Import portable archive",
    keywords: ["import", "portable", "markdown", "json", "restore"],
    run: (ctx) => ctx.importArchive(),
  },
  {
    id: "task-to-info",
    label: "Convert task to info",
    keys: "gi",
    keywords: ["demote", "task", "info", "convert"],
    needs: "note",
    run: (ctx) => ctx.convertInfo(),
  },
  {
    id: "goal-next",
    label: "Next action for goal",
    keys: "gn",
    keywords: ["goal", "next", "scheduler", "action"],
    needs: "note",
    run: (ctx) => ctx.goalNext(),
  },
  {
    id: "execution-toggle",
    label: "Start/finish work session",
    keys: "x",
    keywords: ["execution", "session", "timer", "done", "start"],
    needs: "note",
    run: (ctx) => ctx.execution("toggle"),
  },
  {
    id: "execution-defer",
    label: "Defer work session",
    keys: "X",
    keywords: ["execution", "session", "defer", "pause"],
    needs: "note",
    run: (ctx) => ctx.execution("defer"),
  },
  {
    id: "execution-cancel",
    label: "Cancel work session",
    keys: "C",
    keywords: ["execution", "session", "cancel"],
    needs: "note",
    run: (ctx) => ctx.execution("cancel"),
  },
  {
    id: "properties",
    label: "Note properties",
    keys: "P",
    keywords: ["type", "privacy", "convert", "scope"],
    needs: "note",
    run: (ctx) => ctx.properties(),
  },
  {
    id: "preview-body",
    label: "Preview body",
    keys: "p",
    keywords: ["markdown", "read", "view", "full text"],
    needs: "note",
    run: (ctx) => ctx.previewBody(),
  },
  {
    id: "copy-body",
    label: "Copy body text",
    keys: "Ctrl+y",
    keywords: ["clipboard", "copy", "plain", "text", "body", "yank"],
    needs: "note",
    run: (ctx) => ctx.copyBody(),
  },
  {
    id: "trash",
    label: "Open trash",
    keys: "T",
    keywords: ["deleted", "restore", "bin", "removed", "trash"],
    run: (ctx) => ctx.trash(),
  },
  {
    id: "delete",
    label: "Delete note",
    keys: "dd",
    keywords: ["remove", "trash", "soft delete"],
    needs: "note",
    run: (ctx) => ctx.deleteSelected(),
  },
  {
    id: "undo",
    label: "Undo",
    keys: "u",
    keywords: ["revert", "back"],
    run: (ctx) => ctx.undo(),
  },
  {
    id: "help",
    label: "Keyboard shortcuts",
    keys: "?",
    keywords: ["help", "keys", "bindings", "cheatsheet"],
    run: (ctx) => ctx.help(),
  },
];

export function commandEnabled(cmd: AppCommand, ctx: CommandContext): boolean {
  if (cmd.needs === "note") return ctx.hasNoteSelection;
  if (cmd.needs === "selection") return ctx.hasSelection;
  return true;
}

// filterCommands keeps registry order and matches the query against the label,
// id and keywords. An empty query lists every enabled command.
export function filterCommands(
  query: string,
  ctx: CommandContext,
  commands: AppCommand[] = COMMANDS,
): AppCommand[] {
  const q = query.trim().toLowerCase();
  return commands.filter((cmd) => {
    if (!commandEnabled(cmd, ctx)) return false;
    if (!q) return true;
    const haystack = `${cmd.label} ${cmd.id} ${(cmd.keywords ?? []).join(" ")}`.toLowerCase();
    return haystack.includes(q);
  });
}
