import Box from "@mui/material/Box";
import type { EngineState } from "../keyboard/engine";
import type { SearchState } from "../keyboard/useVimKeyboard";

interface Props {
  engine: EngineState;
  search: SearchState;
  selectedTitle: string | null;
  undoDepth: number;
  selectionCount: number;
}

// Vim-style status line: mode, pending keys/count, live search, selection and
// the discoverable subset of shortcuts. Purely presentational.
export function StatusBar({ engine, search, selectedTitle, undoDepth, selectionCount }: Props) {
  const searching = engine.mode === "search";
  const pending = searching ? `/${engine.query}` : `${engine.count}${engine.pending}`;
  const matchIndex = search.active ? search.matches.indexOf(search.active) + 1 : 0;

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
        sx={{ fontWeight: 700, minWidth: 58, color: searching ? "warning.main" : "primary.main" }}
      >
        {searching ? "SEARCH" : "NORMAL"}
      </Box>
      <Box
        component="span"
        sx={{ minWidth: 64, color: pending ? "text.primary" : "text.disabled", whiteSpace: "pre" }}
      >
        {pending || "—"}
      </Box>
      {search.matches.length > 0 && (
        <Box component="span" sx={{ color: "text.secondary", whiteSpace: "nowrap" }}>
          {matchIndex}/{search.matches.length}
        </Box>
      )}
      <Box
        component="span"
        sx={{ color: "text.secondary", whiteSpace: "nowrap" }}
        title="undoable operations"
      >
        {undoDepth > 0 ? `u:${undoDepth}` : ""}
      </Box>
      {selectionCount > 1 && (
        <Box component="span" sx={{ color: "warning.main", whiteSpace: "nowrap" }}>
          {selectionCount} selected
        </Box>
      )}
      <Box
        component="span"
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
        sx={{ color: "text.disabled", whiteSpace: "nowrap", display: { xs: "none", md: "block" } }}
      >
        hjkl move · i rename · o/O/Tab new · dd delete · m move · e body · u undo · / search · : commands
      </Box>
    </Box>
  );
}
