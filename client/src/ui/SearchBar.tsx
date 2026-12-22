import { useEffect, useMemo, useRef, useState } from "react";
import Box from "@mui/material/Box";
import Chip from "@mui/material/Chip";
import Typography from "@mui/material/Typography";
import type { PickerItem } from "./ListPicker";
import { ListPicker } from "./ListPicker";
import {
  filterSearchItems,
  parseSearchInput,
  removeSearchToken,
} from "../search/query";

interface Props {
  open: boolean;
  items: PickerItem[];
  onPreview: (key: string | null) => void;
  onConfirm: (key: string) => void;
  onClose: () => void;
  /** Reports the current match set so n/N can keep cycling after closing. */
  onMatches: (keys: string[], active: string | null) => void;
}

const RECENT_KEY = "workoverlord.search.recent";
const RECENT_MAX = 5;

function loadRecent(): string[] {
  try {
    const raw = localStorage.getItem(RECENT_KEY);
    if (!raw) return [];
    const parsed = JSON.parse(raw);
    return Array.isArray(parsed) ? parsed.filter((v): v is string => typeof v === "string").slice(0, RECENT_MAX) : [];
  } catch {
    return [];
  }
}

function storeRecent(list: string[]): void {
  try {
    localStorage.setItem(RECENT_KEY, JSON.stringify(list));
  } catch {
    // Storage can be unavailable in private mode; recents are optional.
  }
}

// "/" search: the same list contract as the palette, but confirm opens the
// detail pseudo-children and centres the node on the map. Supports inline
// type:/tag:/status:/privacy: operators with removable chips + recents.
export function SearchBar({ open, items, onPreview, onConfirm, onClose, onMatches }: Props) {
  const visibleRef = useRef<PickerItem[]>([]);
  const activeRef = useRef<PickerItem | null>(null);
  const [query, setQuery] = useState("");
  const queryRef = useRef(query);
  queryRef.current = query;
  const [recent, setRecent] = useState<string[]>([]);

  useEffect(() => {
    if (!open) return;
    setQuery("");
    setRecent(loadRecent());
  }, [open]);

  const parsed = useMemo(() => parseSearchInput(query), [query]);
  const filter = useMemo(() => filterSearchItems, []);

  const notify = () => {
    onMatches(
      visibleRef.current.map((item) => item.key),
      activeRef.current?.key ?? null,
    );
  };

  const saveRecent = (raw: string) => {
    const value = raw.trim();
    if (!value) return;
    const next = [value, ...loadRecent().filter((entry) => entry !== value)].slice(0, RECENT_MAX);
    storeRecent(next);
    setRecent(next);
  };

  const chips = (
    <Box
      data-testid="search-query-hints"
      sx={{ px: 1.5, pt: 0.5, display: "flex", flexWrap: "wrap", gap: 0.75, alignItems: "center" }}
    >
      {parsed.error && (
        <Typography variant="caption" color="error" data-testid="search-query-error">
          {parsed.error}
        </Typography>
      )}
      {!parsed.error &&
        parsed.tokens.map((token) => (
          <Chip
            key={token.raw}
            size="small"
            label={token.raw}
            data-testid="search-filter-chip"
            onDelete={() => setQuery(removeSearchToken(query, token.raw))}
          />
        ))}
      {!query.trim() &&
        recent.map((entry) => (
          <Chip
            key={entry}
            size="small"
            variant="outlined"
            label={entry}
            data-testid="search-recent-chip"
            onClick={() => setQuery(entry)}
          />
        ))}
      {!parsed.error && (
        <Typography variant="caption" color="text.disabled">
          type: · tag: · status: · privacy:
        </Typography>
      )}
    </Box>
  );

  return (
    <ListPicker
      open={open}
      items={items}
      singleLine
      query={query}
      onQueryChange={setQuery}
      filter={filter}
      aboveInput={chips}
      placeholder="search… (type: tag: status: privacy:)"
      emptyText={parsed.error ? "Invalid search query" : "No matches"}
      onClose={onClose}
      onPick={(key) => {
        saveRecent(queryRef.current);
        onConfirm(key);
      }}
      onVisibleChange={(visible) => {
        visibleRef.current = visible;
        notify();
      }}
      onActiveChange={(active) => {
        activeRef.current = active;
        notify();
        onPreview(active?.key ?? null);
      }}
    />
  );
}
