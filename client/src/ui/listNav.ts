// Pure navigation/filtering for every picker list (command palette, move,
// search, link pickers). Keeping it here makes the keyboard contract testable
// without a DOM and identical across all lists.

export interface PickerItem {
  key: string;
  primary: string;
  secondary?: string;
  /** Right-aligned hint (shortcut, type, …). */
  meta?: string;
  /** Tags shown on the right in the one-line search layout. */
  tags?: string[];
  /** Extra search terms not shown in the row. */
  keywords?: string;
  /** Search metadata (used by the search overlay's operator filters). */
  noteType?: string;
  taskStatus?: string;
  privacy?: string;
}

export function filterItems(items: PickerItem[], query: string): PickerItem[] {
  const q = query.trim().toLowerCase();
  if (!q) return items;
  return items.filter((item) =>
    `${item.primary} ${item.secondary ?? ""} ${(item.tags ?? []).join(" ")} ${item.keywords ?? ""}`
      .toLowerCase()
      .includes(q),
  );
}

export function nextIndex(current: number, length: number, delta: number): number {
  if (length <= 0) return 0;
  return (((current + delta) % length) + length) % length;
}
