package httpapi

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestSearchEndpoint(t *testing.T) {
	h := newServer(t)
	createNote(t, h, `{"type":"info","title":"Shipping docs","body":"about parcels"}`)
	createNote(t, h, `{"type":"task","title":"Notes","body":"how to ship a crate"}`)
	createNote(t, h, `{"type":"info","title":"Taxes","body":"nothing"}`)

	rec, resp := do(t, h, "GET", "/api/v1/search?q=ship", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status: %d body=%s", rec.Code, rec.Body.String())
	}
	if resp["query"] != "ship" {
		t.Fatalf("query echo: %+v", resp["query"])
	}
	hits, ok := resp["hits"].([]any)
	if !ok || len(hits) != 2 {
		t.Fatalf("expected 2 hits, got %+v", resp["hits"])
	}
	first := hits[0].(map[string]any)
	if first["note"].(map[string]any)["title"] != "Shipping docs" {
		t.Fatalf("title match must rank first, got %+v", first)
	}
	fields, ok := first["fields"].([]any)
	if !ok || len(fields) == 0 {
		t.Fatalf("hits must carry matched fields, got %+v", first)
	}
	if score, ok := first["score"].(float64); !ok || score <= 0 || score > 1 {
		t.Fatalf("score must be a normalized [0,1] number, got %+v", first["score"])
	}
}

func TestSearchEmptyQuery(t *testing.T) {
	h := newServer(t)
	for _, path := range []string{"/api/v1/search", "/api/v1/search?q=", "/api/v1/search?q=%20%20"} {
		rec, resp := do(t, h, "GET", path, "")
		if rec.Code != http.StatusBadRequest || errCode(t, resp) != "invalid_search_query" {
			t.Fatalf("%s: expected 400 invalid_search_query, got %d %+v", path, rec.Code, resp)
		}
	}
}

func TestSearchBadQueryParams(t *testing.T) {
	h := newServer(t)
	for _, path := range []string{"/api/v1/search?q=ship&limit=abc", "/api/v1/search?q=ship&limit=-1"} {
		rec, resp := do(t, h, "GET", path, "")
		if rec.Code != http.StatusBadRequest || errCode(t, resp) != "bad_request" {
			t.Fatalf("%s: expected 400 bad_request, got %d %+v", path, rec.Code, resp)
		}
	}
	rec, resp := do(t, h, "GET", "/api/v1/search?q=ship&type=bogus", "")
	if rec.Code != http.StatusBadRequest || errCode(t, resp) != "invalid_note_type" {
		t.Fatalf("unknown type: expected 400 invalid_note_type, got %d %+v", rec.Code, resp)
	}
}

func TestSearchFilters(t *testing.T) {
	h := newServer(t)
	createNote(t, h, `{"type":"task","title":"Shipping task","tags":["delivery"]}`)
	createNote(t, h, `{"type":"info","title":"Shipping info"}`)

	_, resp := do(t, h, "GET", "/api/v1/search?q=ship&type=task", "")
	hits := resp["hits"].([]any)
	if len(hits) != 1 || hits[0].(map[string]any)["note"].(map[string]any)["type"] != "task" {
		t.Fatalf("type filter: %+v", resp["hits"])
	}

	_, resp = do(t, h, "GET", "/api/v1/search?q=ship&tag=delivery", "")
	hits = resp["hits"].([]any)
	if len(hits) != 1 || hits[0].(map[string]any)["note"].(map[string]any)["tags"].([]any)[0] != "delivery" {
		t.Fatalf("tag filter: %+v", resp["hits"])
	}
}

func TestSearchLimit(t *testing.T) {
	h := newServer(t)
	for i := 0; i < 3; i++ {
		createNote(t, h, fmt.Sprintf(`{"type":"info","title":"Shipping limit %d"}`, i+1))
	}
	_, resp := do(t, h, "GET", "/api/v1/search?q=ship&limit=2", "")
	hits := resp["hits"].([]any)
	if len(hits) != 2 {
		t.Fatalf("limit must cap hits, got %d", len(hits))
	}
}

func TestSearchEmptySerializesAsArray(t *testing.T) {
	h := newServer(t)
	rec, resp := do(t, h, "GET", "/api/v1/search?q=zzznope7x", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status: %d", rec.Code)
	}
	if hits, ok := resp["hits"].([]any); !ok || len(hits) != 0 {
		t.Fatalf("empty hits must serialize as [], got %s", rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"hits":[]`) {
		t.Fatalf("hits must be a JSON array, got %s", rec.Body.String())
	}
}

func TestSearchPrefixAndCaseInsensitive(t *testing.T) {
	h := newServer(t)
	createNote(t, h, `{"type":"info","title":"Shipping manifests"}`)
	// "SHIP" must prefix-match "Shipping" through the whole stack.
	_, resp := do(t, h, "GET", "/api/v1/search?q=SHIP", "")
	hits := resp["hits"].([]any)
	if len(hits) != 1 || hits[0].(map[string]any)["note"].(map[string]any)["title"] != "Shipping manifests" {
		t.Fatalf("prefix/case match: %+v", resp["hits"])
	}
}

func TestSearchInlineOperatorsAndFilters(t *testing.T) {
	h := newServer(t)
	createNote(t, h, `{"type":"task","title":"Shipping task","tags":["delivery","urgent"],"privacy":"local-ai","task":{"status":"in_progress","importance":3,"effort_min":10}}`)
	createNote(t, h, `{"type":"goal","title":"Shipping goal","tags":["delivery"]}`)
	createNote(t, h, `{"type":"info","title":"Shipping info","tags":["delivery"]}`)

	_, resp := do(t, h, "GET", "/api/v1/search?q=ship+type:task+tag:delivery+status:in_progress+privacy:local-ai", "")
	hits := resp["hits"].([]any)
	if len(hits) != 1 || hits[0].(map[string]any)["note"].(map[string]any)["title"] != "Shipping task" {
		t.Fatalf("inline operators: %+v", resp["hits"])
	}

	_, resp = do(t, h, "GET", "/api/v1/search?q=ship&type=task&type=goal&tag=delivery&tag=urgent", "")
	hits = resp["hits"].([]any)
	if len(hits) != 1 || hits[0].(map[string]any)["note"].(map[string]any)["title"] != "Shipping task" {
		t.Fatalf("explicit multi filters: %+v", resp["hits"])
	}

	// Filters-only query returns every matching live note.
	_, resp = do(t, h, "GET", "/api/v1/search?q=tag:delivery+type:goal", "")
	hits = resp["hits"].([]any)
	if len(hits) != 1 || hits[0].(map[string]any)["note"].(map[string]any)["title"] != "Shipping goal" {
		t.Fatalf("filters-only query: %+v", resp["hits"])
	}

	rec, resp := do(t, h, "GET", "/api/v1/search?q=ship+unknown:value", "")
	if rec.Code != http.StatusBadRequest || errCode(t, resp) != "invalid_search_query" {
		t.Fatalf("unknown operator: %d %+v", rec.Code, resp)
	}
	rec, resp = do(t, h, "GET", "/api/v1/search?q=ship&privacy=bogus", "")
	if rec.Code != http.StatusBadRequest || errCode(t, resp) != "invalid_privacy" {
		t.Fatalf("bad privacy filter: %d %+v", rec.Code, resp)
	}
	rec, resp = do(t, h, "GET", "/api/v1/search?q=ship&status=bogus", "")
	if rec.Code != http.StatusBadRequest || errCode(t, resp) != "invalid_task_status" {
		t.Fatalf("bad status filter: %d %+v", rec.Code, resp)
	}
}
