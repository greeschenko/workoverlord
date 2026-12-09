import { RangeSetBuilder, StateField, type EditorState } from "@codemirror/state";
import { Decoration, EditorView, type DecorationSet } from "@codemirror/view";

// CodeMirror's drawSelection layer paints a background behind selected text
// but leaves the text colour untouched. Mark the selected ranges so the theme
// can turn them white, giving the selection real contrast.
const selectedMark = Decoration.mark({ class: "cm-selected-text" });

function build(state: EditorState): DecorationSet {
  const builder = new RangeSetBuilder<Decoration>();
  const ranges = [...state.selection.ranges].sort((a, b) => a.from - b.from);
  for (const range of ranges) {
    if (!range.empty) builder.add(range.from, range.to, selectedMark);
  }
  return builder.finish();
}

export const selectedTextHighlight = StateField.define<DecorationSet>({
  create: build,
  update(value, tr) {
    if (tr.docChanged || tr.selection) return build(tr.state);
    return value.map(tr.changes);
  },
  provide: (field) => EditorView.decorations.from(field),
});
