import { useRef } from "react";
import type { PickerItem } from "./ListPicker";
import { ListPicker } from "./ListPicker";

interface Props {
  open: boolean;
  items: PickerItem[];
  onPreview: (key: string | null) => void;
  onConfirm: (key: string) => void;
  onClose: () => void;
  /** Reports the current match set so n/N can keep cycling after closing. */
  onMatches: (keys: string[], active: string | null) => void;
}

// "/" search: the same list contract as the palette, but confirm opens the
// detail pseudo-children and centres the node on the map.
export function SearchBar({ open, items, onPreview, onConfirm, onClose, onMatches }: Props) {
  const visibleRef = useRef<PickerItem[]>([]);
  const activeRef = useRef<PickerItem | null>(null);

  const notify = () => {
    onMatches(
      visibleRef.current.map((item) => item.key),
      activeRef.current?.key ?? null,
    );
  };

  return (
    <ListPicker
      open={open}
      items={items}
      singleLine
      placeholder="search titles, tags, files (Ctrl+j/k, Enter)"
      emptyText="No matches"
      onClose={onClose}
      onPick={onConfirm}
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
