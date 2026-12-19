package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newTestServer(t *testing.T) *Server {
	t.Helper()
	dir := t.TempDir()
	s, err := New(Options{
		Addr:      "127.0.0.1:0",
		Workspace: filepath.Join(dir, ".drevk"),
		Version:   "test",
		Commit:    "testcommit",
		Date:      "testdate",
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return s
}

func do(t *testing.T, h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	var rdr *strings.Reader
	if body != "" {
		rdr = strings.NewReader(body)
	} else {
		rdr = strings.NewReader("")
	}
	req := httptest.NewRequest(method, path, rdr)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestHealthAndVersion(t *testing.T) {
	s := newTestServer(t)
	rec := do(t, s.routes(), "GET", "/api/v1/health", "")
	if rec.Code != 200 {
		t.Fatalf("health status %d", rec.Code)
	}
	var h map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &h); err != nil {
		t.Fatal(err)
	}
	if h["status"] != "ok" || h["lab"] != "embedded" || h["version"] != "test" {
		t.Fatalf("unexpected health payload: %v", h)
	}
	rec = do(t, s.routes(), "GET", "/api/v1/version", "")
	if rec.Code != 200 {
		t.Fatalf("version status %d", rec.Code)
	}
}

func TestScenariosListAndDetail(t *testing.T) {
	s := newTestServer(t)
	rec := do(t, s.routes(), "GET", "/api/v1/scenarios", "")
	if rec.Code != 200 {
		t.Fatalf("scenarios status %d", rec.Code)
	}
	var resp struct {
		Families []struct {
			ScenarioID string `json:"scenario_id"`
		} `json:"families"`
		Cases []struct {
			CaseID     string `json:"case_id"`
			ScenarioID string `json:"scenario_id"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Families) == 0 || len(resp.Cases) == 0 {
		t.Fatal("expected embedded scenario fixtures")
	}
	fam := resp.Families[0].ScenarioID
	rec = do(t, s.routes(), "GET", "/api/v1/scenarios/"+fam, "")
	if rec.Code != 200 {
		t.Fatalf("scenario detail status %d", rec.Code)
	}
	rec = do(t, s.routes(), "GET", "/api/v1/scenarios/nope", "")
	if rec.Code != 404 {
		t.Fatalf("unknown scenario should 404, got %d", rec.Code)
	}
}

func TestRehearsalLifecycle(t *testing.T) {
	s := newTestServer(t)

	// Create a rehearsal for a known embedded case.
	rec := do(t, s.routes(), "POST", "/api/v1/rehearsals", `{"case_id":"s1-c1-benign","run_id":"test-run-1"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create rehearsal status %d body=%s", rec.Code, rec.Body.String())
	}
	var sum struct {
		RunID        string `json:"run_id"`
		CaseID       string `json:"case_id"`
		OracleResult string `json:"oracle_result"`
		JournalValid bool   `json:"journal_valid"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &sum); err != nil {
		t.Fatal(err)
	}
	if sum.RunID != "test-run-1" || sum.CaseID != "s1-c1-benign" {
		t.Fatalf("unexpected summary: %+v", sum)
	}
	if !sum.JournalValid {
		t.Fatal("expected valid journal")
	}

	// List rehearsals.
	rec = do(t, s.routes(), "GET", "/api/v1/rehearsals", "")
	if rec.Code != 200 {
		t.Fatalf("list status %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "test-run-1") {
		t.Fatal("list missing run")
	}

	// Report.
	rec = do(t, s.routes(), "GET", "/api/v1/rehearsals/test-run-1", "")
	if rec.Code != 200 {
		t.Fatalf("report status %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"schema_version": "drevk.report.v1"`) {
		t.Fatal("report body missing schema_version")
	}

	// Events + verify.
	rec = do(t, s.routes(), "GET", "/api/v1/rehearsals/test-run-1/events", "")
	if rec.Code != 200 {
		t.Fatalf("events status %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"verify"`) || !strings.Contains(rec.Body.String(), `"events"`) {
		t.Fatal("events body missing fields")
	}
	rec = do(t, s.routes(), "POST", "/api/v1/evidence/verify?run_id=test-run-1", "")
	if rec.Code != 200 {
		t.Fatalf("verify status %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"valid":true`) {
		t.Fatalf("verify should be valid: %s", rec.Body.String())
	}

	// Graph.
	rec = do(t, s.routes(), "GET", "/api/v1/rehearsals/test-run-1/graph", "")
	if rec.Code != 200 {
		t.Fatalf("graph status %d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"nodes"`) {
		t.Fatal("graph body missing nodes")
	}

	// Duplicate run id conflicts.
	rec = do(t, s.routes(), "POST", "/api/v1/rehearsals", `{"case_id":"s1-c1-benign","run_id":"test-run-1"}`)
	if rec.Code != http.StatusConflict {
		t.Fatalf("duplicate run should conflict, got %d", rec.Code)
	}

	// Missing case.
	rec = do(t, s.routes(), "POST", "/api/v1/rehearsals", `{"case_id":"nope"}`)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unknown case should 422, got %d", rec.Code)
	}
}

func TestRunIDTraversalRejected(t *testing.T) {
	s := newTestServer(t)
	for _, path := range []string{
		"/api/v1/rehearsals/..%2F..%2Fetc",
		"/api/v1/rehearsals/..",
		"/api/v1/rehearsals/bad%20id",
	} {
		rec := do(t, s.routes(), "GET", path, "")
		if rec.Code == 200 {
			t.Fatalf("%s should not return 200", path)
		}
	}
	rec := do(t, s.routes(), "POST", "/api/v1/evidence/verify?run_id=../../etc", "")
	if rec.Code == 200 {
		t.Fatal("verify accepted traversal run_id")
	}
}

func TestStaticFallback(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<html>app</html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "assets", "app.js"), []byte("console.log(1)"), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := New(Options{Addr: "127.0.0.1:0", Workspace: filepath.Join(dir, ".drevk"), StaticDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	rec := do(t, s.routes(), "GET", "/", "")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "app") {
		t.Fatalf("index failed: %d", rec.Code)
	}
	rec = do(t, s.routes(), "GET", "/app/scenarios", "")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "app") {
		t.Fatalf("SPA fallback failed: %d", rec.Code)
	}
	rec = do(t, s.routes(), "GET", "/assets/app.js", "")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "console.log") {
		t.Fatalf("asset failed: %d", rec.Code)
	}
}

func TestStaticAPIOnly(t *testing.T) {
	// Static resolution is cwd-relative; isolate it in an empty directory.
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(cwd) }()
	s := newTestServer(t)
	rec := do(t, s.routes(), "GET", "/", "")
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 without bundle, got %d", rec.Code)
	}
}
