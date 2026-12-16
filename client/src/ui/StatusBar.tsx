import Box from "@mui/material/Box";
import type { EngineState } from "../keyboard/engine";

interface Props {
  syncState?: "live" | "syncing" | "offline";
  engine: EngineState;
  selectedTitle: string | null;
  undoDepth: number;
  selectionCount: number;
}

// Vim-style status line: pending keys/count, selection, undo depth and the
// discoverable subset of shortcuts. Purely presentational.
export function StatusBar({ syncState = "offline", engine, selectedTitle, undoDepth, selectionCount }: Props) {
  const pending = `${engine.count}${engine.pending}`;

  return (
    <Box
      sx={{
        display: "flex",
        alignItems: "center",
        gap: 2,
        px: 1.5,
        height: 28,
        flexShrink: 0,
        borderTop: 1,
        borderColor: "divider",
        bgcolor: "background.paper",
        fontFamily: "monospace",
        fontSize: 12,
        userSelect: "none",
      }}
    >
      <Box
        component="span"
        data-testid="status-mode"
        sx={{ fontWeight: 700, minWidth: 58, color: engine.moveMode ? "warning.main" : "primary.main" }}
      >
        {engine.moveMode ? "MOVE" : "NORMAL"}
      </Box>
      <Box
        component="span"
        data-testid="status-pending"
        sx={{ minWidth: 64, color: pending ? "text.primary" : "text.disabled", whiteSpace: "pre" }}
      >
        {pending || "—"}
      </Box>
      <Box
        component="span"
        data-testid="status-undo"
        sx={{ color: "text.secondary", whiteSpace: "nowrap" }}
        title="undoable operations"
      >
        {undoDepth > 0 ? `u:${undoDepth}` : ""}
      </Box>
      {selectionCount > 1 && (
        <Box
          component="span"
          data-testid="status-selection"
          sx={{ color: "warning.main", whiteSpace: "nowrap" }}
        >
          {selectionCount} selected
        </Box>
      )}
      <Box
        component="span"
        data-testid="status-title"
        sx={{
          flex: 1,
          minWidth: 0,
          overflow: "hidden",
          textOverflow: "ellipsis",
          whiteSpace: "nowrap",
          color: "text.secondary",
        }}
      >
        {selectedTitle ?? "no selection"}
      </Box>
      <Box
        component="span"
        data-testid="status-sync"
        title="live graph synchronization"
        sx={{
          color:
            syncState === "live"
              ? "success.main"
              : syncState === "syncing"
                ? "warning.main"
                : "text.disabled",
          whiteSpace: "nowrap",
        }}
      >
        {syncState === "live" ? "● live" : syncState === "syncing" ? "◐ syncing" : "○ offline"}
      </Box>
      <Box
        component="span"
        sx={{ color: "text.disabled", whiteSpace: "nowrap", display: { xs: "none", md: "block" } }}
      >
        hjkl move · / search · : commands · ? help
      </Box>
    </Box>
  );
}
