// Canvas layout for the markdown subset: style runs, wrap words to the node
// width and cap the visible lines. Measurement is injected so the wrapping
// rules are unit-testable without a canvas.

import type { MdBlock, MdRun } from "./markdown";

export interface MdTextRun {
  text: string;
  font: string;
  color: string;
}

export interface MdTextLine {
  runs: MdTextRun[];
  height: number;
  /** Extra space before the first line of a new markdown block. */
  gapBefore?: number;
}

export interface MdLayout {
  lines: MdTextLine[];
  truncated: boolean;
}

export type Measure = (text: string, font: string) => number;

const BODY_FONT = "12px Inter, system-ui, sans-serif";
const BOLD_FONT = "600 12px Inter, system-ui, sans-serif";
const ITALIC_FONT = "italic 12px Inter, system-ui, sans-serif";
const BOLD_ITALIC_FONT = "italic 600 12px Inter, system-ui, sans-serif";
const CODE_FONT = "11px ui-monospace, SFMono-Regular, monospace";
const HEADING_FONT = "600 13px Inter, system-ui, sans-serif";
const HEADING_BIG_FONT = "600 14px Inter, system-ui, sans-serif";

const COLORS = {
  text: "#b9c4d4",
  heading: "#d5deeb",
  code: "#e0af68",
  quote: "#8b98ab",
  link: "#2ac3de",
  bullet: "#7f8da2",
};

interface Word {
  text: string;
  font: string;
  color: string;
}

function fontFor(run: MdRun): string {
  if (run.code) return CODE_FONT;
  if (run.bold && run.italic) return BOLD_ITALIC_FONT;
  if (run.bold) return BOLD_FONT;
  if (run.italic) return ITALIC_FONT;
  return BODY_FONT;
}

function colorFor(run: MdRun): string {
  if (run.code) return COLORS.code;
  if (run.link) return COLORS.link;
  return COLORS.text;
}

function words(runs: MdRun[]): Word[] {
  const out: Word[] = [];
  for (const run of runs) {
    const parts = run.text.split(/(\s+)/);
    for (const part of parts) {
      if (!part) continue;
      if (!part.trim()) {
        if (out.length > 0) out[out.length - 1].text += " ";
        continue;
      }
      out.push({ text: part, font: fontFor(run), color: colorFor(run) });
    }
  }
  return out;
}

export function layoutMarkdown(
  blocks: MdBlock[],
  width: number,
  measure: Measure,
  maxLines = 10,
): MdLayout {
  const lines: MdTextLine[] = [];
  let truncated = false;

  const push = (runs: MdTextRun[], height: number): boolean => {
    if (lines.length >= maxLines) {
      truncated = true;
      return false;
    }
    lines.push({ runs, height });
    if (lines.length >= maxLines) {
      truncated = true;
      return false;
    }
    return true;
  };

  const wrapWords = (list: Word[], height: number, prefix?: MdTextRun): void => {
    let current: MdTextRun[] = prefix ? [prefix] : [];
    let x = prefix ? measure(prefix.text, prefix.font) : 0;

    for (const word of list) {
      const w = measure(word.text, word.font);
      if (current.length > 0 && x + w > width) {
        if (!push(current, height)) return;
        current = [];
        x = 0;
      }
      current.push(word);
      x += w;
      if (x > width && current.length === 1 && word.text.length > 1) {
        // A single word wider than the line: hard-break it.
        const chars = [...word.text];
        let head = "";
        let i = 0;
        while (i < chars.length && measure(head + chars[i], word.font) <= width) {
          head += chars[i];
          i++;
        }
        if (head.length > 0 && i < chars.length) {
          current[0] = { ...word, text: head };
          if (!push(current, height)) return;
          current = [];
          x = 0;
          const rest = chars.slice(i).join("");
          current.push({ ...word, text: rest });
          x = measure(rest, word.font);
        }
      }
    }
    if (current.length > 0) push(current, height);
  };

  for (const block of blocks) {
    if (lines.length >= maxLines) {
      truncated = true;
      break;
    }
    const start = lines.length;
    const gap = Math.min(block.blankBefore ?? 0, 2) * 16;
    switch (block.type) {
      case "heading":
        wrapWords(words(block.runs), 19, {
          text: "",
          font: block.level <= 2 ? HEADING_BIG_FONT : HEADING_FONT,
          color: COLORS.heading,
        });
        if (lines.length > 0) {
          for (const run of lines[lines.length - 1].runs) {
            run.font = block.level <= 2 ? HEADING_BIG_FONT : HEADING_FONT;
            run.color = COLORS.heading;
          }
        }
        break;
      case "list":
        wrapWords(words(block.runs), 16, {
          text: block.ordered ? "1. " : "• ",
          font: BODY_FONT,
          color: COLORS.bullet,
        });
        break;
      case "quote":
        wrapWords(words(block.runs), 16, {
          text: "▏ ",
          font: ITALIC_FONT,
          color: COLORS.quote,
        });
        break;
      case "code":
        for (const line of block.text.split("\n")) {
          if (!push([{ text: line || " ", font: CODE_FONT, color: COLORS.code }], 15)) break;
        }
        break;
      case "paragraph":
        wrapWords(words(block.runs), 16);
        break;
    }
    // A blank line in the source is a real vertical gap; it applies only to
    // the first line of the following block and never consumes maxLines.
    if (start > 0 && lines.length > start && gap > 0) {
      lines[start].gapBefore = gap;
    }
  }

  return { lines, truncated };
}
