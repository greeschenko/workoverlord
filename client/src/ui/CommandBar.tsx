import { useEffect, useMemo, useRef, useState } from "react";
import Box from "@mui/material/Box";
import List from "@mui/material/List";
import ListItemButton from "@mui/material/ListItemButton";
import ListItemText from "@mui/material/ListItemText";
import Paper from "@mui/material/Paper";
import TextField from "@mui/material/TextField";
import Typography from "@mui/material/Typography";
import { filterCommands, type AppCommand, type CommandContext } from "../commands/registry";

interface Props {
  open: boolean;
  context: CommandContext;
  onClose: () => void;
}

// Vim-style ":" palette. The input owns the keyboard while open (the global
// engine ignores editable fields), so Enter/Escape/arrows are handled here.
// Filtering and enablement come from the pure registry.
export function CommandBar({ open, context, onClose }: Props) {
  const [query, setQuery] = useState("");
  const [index, setIndex] = useState(0);
  const inputRef = useRef<HTMLInputElement | null>(null);

  const matches = useMemo(() => filterCommands(query, context), [query, context]);

  useEffect(() => {
    if (!open) return;
    setQuery("");
    setIndex(0);
    const timer = window.setTimeout(() => inputRef.current?.focus(), 0);
    return () => window.clearTimeout(timer);
  }, [open]);

  useEffect(() => {
    if (index >= matches.length) setIndex(Math.max(0, matches.length - 1));
  }, [matches.length, index]);

  if (!open) return null;

  const run = (cmd: AppCommand | undefined) => {
    onClose();
    if (cmd) cmd.run(context);
  };

  return (
    <Paper
      square
      elevation={10}
      sx={{ borderTop: 1, borderColor: "divider", maxHeight: 340, display: "flex", flexDirection: "column" }}
    >
      <Box sx={{ px: 1.5, pt: 1, pb: 0.5 }}>
        <TextField
          inputRef={inputRef}
          size="small"
          fullWidth
          variant="standard"
          placeholder="command (↑↓ or Tab to choose, Enter to run, Esc to cancel)"
          value={query}
          onChange={(e) => {
            setQuery(e.target.value);
            setIndex(0);
          }}
          onKeyDown={(e) => {
            if (e.key === "Escape") {
              e.preventDefault();
              onClose();
            } else if (e.key === "Enter") {
              e.preventDefault();
              run(matches[index]);
            } else if (e.key === "ArrowDown" || e.key === "Tab") {
              e.preventDefault();
              setIndex((i) => (matches.length > 0 ? (i + 1) % matches.length : 0));
            } else if (e.key === "ArrowUp") {
              e.preventDefault();
              setIndex((i) => (matches.length > 0 ? (i - 1 + matches.length) % matches.length : 0));
            }
          }}
        />
      </Box>
      <List dense disablePadding sx={{ overflowY: "auto", pb: 0.5 }}>
        {matches.length === 0 && (
          <Box sx={{ px: 2, py: 1 }}>
            <Typography variant="body2" color="text.secondary">
              No matching command
            </Typography>
          </Box>
        )}
        {matches.map((cmd, i) => (
          <ListItemButton
            key={cmd.id}
            selected={i === index}
            onMouseEnter={() => setIndex(i)}
            onClick={() => run(cmd)}
          >
            <ListItemText primary={cmd.label} />
            {cmd.keys && (
              <Typography
                variant="caption"
                color="text.secondary"
                sx={{ fontFamily: "monospace", whiteSpace: "nowrap" }}
              >
                {cmd.keys}
              </Typography>
            )}
          </ListItemButton>
        ))}
      </List>
    </Paper>
  );
}
