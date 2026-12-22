package domain

import (
	"reflect"
	"testing"
)

func TestParseWikiLinks(t *testing.T) {
	body := "See [[Target Note]], [[  Alias Note  |  display text  ]] and `[[code]]`.\n\n```md\n[[fenced]]\n```\nEmpty [[]] and [[   ]] stay text.\n`two [[inline]]` and [[Unicode-Нотатка]]."
	refs := ParseWikiLinks(body)
	if len(refs) != 3 {
		t.Fatalf("refs: %+v", refs)
	}
	if refs[0].Target != "Target Note" || refs[0].Label != "Target Note" || refs[0].HasAlias {
		t.Fatalf("plain ref: %+v", refs[0])
	}
	if refs[1].Target != "Alias Note" || refs[1].Alias != "display text" || refs[1].Label != "display text" || !refs[1].HasAlias {
		t.Fatalf("alias ref: %+v", refs[1])
	}
	if refs[2].Target != "Unicode-Нотатка" {
		t.Fatalf("unicode ref: %+v", refs[2])
	}
	for _, ref := range refs {
		raw := body[ref.Start:ref.End]
		if raw[0:2] != "[[" || raw[len(raw)-2:] != "]]" {
			t.Fatalf("bad span %d..%d = %q", ref.Start, ref.End, raw)
		}
	}
}

func TestResolveWikiLinks(t *testing.T) {
	mk := func(id, title string, body string, deleted bool) *Note {
		n, _ := NewNote(id, NoteTypeInfo, title)
		n.Body = body
		if deleted {
			n.SoftDelete(alwaysNow())
		}
		return n
	}
	notes := []*Note{
		mk("a", "Target", "", false),
		mk("b", "target", "", false),
		mk("c", "Other", "", false),
		mk("src", "Source", "[[Target]] [[TARGET]] [[Other|Alias]] [[Missing]] [[Gone]] [[Source]]", false),
		mk("gone", "Gone", "", true),
	}
	links := ResolveWikiLinks(notes)
	type want struct {
		from, target, label, to, status string
	}
	expected := []want{
		{"src", "Gone", "Gone", "", "missing"},
		{"src", "Missing", "Missing", "", "missing"},
		{"src", "Other", "Alias", "c", "resolved"},
		{"src", "Source", "Source", "src", "resolved"},
		{"src", "TARGET", "TARGET", "", "ambiguous"},
		{"src", "Target", "Target", "a", "resolved"},
	}
	if len(links) != len(expected) {
		t.Fatalf("links: %+v", links)
	}
	for i, e := range expected {
		l := links[i]
		if l.FromID != e.from || l.Target != e.target || l.Label != e.label || l.ToID != e.to || string(l.Status) != e.status {
			t.Fatalf("link[%d] = %+v want %+v", i, l, e)
		}
	}
	// Empty / deleted-source inputs still return a non-nil empty slice.
	if got := ResolveWikiLinks(nil); got == nil || len(got) != 0 {
		t.Fatalf("empty links: %#v", got)
	}
}

func TestRewriteWikiLinksPreservesAliasAndCode(t *testing.T) {
	body := "Перше [[Old]] і [[  Old  | my alias ]] але `[[Old]]`.\n```\n[[Old]]\n```\nТа [[Old]]."
	refs := ParseWikiLinks(body)
	got := RewriteWikiLinks(body, refs, "New Title")
	want := "Перше [[New Title]] і [[New Title|my alias]] але `[[Old]]`.\n```\n[[Old]]\n```\nТа [[New Title]]."
	if got != want {
		t.Fatalf("rewrite:\n got: %q\nwant: %q", got, want)
	}
	if !reflect.DeepEqual(ParseWikiLinks(got)[0].Target, "New Title") {
		t.Fatalf("rewritten body does not parse: %+v", ParseWikiLinks(got))
	}
}
