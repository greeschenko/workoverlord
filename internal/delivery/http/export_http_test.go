package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"workoverlord/internal/application"
	"workoverlord/internal/domain"
)

func TestAdminExportJSON(t *testing.T) {
	h := newAttachmentServer(t)
	id, _ := createNote(t, h, `{"type":"info","title":"Portable note","body":"hello"}`)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/export?format=json", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("export status: %d %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); !strings.Contains(got, "application/json") {
		t.Fatalf("json content type: %q", got)
	}
	if got := rec.Header().Get("Content-Disposition"); !strings.Contains(got, ".json") {
		t.Fatalf("json filename: %q", got)
	}
	var bundle application.ExportBundle
	if err := json.Unmarshal(rec.Body.Bytes(), &bundle); err != nil {
		t.Fatal(err)
	}
	if bundle.Format != application.ExportFormat || bundle.Version != application.ExportVersion {
		t.Fatalf("bundle header: %+v", bundle)
	}
	if len(bundle.Notes) != 1 || bundle.Notes[0].ID != id || bundle.Notes[0].Body != "hello" {
		t.Fatalf("notes: %+v", bundle.Notes)
	}
}

func TestAdminExportMarkdownAndImportRoundtrip(t *testing.T) {
	source := newAttachmentServer(t)
	id, _ := createNote(t, source, `{"type":"info","title":"Portable note","body":"hello"}`)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/export?format=markdown", nil)
	rec := httptest.NewRecorder()
	source.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("export status: %d %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); !strings.Contains(got, "application/zip") {
		t.Fatalf("zip content type: %q", got)
	}
	if got := rec.Header().Get("Content-Disposition"); !strings.Contains(got, ".zip") {
		t.Fatalf("zip filename: %q", got)
	}

	target := newAttachmentServer(t)
	importReq := httptest.NewRequest(http.MethodPost, "/api/v1/admin/import?mode=merge", bytes.NewReader(rec.Body.Bytes()))
	importRec := httptest.NewRecorder()
	target.ServeHTTP(importRec, importReq)
	if importRec.Code != http.StatusOK {
		t.Fatalf("import status: %d %s", importRec.Code, importRec.Body.String())
	}
	var result application.ImportResult
	if err := json.Unmarshal(importRec.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.NotesCreated != 1 || result.Mode != application.ImportMerge {
		t.Fatalf("result: %+v", result)
	}

	_, got := do(t, target, "GET", "/api/v1/notes/"+id, "")
	if got["title"] != "Portable note" || got["body"] != "hello" {
		t.Fatalf("restored note: %+v", got)
	}
}

func TestAdminImportRejectsBadInput(t *testing.T) {
	h := newServer(t)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/import", strings.NewReader("{not json"))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("bad json status: %d %s", rec.Code, rec.Body.String())
	}
	var resp map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if errCode(t, resp) != "invalid_import" {
		t.Fatalf("bad json code: %+v", resp)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/v1/admin/import?mode=wat", strings.NewReader("{}"))
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest || errCode(t, parseJSONBody(t, rec)) != "invalid_import" {
		t.Fatalf("bad mode: %d %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/admin/export?format=xml", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest || errCode(t, parseJSONBody(t, rec)) != "invalid_export" {
		t.Fatalf("bad format: %d %s", rec.Code, rec.Body.String())
	}
}

func TestAdminImportRejectsCycle(t *testing.T) {
	h := newServer(t)
	a, _ := createNote(t, h, `{"type":"info","title":"A"}`)
	b, _ := createNote(t, h, `{"type":"info","title":"B"}`)
	rec, _ := do(t, h, "PUT", "/api/v1/relations", `{"from":"`+a+`","to":"`+b+`","kind":"part_of"}`)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("seed relation: %d", rec.Code)
	}

	bundle := application.ExportBundle{
		Format:  application.ExportFormat,
		Version: application.ExportVersion,
		Notes: []*domain.Note{{
			ID: "http-conflict-note", Type: domain.NoteTypeInfo, Title: "C",
			Privacy: domain.PrivacyPublic, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
		}},
		Relations: []domain.Relation{{FromID: b, ToID: a, Kind: domain.RelationPartOf}},
	}
	body, _ := json.Marshal(bundle)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/import", bytes.NewReader(body))
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict || errCode(t, parseJSONBody(t, rec)) != "import_conflict" {
		t.Fatalf("cycle status: %d %s", rec.Code, rec.Body.String())
	}
	rec, _ = do(t, h, "GET", "/api/v1/notes/http-conflict-note", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("failed import must not write: %d", rec.Code)
	}
}
