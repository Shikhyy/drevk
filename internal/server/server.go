// Package server implements `drevk serve`: a localhost-only HTTP server that
// exposes the deterministic engine over a versioned REST API and serves the
// built web frontend. It never executes arbitrary commands, contacts
// external targets, or exposes the unrestricted MCP gateway.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	drevkassets "github.com/Shikhyy/drevk"
	"github.com/Shikhyy/drevk/internal/evidence"
	"github.com/Shikhyy/drevk/internal/report"
	"github.com/Shikhyy/drevk/internal/scenario"
	"github.com/Shikhyy/drevk/internal/simulator"
)

// Options configures the local server.
type Options struct {
	Addr         string // listen address; must be loopback
	Workspace    string // directory holding runs/ (default .drevk)
	Version      string
	Commit       string
	Date         string
	ScenariosDir string   // optional override; empty uses ./scenarios or embedded
	StaticDir    string   // optional frontend bundle dir; auto-detected when empty
}

// Server is the drevk local HTTP runtime.
type Server struct {
	opts      Options
	reg       *scenario.Registry
	scenFS    fs.FS
	scenRoot  string
	runs      string // <workspace>/runs
	staticDir string // resolved frontend bundle directory ("" = API only)
	http      *http.Server
}

var runIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)

// New validates options and loads the scenario registry.
func New(opts Options) (*Server, error) {
	if opts.Addr == "" {
		opts.Addr = "127.0.0.1:8642"
	}
	if opts.Workspace == "" {
		opts.Workspace = ".drevk"
	}
	runs := filepath.Join(opts.Workspace, "runs")
	if err := os.MkdirAll(runs, 0o750); err != nil {
		return nil, fmt.Errorf("create workspace: %w", err)
	}
	abs, err := filepath.Abs(opts.Workspace)
	if err == nil {
		opts.Workspace = abs
		runs = filepath.Join(abs, "runs")
	}

	var fsys fs.FS
	root := "scenarios"
	if opts.ScenariosDir != "" {
		info, err := os.Stat(opts.ScenariosDir)
		if err != nil || !info.IsDir() {
			return nil, fmt.Errorf("scenario directory %q is not readable", opts.ScenariosDir)
		}
		fsys = os.DirFS(opts.ScenariosDir)
		root = "."
	} else if info, err := os.Stat("scenarios"); err == nil && info.IsDir() {
		fsys = os.DirFS("scenarios")
		root = "."
	} else {
		fsys = drevkassets.Scenarios
	}
	reg, err := scenario.LoadFS(fsys, root)
	if err != nil {
		return nil, fmt.Errorf("load scenarios: %w", err)
	}

	s := &Server{opts: opts, reg: reg, scenFS: fsys, scenRoot: root, runs: runs, staticDir: resolveStaticDir(opts.StaticDir)}
	s.http = &http.Server{
		Addr:              opts.Addr,
		Handler:           s.routes(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    32 << 10,
	}
	return s, nil
}

// Addr returns the bound listen address.
func (s *Server) Addr() string { return s.http.Addr }

// Shutdown gracefully stops the server.
func (s *Server) Shutdown(ctx context.Context) error { return s.http.Shutdown(ctx) }

// Serve runs until the server stops or the process exits. Use Shutdown for
// graceful termination.
func (s *Server) Serve() error {
	if err := s.assertLoopback(); err != nil {
		return err
	}
	ln, err := net.Listen("tcp", s.http.Addr)
	if err != nil {
		return err
	}
	if s.staticDir != "" {
		fmt.Fprintf(os.Stderr, "drevk serve: frontend %s\n", s.staticDir)
	} else {
		fmt.Fprintln(os.Stderr, "drevk serve: no frontend bundle found (API only; build web/ or use Vite dev)")
	}
	fmt.Fprintf(os.Stderr, "drevk serve listening on http://%s (workspace %s)\n", ln.Addr().String(), s.opts.Workspace)
	return s.http.Serve(ln)
}

// resolveStaticDir finds the built frontend. Candidates cover a repo checkout
// (web build output), an installed layout (dist/ next to the binary) and an
// explicit override.
func resolveStaticDir(explicit string) string {
	candidates := []string{}
	if explicit != "" {
		candidates = append(candidates, explicit)
	}
	candidates = append(candidates,
		"internal/server/dist",
		"web/dist",
		"dist",
		"../web/dist",
	)
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		candidates = append(candidates, filepath.Join(dir, "dist"), filepath.Join(dir, "web", "dist"))
	}
	for _, c := range candidates {
		if st, err := os.Stat(filepath.Join(c, "index.html")); err == nil && !st.IsDir() {
			abs, err := filepath.Abs(c)
			if err == nil {
				return abs
			}
			return c
		}
	}
	return ""
}

// FrontendDir exposes the resolved static directory (for tests/diagnostics).
func (s *Server) FrontendDir() string { return s.staticDir }

