import type { PickerItem } from "../ui/listNav";

export type SearchOperatorKind = "type" | "tag" | "status" | "privacy";

export interface SearchToken {
  raw: string;
  kind: SearchOperatorKind;
  values: string[];
}

export interface ParsedSearch {
  terms: string[];
  types: string[];
  tags: string[];
  statuses: string[];
  privacies: string[];
  tokens: SearchToken[];
  error: string | null;
}

const NOTE_TYPES = new Set(["info", "task", "goal", "plan", "intent"]);
const TASK_STATUSES = new Set(["pending", "in_progress", "done", "cancelled"]);
const PRIVACIES = new Set(["public", "local-ai", "cloud-forbidden"]);

function unique(values: string[]): string[] {
  const seen = new Set<string>();
  const out: string[] = [];
  for (const value of values) {
    if (!seen.has(value)) {
      seen.add(value);
      out.push(value);
    }
  }
  return out;
}

function emptyParsed(): ParsedSearch {
  return {
    terms: [],
    types: [],
    tags: [],
    statuses: [],
    privacies: [],
    tokens: [],
    error: null,
  };
}

// Client-side mirror of the API search operators: type:, tag:, status:,
// privacy:. Free text terms are lowercased; operators support comma lists.
export function parseSearchInput(raw: string): ParsedSearch {
  const parsed = emptyParsed();
  const trimmed = raw.trim();
  if (!trimmed) return parsed;
  const terms: string[] = [];
  for (const token of trimmed.split(/\s+/)) {
    const colon = token.indexOf(":");
    const prefix = colon > 0 ? token.slice(0, colon) : "";
    if (colon > 0 && /^[A-Za-z_-]+$/.test(prefix)) {
      const kind = prefix.toLowerCase() as SearchOperatorKind;
      if (!["type", "tag", "status", "privacy"].includes(kind)) {
        return {
          ...emptyParsed(),
          error: `Unknown search operator "${prefix}"`,
        };
      }
      const rawValues = token.slice(colon + 1);
      if (!rawValues.trim()) {
        return { ...emptyParsed(), error: `Operator ${kind}: needs a value` };
      }
      const values: string[] = [];
      for (const part of rawValues.split(",")) {
        let value = part.trim();
        if (!value) {
          return { ...emptyParsed(), error: `Operator ${kind}: needs a value` };
        }
        if (kind === "tag") {
          value = value.replace(/^#/, "");
          if (!value) {
            return { ...emptyParsed(), error: "Operator tag: needs a value" };
          }
          parsed.tags.push(value);
        } else {
          value = value.toLowerCase();
          if (kind === "type") {
            if (!NOTE_TYPES.has(value)) {
              return { ...emptyParsed(), error: `Invalid note type "${value}"` };
            }
            parsed.types.push(value);
          } else if (kind === "status") {
            if (!TASK_STATUSES.has(value)) {
              return { ...emptyParsed(), error: `Invalid task status "${value}"` };
            }
            parsed.statuses.push(value);
          } else {
            if (!PRIVACIES.has(value)) {
              return { ...emptyParsed(), error: `Invalid privacy "${value}"` };
            }
            parsed.privacies.push(value);
          }
        }
        values.push(value);
      }
      parsed.tokens.push({ raw: token, kind, values });
      continue;
    }
    terms.push(token.toLowerCase());
  }
  parsed.terms = unique(terms);
  parsed.types = unique(parsed.types);
  parsed.tags = unique(parsed.tags);
  parsed.statuses = unique(parsed.statuses);
  parsed.privacies = unique(parsed.privacies);
  return parsed;
}

export function filterSearchItems(items: PickerItem[], raw: string): PickerItem[] {
  if (!raw.trim()) return items;
  const parsed = parseSearchInput(raw);
  if (parsed.error) return [];
  return items.filter((item) => {
    if (parsed.types.length > 0) {
      if (!item.noteType || !parsed.types.includes(item.noteType)) return false;
    }
    if (parsed.tags.length > 0) {
      const tags = item.tags ?? [];
      if (!parsed.tags.every((tag) => tags.includes(tag))) return false;
    }
    if (parsed.statuses.length > 0) {
      if (!item.taskStatus || !parsed.statuses.includes(item.taskStatus)) return false;
    }
    if (parsed.privacies.length > 0) {
      if (!item.privacy || !parsed.privacies.includes(item.privacy)) return false;
    }
    if (parsed.terms.length > 0) {
      const haystack = [
        item.primary,
        item.secondary ?? "",
        ...(item.tags ?? []),
        item.keywords ?? "",
      ]
        .join(" ")
        .toLowerCase();
      if (!parsed.terms.every((term) => haystack.includes(term))) return false;
    }
    return true;
  });
}

export function removeSearchToken(raw: string, tokenRaw: string): string {
  return raw
    .trim()
    .split(/\s+/)
    .filter((token) => token && token !== tokenRaw)
    .join(" ");
}
