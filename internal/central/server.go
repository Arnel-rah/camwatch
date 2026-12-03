package central

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/Arnel-rah/camwatch/internal/report"
)

var ErrStaleReport = errors.New("report timestamp is older than stored report")

type Server struct {
	agents     map[string]string
	adminToken string
	dataDir    string
	mu         sync.Mutex
}

func NewServer(agents map[string]string, adminToken, dataDir string) (*Server, error) {
	if len(agents) == 0 {
		return nil, fmt.Errorf("at least one agent token must be configured")
	}
	for id, token := range agents {
		if !validAgentID(id) || len(token) < 32 {
			return nil, fmt.Errorf("invalid agent credentials for %q", id)
		}
	}
	if len(adminToken) < 32 {
		return nil, fmt.Errorf("admin token must contain at least 32 characters")
	}
	if strings.TrimSpace(dataDir) == "" {
		return nil, fmt.Errorf("report data directory is required")
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, fmt.Errorf("create report data directory: %w", err)
	}

	return &Server{
		agents:     cloneTokens(agents),
		adminToken: adminToken,
		dataDir:    dataDir,
	}, nil
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.WriteHeader(http.StatusOK)
		if r.Method == http.MethodGet {
			_, _ = io.WriteString(w, "ok\n")
		}
	})
	mux.HandleFunc("/api/v1/reports", s.handleReports)
	return mux
}

func (s *Server) handleReports(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		s.handleSubmit(w, r)
	case http.MethodGet:
		s.handleList(w, r)
	default:
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleSubmit(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/api/v1/reports" {
		http.NotFound(w, r)
		return
	}
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		http.Error(w, "Content-Type must be application/json", http.StatusUnsupportedMediaType)
		return
	}
	body := http.MaxBytesReader(w, r.Body, report.MaxReportBytes)
	defer body.Close()

	var batch report.Batch
	decoder := json.NewDecoder(body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&batch); err != nil {
		http.Error(w, "invalid report JSON", http.StatusBadRequest)
		return
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		http.Error(w, "request must contain one JSON document", http.StatusBadRequest)
		return
	}
	if err := report.Validate(batch); err != nil {
		http.Error(w, "invalid report: "+err.Error(), http.StatusBadRequest)
		return
	}
	token, ok := bearerToken(r)
	if !ok || !constantTimeEqual(s.agents[batch.SiteID], token) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if err := s.save(batch); err != nil {
		if errors.Is(err, ErrStaleReport) {
			http.Error(w, "report timestamp is older than stored report", http.StatusConflict)
			return
		}
		http.Error(w, "could not store report", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

func (s *Server) handleList(w http.ResponseWriter, r *http.Request) {
	token, ok := bearerToken(r)
	if !ok || !constantTimeEqual(s.adminToken, token) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	reports, err := s.loadAll()
	if err != nil {
		http.Error(w, "could not load reports", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(reports); err != nil {
		return
	}
}

func (s *Server) save(batch report.Batch) error {
	data, err := json.Marshal(batch)
	if err != nil {
		return fmt.Errorf("marshal report: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	currentPath := filepath.Join(s.dataDir, batch.SiteID+".json")
	currentData, readErr := os.ReadFile(currentPath)
	if readErr == nil {
		var current report.Batch
		if err := json.Unmarshal(currentData, &current); err != nil {
			return fmt.Errorf("decode existing report for %q: %w", batch.SiteID, err)
		}
		if batch.GeneratedAt.Before(current.GeneratedAt) {
			return ErrStaleReport
		}
	} else if !os.IsNotExist(readErr) {
		return fmt.Errorf("read existing report for %q: %w", batch.SiteID, readErr)
	}

	tmp, err := os.CreateTemp(s.dataDir, ".report-*.tmp")
	if err != nil {
		return fmt.Errorf("create report file: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return fmt.Errorf("set report file permissions: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("write report: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("sync report: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close report: %w", err)
	}
	if err := os.Rename(tmpName, currentPath); err != nil {
		return fmt.Errorf("publish report: %w", err)
	}
	return nil
}

func (s *Server) loadAll() ([]report.Batch, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	ids := make([]string, 0, len(s.agents))
	for id := range s.agents {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	reports := make([]report.Batch, 0, len(ids))
	for _, id := range ids {
		data, err := os.ReadFile(filepath.Join(s.dataDir, id+".json"))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("read report for %q: %w", id, err)
		}
		var batch report.Batch
		if err := json.Unmarshal(data, &batch); err != nil {
			return nil, fmt.Errorf("decode report for %q: %w", id, err)
		}
		reports = append(reports, batch)
	}
	return reports, nil
}

func bearerToken(r *http.Request) (string, bool) {
	value := r.Header.Get("Authorization")
	token, found := strings.CutPrefix(value, "Bearer ")
	return token, found && token != ""
}

func constantTimeEqual(expected, provided string) bool {
	if expected == "" || provided == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(expected), []byte(provided)) == 1
}

func cloneTokens(tokens map[string]string) map[string]string {
	cloned := make(map[string]string, len(tokens))
	for id, token := range tokens {
		cloned[id] = token
	}
	return cloned
}
