import { useEffect, useMemo, useRef, useState } from "react";
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import Chip from "@mui/material/Chip";
import List from "@mui/material/List";
import ListItemButton from "@mui/material/ListItemButton";
import ListItemText from "@mui/material/ListItemText";
import Paper from "@mui/material/Paper";
import TextField from "@mui/material/TextField";
import Typography from "@mui/material/Typography";
import { suggestTags } from "../model/tags";
import { nextIndex } from "./listNav";

interface Props {
  tags: string[];
  allTags: string[];
  onSave: (tags: string[]) => void;
  onCancel: () => void;
}

// Tag editor: existing tags are chips with ×, typing filters the vocabulary
// already used in the graph. Enter adds the highlighted suggestion (or the raw
// text), Backspace on an empty field removes the last chip, Ctrl+o saves,
// Esc cancels.
export function TagsBar({ tags, allTags, onSave, onCancel }: Props) {
  const [draft, setDraft] = useState(tags);
  const [query, setQuery] = useState("");
  const [index, setIndex] = useState(0);
  const inputRef = useRef<HTMLInputElement | null>(null);

  const suggestions = useMemo(() => suggestTags(allTags, draft, query), [allTags, draft, query]);

  useEffect(() => {
    inputRef.current?.focus();
  }, []);

  useEffect(() => {
    if (index >= suggestions.length) setIndex(Math.max(0, suggestions.length - 1));
  }, [suggestions.length, index]);

  const add = (value: string) => {
    const tag = value.trim().replace(/^#+/, "");
    if (!tag || draft.includes(tag)) return;
    setDraft((prev) => [...prev, tag]);
    setQuery("");
    setIndex(0);
  };

  const remove = (tag: string) => {
    setDraft((prev) => prev.filter((t) => t !== tag));
  };

  return (
    <Paper square elevation={10} data-testid="tags-bar" sx={{ borderTop: 1, borderColor: "divider", p: 1.5 }}>
      <Box sx={{ display: "flex", alignItems: "center", gap: 1, mb: 1 }}>
        <Typography variant="caption" sx={{ fontFamily: "monospace", color: "warning.main" }}>
          tags
        </Typography>
        <Box sx={{ display: "flex", gap: 0.5, flexWrap: "wrap", flex: 1, minHeight: 24 }}>
          {draft.length === 0 && (
            <Typography variant="caption" color="text.secondary" sx={{ alignSelf: "center" }}>
              no tags
            </Typography>
          )}
          {draft.map((tag) => (
            <Chip key={tag} size="small" label={`#${tag}`} onDelete={() => remove(tag)} />
          ))}
        </Box>
        <Button size="small" variant="contained" onClick={() => onSave(draft)}>
          Save
        </Button>
      </Box>
      <TextField
        inputRef={inputRef}
        size="small"
        fullWidth
        variant="standard"
        placeholder="add tag… (Ctrl+j/k, Enter, Ctrl+o save, Esc cancel)"
        value={query}
        onChange={(e) => {
          setQuery(e.target.value);
          setIndex(0);
        }}
        onKeyDown={(e) => {
          if (e.key === "Escape") {
            e.preventDefault();
            onCancel();
          } else if (e.ctrlKey && e.key.toLowerCase() === "o") {
            e.preventDefault();
            onSave(draft);
          } else if (e.key === "Enter") {
            e.preventDefault();
            if (suggestions.length > 0) add(suggestions[index] ?? suggestions[0]);
            else if (query.trim()) add(query);
            else onSave(draft);
          } else if (
            (e.ctrlKey && e.key.toLowerCase() === "j") ||
            e.key === "ArrowDown" ||
            e.key === "Tab"
          ) {
            e.preventDefault();
            setIndex((i) => nextIndex(i, suggestions.length, 1));
          } else if ((e.ctrlKey && e.key.toLowerCase() === "k") || e.key === "ArrowUp") {
            e.preventDefault();
            setIndex((i) => nextIndex(i, suggestions.length, -1));
          } else if (e.key === "Backspace" && query === "" && draft.length > 0) {
            e.preventDefault();
            setDraft((prev) => prev.slice(0, -1));
          }
        }}
      />
      {suggestions.length > 0 && (
        <List dense disablePadding sx={{ maxHeight: 160, overflowY: "auto", mt: 1 }}>
          {suggestions.map((tag, i) => (
            <ListItemButton
              key={tag}
              selected={i === index}
              onMouseEnter={() => setIndex(i)}
              onClick={() => add(tag)}
            >
              <ListItemText primary={`#${tag}`} />
            </ListItemButton>
          ))}
        </List>
      )}
    </Paper>
  );
}
