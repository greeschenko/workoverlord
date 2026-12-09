import { HighlightStyle, syntaxHighlighting } from "@codemirror/language";
import { EditorView } from "@codemirror/view";
import { tags as t } from "@lezer/highlight";

// CodeMirror theme matching the app palette (MUI dark + canvas colors), so the
// body editor does not look like a foreign light widget.
export const workoverlordTheme = [
  EditorView.theme(
    {
      "&": { color: "#d5deeb", backgroundColor: "#0f131a", height: "100%" },
      ".cm-content": { caretColor: "#7aa2f7" },
      ".cm-cursor, .cm-dropCursor": { borderLeftColor: "#7aa2f7" },
      "&.cm-focused .cm-selectionBackground, .cm-selectionBackground, .cm-content ::selection": {
        backgroundColor: "#2f6feb",
      },
      ".cm-selected-text": { color: "#ffffff !important" },
      ".cm-content ::selection": { color: "#ffffff" },
      ".cm-gutters": {
        backgroundColor: "#121821",
        color: "#56637a",
        border: "none",
      },
      ".cm-activeLine": { backgroundColor: "#161d28" },
      ".cm-activeLineGutter": { backgroundColor: "#1a2230" },
      ".cm-scroller": { overflow: "auto" },
      ".cm-vim-panel": {
        backgroundColor: "#161c26",
        color: "#e6edf7",
        fontFamily: "monospace",
        padding: "2px 8px",
      },
      ".cm-vim-panel input": {
        color: "#e6edf7",
        caretColor: "#7aa2f7",
        backgroundColor: "transparent",
      },
      ".cm-vim-panel input::placeholder": { color: "#8b98ab" },
      ".cm-fat-cursor": { background: "#7aa2f7 !important" },
    },
    { dark: true },
  ),
  syntaxHighlighting(
    HighlightStyle.define([
      { tag: t.heading, color: "#7aa2f7", fontWeight: "bold" },
      { tag: t.strong, fontWeight: "bold" },
      { tag: t.emphasis, fontStyle: "italic" },
      { tag: [t.link, t.url], color: "#2ac3de" },
      { tag: t.monospace, color: "#e0af68" },
      { tag: t.list, color: "#9ece6a" },
      { tag: t.quote, color: "#8b98ab", fontStyle: "italic" },
      { tag: t.comment, color: "#56637a" },
      { tag: [t.keyword, t.operator], color: "#bb9af7" },
      { tag: [t.string, t.special(t.string)], color: "#9ece6a" },
      { tag: [t.number, t.bool], color: "#e0af68" },
    ]),
  ),
];