func (s *Server) assertLoopback() error {
	host, _, err := net.SplitHostPort(s.http.Addr)
	if err != nil {
		return fmt.Errorf("invalid listen address %q: %w", s.http.Addr, err)
	}
	if strings.EqualFold(host, "localhost") {
		return nil
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return fmt.Errorf("refusing to bind non-loopback address %q; use 127.0.0.1 or localhost", host)
	}
	return nil
}

func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/health", s.handleHealth)
	mux.HandleFunc("GET /api/v1/version", s.handleVersion)
	mux.HandleFunc("GET /api/v1/scenarios", s.handleScenarios)
	mux.HandleFunc("GET /api/v1/scenarios/{id}", s.handleScenario)
	mux.HandleFunc("GET /api/v1/rehearsals", s.handleListRehearsals)
	mux.HandleFunc("POST /api/v1/rehearsals", s.handleCreateRehearsal)
	mux.HandleFunc("GET /api/v1/rehearsals/{id}", s.handleRehearsalReport)
	mux.HandleFunc("GET /api/v1/rehearsals/{id}/events", s.handleRehearsalEvents)
	mux.HandleFunc("GET /api/v1/rehearsals/{id}/graph", s.handleRehearsalGraph)
	mux.HandleFunc("POST /api/v1/evidence/verify", s.handleVerifyEvidence)
	mux.HandleFunc("/", s.handleStatic)
	return securityHeaders(mux)
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy",
			"default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; "+
				"img-src 'self' data:; font-src 'self'; connect-src 'self'; "+
				"frame-ancestors 'none'; base-uri 'self'; form-action 'self'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"status":    "ok",
		"version":   s.opts.Version,
		"commit":    s.opts.Commit,
		"lab":       "embedded",
		"workspace": s.opts.Workspace,
	})
}

func (s *Server) handleVersion(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"name":    "drevk",
		"version": s.opts.Version,
		"commit":  s.opts.Commit,
		"date":    s.opts.Date,
	})
}

func (s *Server) handleScenarios(w http.ResponseWriter, _ *http.Request) {
	cases := s.reg.Cases()
	// Ensure empty slices serialize as [] not null.
	if cases == nil {
		cases = []scenario.Manifest{}
	}
	fams := s.reg.Families()
	if fams == nil {
		fams = []scenario.Manifest{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"families": fams,
		"cases":    cases,
	})
}

func (s *Server) handleScenario(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	fam, ok := s.reg.Family(id)
	if !ok {
		writeError(w, http.StatusNotFound, "unknown scenario family")
		return
	}
	cases := s.reg.CasesForFamily(id)
	if cases == nil {
		cases = []scenario.Manifest{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"family": fam, "cases": cases})
}

// runDir resolves a run id to its directory, rejecting traversal.
func (s *Server) runDir(id string) (string, error) {
	if !runIDPattern.MatchString(id) || strings.Contains(id, "..") {
		return "", errors.New("invalid run id")
	}
	return filepath.Join(s.runs, id), nil
}

type runSummary struct {
	RunID        string `json:"run_id"`
	CaseID       string `json:"case_id"`
	ScenarioID   string `json:"scenario_id"`
	Lab          string `json:"lab"`
	OracleResult string `json:"oracle_result"`
	Events       int    `json:"events"`
	JournalValid bool   `json:"journal_valid"`
	GeneratedAt  string `json:"generated_at"`
	Dir          string `json:"dir"`
}

func (s *Server) handleListRehearsals(w http.ResponseWriter, _ *http.Request) {
	entries, err := os.ReadDir(s.runs)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"runs": []runSummary{}})
		return
	}
	var out []runSummary
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(s.runs, e.Name())
		rep, err := report.ReadReport(filepath.Join(dir, "report.json"))
		if err != nil {
			continue // incomplete run directory; skip
		}
		out = append(out, runSummary{
			RunID:        rep.Run.RunID,
			CaseID:       rep.Scenario.CaseID,
			ScenarioID:   rep.Scenario.ScenarioID,
			Lab:          rep.Run.Lab,
			OracleResult: rep.Oracle.Result,
			Events:       rep.Journal.EventCount,
			JournalValid: rep.Journal.Valid,
			GeneratedAt:  rep.GeneratedAt,
			Dir:          dir,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].GeneratedAt > out[j].GeneratedAt })
	if out == nil {
		out = []runSummary{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"runs": out})
}

type createRehearsalRequest struct {
	ScenarioID string `json:"scenario_id"`
	CaseID     string `json:"case_id"`
	RunID      string `json:"run_id"`
}

