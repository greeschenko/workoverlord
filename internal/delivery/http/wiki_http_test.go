package httpapi

import (
	"net/http"
	"testing"
)

func TestWikiLinksAutoCreateAndRenameOverHTTP(t *testing.T) {
	h := newServer(t)
	sourceID, source := createNote(t, h, `{"type":"info","title":"Wiki Source","body":"See [[Wiki Target|alias]]","privacy":"cloud-forbidden"}`)
	if source["body"] != "See [[Wiki Target|alias]]" {
		t.Fatalf("source create body: %+v", source)
	}

	_, snap := do(t, h, "GET", "/api/v1/graph", "")
	notes := snap["notes"].([]any)
	var targetID string
	for _, raw := range notes {
		n := raw.(map[string]any)
		if n["title"] == "Wiki Target" {
			targetID, _ = n["id"].(string)
			if n["type"] != "info" || n["privacy"] != "cloud-forbidden" {
				t.Fatalf("auto-created target: %+v", n)
			}
		}
	}
	if targetID == "" {
		t.Fatalf("target note was not auto-created: %+v", notes)
	}
	links := snap["wiki_links"].([]any)
	if len(links) != 1 {
		t.Fatalf("wiki_links: %+v", links)
	}
	link := links[0].(map[string]any)
	if link["from_id"] != sourceID || link["to_id"] != targetID || link["status"] != "resolved" || link["label"] != "alias" {
		t.Fatalf("wiki link projection: %+v", link)
	}

	// Rename target via HTTP: source body is rewritten.
	rec, _ := do(t, h, "PATCH", "/api/v1/notes/"+targetID, `{"title":"Wiki Renamed"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("rename: %d %s", rec.Code, rec.Body.String())
	}
	_, got := do(t, h, "GET", "/api/v1/notes/"+sourceID, "")
	if got["body"] != "See [[Wiki Renamed|alias]]" {
		t.Fatalf("source body after rename: %+v", got)
	}
	// Empty wiki_links is still an array on a fresh server.
	h2 := newServer(t)
	rec, empty := do(t, h2, "GET", "/api/v1/graph", "")
	if rec.Code != http.StatusOK || len(empty["wiki_links"].([]any)) != 0 {
		t.Fatalf("empty graph wiki_links: %d %+v", rec.Code, empty)
	}
}
