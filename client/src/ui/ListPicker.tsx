import { useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import Box from "@mui/material/Box";
import List from "@mui/material/List";
import ListItemButton from "@mui/material/ListItemButton";
import ListItemText from "@mui/material/ListItemText";
import Paper from "@mui/material/Paper";
import TextField from "@mui/material/TextField";
import Typography from "@mui/material/Typography";
import { filterItems, nextIndex, type PickerItem } from "./listNav";

export type { PickerItem } from "./listNav";

interface Props {
  open: boolean;
  items: PickerItem[];
  placeholder?: string;
  emptyText?: string;
  /** Render without Paper chrome (embedded inside a dialog). */
  bare?: boolean;
  /** Compact one-line rows: title left, type/tags right (search). */
  singleLine?: boolean;
  onPick: (key: string) => void;
  onClose: () => void;
  /** Called whenever the filtered list changes (search needs the matches). */
  onVisibleChange?: (items: PickerItem[]) => void;
  /** Called when the highlighted row changes. */
  onActiveChange?: (item: PickerItem | null) => void;
  /** Optional custom query filter (search operators); defaults to substring. */
  filter?: (items: PickerItem[], query: string) => PickerItem[];
  /** Controlled query (search); omit to keep the list's internal state. */
  query?: string;
  onQueryChange?: (query: string) => void;
  /** Extra controls rendered between the list and the input. */
  aboveInput?: ReactNode;
}

// One keyboard contract for every list in the app: type to filter, Ctrl+j /
// Ctrl+k (or ↑/↓, Tab) to move, Ctrl+o or Enter to confirm, Esc to cancel.
// Plain j/k/o stay literal text — the search field is the only text owner.
export function ListPicker({
  open,
  items,
  placeholder = "filter…",
  emptyText = "Nothing matches",
  bare = false,
  singleLine = false,
  onPick,
  onClose,
  onVisibleChange,
  onActiveChange,
  filter,
  query: controlledQuery,
  onQueryChange,
  aboveInput,
}: Props) {
  const [internalQuery, setInternalQuery] = useState("");
  const query = controlledQuery ?? internalQuery;
  const [index, setIndex] = useState(0);
  const setQuery = (next: string) => {
    if (controlledQuery === undefined) setInternalQuery(next);
    onQueryChange?.(next);
    setIndex(0);
  };
  const inputRef = useRef<HTMLInputElement | null>(null);
  const listRef = useRef<HTMLUListElement | null>(null);
  const rowRefs = useRef(new Map<string, HTMLElement>());

  const visible = useMemo(
    () => (filter ? filter(items, query) : filterItems(items, query)),
    [items, query, filter],
  );

  const visibleRef = useRef(onVisibleChange);
  const activeRef = useRef(onActiveChange);
  visibleRef.current = onVisibleChange;
  activeRef.current = onActiveChange;

  useEffect(() => {
    if (!open) return;
    if (controlledQuery === undefined) setInternalQuery("");
    setIndex(0);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open]);

  useEffect(() => {
    if (index >= visible.length) setIndex(Math.max(0, visible.length - 1));
  }, [visible.length, index]);

  // External query replacement (recent chip / filter chip removal) resets the
  // highlight just like typing does.
  useEffect(() => {
    setIndex(0);
  }, [query]);

  useEffect(() => {
    if (!open) return;
    visibleRef.current?.(visible);
    activeRef.current?.(visible[index] ?? null);
  }, [open, visible, index]);

  // Keyboard navigation must keep the active row inside the scroll viewport.
  useEffect(() => {
    if (!open) return;
    const key = visible[index]?.key;
    const row = key ? rowRefs.current.get(key) : null;
    const list = listRef.current;
    if (!row || !list) return;
    const r = row.getBoundingClientRect();
    const l = list.getBoundingClientRect();
    if (r.top < l.top) list.scrollTop -= l.top - r.top;
    else if (r.bottom > l.bottom) list.scrollTop += r.bottom - l.bottom;
  }, [open, visible, index]);

  if (!open) return null;

  const pick = (item: PickerItem | undefined) => {
    if (!item) return;
    onPick(item.key);
  };

  const body = (
    <>
      <List
        dense
        disablePadding
        data-testid="picker-list"
        ref={listRef}
        sx={{ overflowY: "auto", maxHeight: 320, pb: 0.5 }}
      >
        {visible.length === 0 && (
          <Box sx={{ px: 2, py: 1 }}>
            <Typography variant="body2" color="text.secondary">
              {emptyText}
            </Typography>
          </Box>
        )}
        {visible.map((item, i) => (
          <ListItemButton
            key={item.key}
            data-testid="picker-item"
            selected={i === index}
            onMouseEnter={() => setIndex(i)}
            onClick={() => pick(item)}
            ref={(el) => {
              if (el) rowRefs.current.set(item.key, el);
              else rowRefs.current.delete(item.key);
            }}
            sx={singleLine ? { minHeight: 34, py: 0.25 } : undefined}
          >
            {singleLine ? (
              <Box sx={{ display: "flex", alignItems: "center", gap: 1, width: "100%", minWidth: 0 }}>
                <Typography
                  data-testid="picker-item-title"
                  variant="body2"
                  noWrap
                  sx={{ flex: 1, minWidth: 0 }}
                >
                  {item.primary}
                </Typography>
                <Box sx={{ display: "flex", alignItems: "center", gap: 0.75, minWidth: 0, maxWidth: "58%" }}>
                  {item.secondary && (
                    <Typography
                      data-testid="picker-item-meta"
                      variant="caption"
                      color="text.secondary"
                      noWrap
                      sx={{ flexShrink: 0 }}
                    >
                      {item.secondary}
                    </Typography>
                  )}
                  {(item.tags ?? []).slice(0, 4).map((tag) => (
                    <Typography
                      key={tag}
                      variant="caption"
                      noWrap
                      sx={{ color: "secondary.main", flexShrink: 1 }}
                    >
                      #{tag}
                    </Typography>
                  ))}
                  {(item.tags?.length ?? 0) > 4 && (
                    <Typography variant="caption" color="text.secondary" noWrap>
                      +{(item.tags?.length ?? 0) - 4}
                    </Typography>
                  )}
                </Box>
              </Box>
            ) : (
              <ListItemText
                primary={item.primary}
                secondary={item.secondary}
                slotProps={{ secondary: { noWrap: true } }}
              />
            )}
            {!singleLine && item.meta && (
              <Typography
                variant="caption"
                color="text.secondary"
                sx={{ fontFamily: "monospace", whiteSpace: "nowrap", ml: 1 }}
              >
                {item.meta}
              </Typography>
            )}
          </ListItemButton>
        ))}
      </List>
      {aboveInput}
      <Box sx={{ px: 1.5, pt: 0.5, pb: 1 }}>
        <TextField
          inputRef={inputRef}
          autoFocus
          size="small"
          fullWidth
          variant="standard"
          placeholder={placeholder}
          slotProps={{ htmlInput: { "data-testid": "picker-input" } }}
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === "Escape") {
              e.preventDefault();
              onClose();
            } else if (e.key === "Enter" || (e.ctrlKey && e.key.toLowerCase() === "o")) {
              e.preventDefault();
              pick(visible[index]);
            } else if (
              (e.ctrlKey && e.key.toLowerCase() === "j") ||
              e.key === "ArrowDown" ||
              e.key === "Tab"
            ) {
              e.preventDefault();
              setIndex((i) => nextIndex(i, visible.length, 1));
            } else if (
              (e.ctrlKey && e.key.toLowerCase() === "k") ||
              e.key === "ArrowUp"
            ) {
              e.preventDefault();
              setIndex((i) => nextIndex(i, visible.length, -1));
            }
          }}
        />
      </Box>
    </>
  );

  if (bare) return <Box>{body}</Box>;

  return (
    <Paper
      square
      elevation={10}
      sx={{
        borderTop: 1,
        borderColor: "divider",
        display: "flex",
        flexDirection: "column",
        maxHeight: 380,
      }}
    >
      {body}
    </Paper>
  );
}