func (s *Server) handleCreateRehearsal(w http.ResponseWriter, r *http.Request) {
	var req createRehearsalRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10))
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if req.CaseID == "" && req.ScenarioID == "" {
		writeError(w, http.StatusBadRequest, "case_id or scenario_id is required")
		return
	}
	runID := req.RunID
	if runID == "" {
		runID = "run-" + time.Now().UTC().Format("20060102T150405")
	}
	if !runIDPattern.MatchString(runID) || strings.Contains(runID, "..") {
		writeError(w, http.StatusBadRequest, "invalid run_id")
		return
	}
	outDir := filepath.Join(s.runs, runID)
	if _, err := os.Stat(outDir); err == nil {
		writeError(w, http.StatusConflict, "run_id already exists")
		return
	}
	// Rehearsals always run in the deterministic embedded lab. The API does
	// not expose docker labs, gateways, or arbitrary parameters.
	res, err := simulator.Run(simulator.RunOptions{
		ScenariosDir: s.scenRoot,
		ScenariosFS:  s.scenFS,
		ScenarioID:   req.ScenarioID,
		CaseID:       req.CaseID,
		OutDir:       outDir,
		RunID:        runID,
		Lab:          simulator.NewEmbeddedLab(),
	})
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, runSummary{
		RunID:        res.Report.Run.RunID,
		CaseID:       res.Report.Scenario.CaseID,
		ScenarioID:   res.Report.Scenario.ScenarioID,
		Lab:          res.Report.Run.Lab,
		OracleResult: res.Report.Oracle.Result,
		Events:       res.Report.Journal.EventCount,
		JournalValid: res.Report.Journal.Valid,
		GeneratedAt:  res.Report.GeneratedAt,
		Dir:          outDir,
	})
}

func (s *Server) handleRehearsalReport(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	dir, err := s.runDir(id)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	data, err := os.ReadFile(filepath.Join(dir, "report.json"))
	if err != nil {
		writeError(w, http.StatusNotFound, "report not found")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = w.Write(data)
}

func (s *Server) handleRehearsalEvents(w http.ResponseWriter, r *http.Request) {
	dir, err := s.runDir(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	events, verify, err := evidence.ReadJournalFile(filepath.Join(dir, "evidence.jsonl"))
	if err != nil {
		writeError(w, http.StatusNotFound, "journal not found")
		return
	}
	if events == nil {
		events = []evidence.Event{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": events, "verify": verify})
}

func (s *Server) handleRehearsalGraph(w http.ResponseWriter, r *http.Request) {
	dir, err := s.runDir(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	data, err := os.ReadFile(filepath.Join(dir, "graph.json"))
	if err != nil {
		writeError(w, http.StatusNotFound, "graph not found")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = w.Write(data)
}

func (s *Server) handleVerifyEvidence(w http.ResponseWriter, r *http.Request) {
	runID := r.URL.Query().Get("run_id")
	if runID == "" {
		writeError(w, http.StatusBadRequest, "run_id query parameter is required")
		return
	}
	dir, err := s.runDir(runID)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	res, err := evidence.VerifyFileJournal(filepath.Join(dir, "evidence.jsonl"))
	if err != nil {
		writeError(w, http.StatusNotFound, "journal not found")
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// handleStatic serves the built frontend with SPA fallback to index.html.
func (s *Server) handleStatic(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if s.staticDir == "" {
		writeError(w, http.StatusServiceUnavailable,
			"frontend not built — run `npm run build` in web/ or use the Vite dev server")
		return
	}
	rel := strings.TrimPrefix(r.URL.Path, "/")
	if rel == "" {
		rel = "index.html"
	}
	clean := filepath.Clean(rel)
	if strings.HasPrefix(clean, "..") || filepath.IsAbs(clean) {
		writeError(w, http.StatusBadRequest, "invalid path")
		return
	}
	full := filepath.Join(s.staticDir, clean)
	if st, err := os.Stat(full); err == nil && !st.IsDir() {
		s.serveFile(w, r, full, st, clean == "index.html")
		return
	}
	// SPA fallback: unknown non-file routes get the app shell.
	idx := filepath.Join(s.staticDir, "index.html")
	if st, err := os.Stat(idx); err == nil {
		s.serveFile(w, r, idx, st, true)
		return
	}
	writeError(w, http.StatusServiceUnavailable, "frontend bundle missing index.html")
}

func (s *Server) serveFile(w http.ResponseWriter, r *http.Request, path string, st os.FileInfo, noCache bool) {
	w.Header().Set("Content-Type", contentType(path))
	if noCache {
		w.Header().Set("Cache-Control", "no-cache")
	} else {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	}
	http.ServeFile(w, r, path)
}

func contentType(p string) string {
	switch strings.ToLower(filepath.Ext(p)) {
	case ".html":
		return "text/html; charset=utf-8"
	case ".js", ".mjs":
		return "text/javascript; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".json":
		return "application/json; charset=utf-8"
	case ".svg":
		return "image/svg+xml"
	case ".png":
		return "image/png"
	case ".woff2":
		return "font/woff2"
	case ".ico":
		return "image/x-icon"
	case ".txt":
		return "text/plain; charset=utf-8"
	default:
		return "application/octet-stream"
	}
}
