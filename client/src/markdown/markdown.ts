// A deliberately small markdown subset for note bodies: headings, paragraphs,
// lists, blockquotes, fenced code and inline bold/italic/code/links. No HTML
// passthrough — everything is escaped, which keeps canvas layout and the
// preview dialog consistent and safe.

export interface MdRun {
  text: string;
  bold?: boolean;
  italic?: boolean;
  code?: boolean;
  link?: boolean;
  url?: string;
}

export type MdBlock =
  | { type: "heading"; level: number; runs: MdRun[]; blankBefore?: number }
  | { type: "paragraph"; runs: MdRun[]; blankBefore?: number }
  | { type: "list"; ordered: boolean; runs: MdRun[]; blankBefore?: number }
  | { type: "quote"; runs: MdRun[]; blankBefore?: number }
  | { type: "code"; text: string; blankBefore?: number };

const INLINE =
  /(\*\*[^*]+\*\*|\*[^*]+\*|_[^_]+_|`[^`]+`|\[[^\]]+\]\([^)]+\))/g;

function parseInline(text: string): MdRun[] {
  const runs: MdRun[] = [];
  let last = 0;
  for (const match of text.matchAll(INLINE)) {
    const index = match.index ?? 0;
    if (index > last) runs.push({ text: text.slice(last, index) });
    const token = match[0];
    if (token.startsWith("**")) {
      runs.push({ text: token.slice(2, -2), bold: true });
    } else if (token.startsWith("`")) {
      runs.push({ text: token.slice(1, -1), code: true });
    } else if (token.startsWith("[")) {
      const label = token.slice(1, token.indexOf("]"));
      const url = token.slice(token.indexOf("](") + 2, -1);
      runs.push({ text: label, link: true, url });
    } else {
      runs.push({ text: token.slice(1, -1), italic: true });
    }
    last = index + token.length;
  }
  if (last < text.length) runs.push({ text: text.slice(last) });
  return runs;
}

export function parseMarkdown(source: string): MdBlock[] {
  const lines = source.replace(/\r\n/g, "\n").split("\n");
  const blocks: MdBlock[] = [];
  let code: string[] | null = null;
  let codeBlankBefore = 0;
  let blankBefore = 0;

  for (const line of lines) {
    if (line.trimStart().startsWith("```")) {
      if (code === null) {
        code = [];
        codeBlankBefore = blankBefore;
        blankBefore = 0;
      } else {
        blocks.push({ type: "code", text: code.join("\n"), blankBefore: codeBlankBefore });
        code = null;
      }
      continue;
    }
    if (code !== null) {
      code.push(line);
      continue;
    }
    if (!line.trim()) {
      blankBefore++;
      continue;
    }

    const heading = /^(#{1,6})\s+(.*)$/.exec(line);
    if (heading) {
      blocks.push({
        type: "heading",
        level: heading[1].length,
        runs: parseInline(heading[2]),
        blankBefore,
      });
      blankBefore = 0;
      continue;
    }
    const quote = /^>\s?(.*)$/.exec(line);
    if (quote) {
      blocks.push({ type: "quote", runs: parseInline(quote[1]), blankBefore });
      blankBefore = 0;
      continue;
    }
    const list = /^\s*([-*+]|\d+[.)])\s+(.*)$/.exec(line);
    if (list) {
      blocks.push({
        type: "list",
        ordered: /\d/.test(list[1]),
        runs: parseInline(list[2]),
        blankBefore,
      });
      blankBefore = 0;
      continue;
    }
    blocks.push({ type: "paragraph", runs: parseInline(line.trim()), blankBefore });
    blankBefore = 0;
  }
  if (code !== null) {
    blocks.push({ type: "code", text: code.join("\n"), blankBefore: codeBlankBefore });
  }
  return blocks;
}

function escapeHtml(text: string): string {
  return text
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;");
}

function safeUrl(raw: string): string {
  const url = raw.trim();
  if (/^https?:\/\//i.test(url) || url.startsWith("/")) return url;
  return "#";
}

function renderRuns(runs: MdRun[]): string {
  return runs
    .map((run) => {
      let html = escapeHtml(run.text);
      if (run.code) html = `<code>${html}</code>`;
      if (run.bold) html = `<strong>${html}</strong>`;
      if (run.italic) html = `<em>${html}</em>`;
      if (run.link) {
        html = `<a href="${escapeHtml(safeUrl(run.url ?? ""))}" target="_blank" rel="noreferrer">${html}</a>`;
      }
      return html;
    })
    .join("");
}

export function renderMarkdownHtml(source: string): string {
  const blocks = parseMarkdown(source);
  const out: string[] = [];
  let listOpen = false;
  let listOrdered = false;

  const closeList = () => {
    if (listOpen) {
      out.push(listOrdered ? "</ol>" : "</ul>");
      listOpen = false;
    }
  };

  for (const block of blocks) {
    if (block.type !== "list") closeList();
    switch (block.type) {
      case "heading": {
        const level = Math.min(6, Math.max(1, block.level));
        out.push(`<h${level}>${renderRuns(block.runs)}</h${level}>`);
        break;
      }
      case "paragraph":
        out.push(`<p>${renderRuns(block.runs)}</p>`);
        break;
      case "quote":
        out.push(`<blockquote>${renderRuns(block.runs)}</blockquote>`);
        break;
      case "code":
        out.push(`<pre><code>${escapeHtml(block.text)}</code></pre>`);
        break;
      case "list":
        if (!listOpen || listOrdered !== block.ordered) {
          closeList();
          listOrdered = block.ordered;
          out.push(block.ordered ? "<ol>" : "<ul>");
          listOpen = true;
        }
        out.push(`<li>${renderRuns(block.runs)}</li>`);
        break;
    }
  }
  closeList();
  return out.join("");
}

function plainRuns(runs: MdRun[]): string {
  return runs.map((run) => run.text).join("");
}

// Plain-text projection of the supported markdown subset (no syntax markers,
// link URLs or HTML). Used by the copy-body actions; raw markdown remains
// available in the body editor.
export function renderMarkdownText(source: string): string {
  const blocks = parseMarkdown(source);
  const out: string[] = [];
  let listLines: string[] = [];
  let listOrdered = false;
  let orderedNo = 1;

  const flushList = () => {
    if (listLines.length === 0) return;
    out.push(listLines.join("\n"));
    listLines = [];
    orderedNo = 1;
  };

  for (const block of blocks) {
    if (block.type === "list") {
      if (listLines.length > 0 && listOrdered !== block.ordered) flushList();
      if (listLines.length === 0) listOrdered = block.ordered;
      const prefix = block.ordered ? `${orderedNo++}. ` : "- ";
      listLines.push(prefix + plainRuns(block.runs));
      continue;
    }
    flushList();
    const text = block.type === "code" ? block.text : plainRuns(block.runs);
    if (text) out.push(text);
  }
  flushList();
  return out.join("\n\n");
}
