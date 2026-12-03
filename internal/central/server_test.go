package central

import (
	"bytes"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Arnel-rah/camwatch/internal/checker"
	"github.com/Arnel-rah/camwatch/internal/report"
)

const (
	testAgentToken = "agent-token-0123456789abcdef012345"
	testAdminToken = "admin-token-0123456789abcdef0123"
)

func TestAPIStoresAndListsReportsWithSeparateCredentials(t *testing.T) {
	api, err := NewServer(map[string]string{"site-a": testAgentToken}, testAdminToken, t.TempDir())
	if err != nil {
		t.Fatalf("NewServer() error = %v", err)
	}
	handler := api.Handler()
	batch := report.NewBatch("site-a", []checker.Diagnosis{{
		Device: checker.Device{Name: "Camera", IP: "192.168.1.10", Port: 554, Type: checker.DeviceCamera},
		Level:  checker.LevelStream,
		Status: checker.StatusUp,
	}}, time.Second)
	body, err := json.Marshal(batch)
	if err != nil {
		t.Fatal(err)
	}

	post := httptest.NewRequest(http.MethodPost, "/api/v1/reports", bytes.NewReader(body))
	post.Header.Set("Content-Type", "application/json; charset=utf-8")
	post.Header.Set("Authorization", "Bearer "+testAgentToken)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, post)
	if response.Code != http.StatusAccepted {
		t.Fatalf("POST status = %d, want %d: %s", response.Code, http.StatusAccepted, response.Body.String())
	}

	if _, err := os.Stat(filepath.Join(api.dataDir, "site-a.json")); err != nil {
		t.Fatalf("report was not persisted: %v", err)
	}
	stored, err := os.ReadFile(filepath.Join(api.dataDir, "site-a.json"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(stored, []byte(testAgentToken)) || bytes.Contains(stored, []byte(testAdminToken)) {
		t.Fatal("stored report unexpectedly contains an API token")
	}

	get := httptest.NewRequest(http.MethodGet, "/api/v1/reports", nil)
	get.Header.Set("Authorization", "Bearer "+testAdminToken)
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, get)
	if response.Code != http.StatusOK {
		t.Fatalf("GET status = %d, want %d", response.Code, http.StatusOK)
	}
	var reports []report.Batch
	if err := json.Unmarshal(response.Body.Bytes(), &reports); err != nil {
		t.Fatalf("decode API response: %v", err)
	}
	if len(reports) != 1 || reports[0].SiteID != "site-a" {
		t.Fatalf("reports = %+v, want latest report for site-a", reports)
	}

	get.Header.Set("Authorization", "Bearer "+testAgentToken)
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, get)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("agent GET status = %d, want %d", response.Code, http.StatusUnauthorized)
	}
}

func TestHTTPSAgentReportIntegration(t *testing.T) {
	api, err := NewServer(map[string]string{"site-a": testAgentToken}, testAdminToken, t.TempDir())
	if err != nil {
		t.Fatalf("NewServer() error = %v", err)
	}
	server := httptest.NewTLSServer(api.Handler())
	defer server.Close()

	caPath := filepath.Join(t.TempDir(), "test-ca.pem")
	caPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})
	if err := os.WriteFile(caPath, caPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	client, err := report.NewClientWithCA(server.URL, testAgentToken, caPath)
	if err != nil {
		t.Fatalf("NewClientWithCA() error = %v", err)
	}

	batch := report.NewBatch("site-a", []checker.Diagnosis{{
		Device: checker.Device{Name: "Camera", IP: "192.168.1.10", Port: 554, Type: checker.DeviceCamera},
		Level:  checker.LevelStream,
		Status: checker.StatusUp,
	}}, time.Second)
	if err := client.Send(t.Context(), batch); err != nil {
		t.Fatalf("Send() error = %v", err)
	}
}

func TestSubmitRejectsWrongCredentialsAndInvalidPayload(t *testing.T) {
	api, err := NewServer(map[string]string{"site-a": testAgentToken}, testAdminToken, t.TempDir())
	if err != nil {
		t.Fatalf("NewServer() error = %v", err)
	}
	handler := api.Handler()
	validBatch := report.NewBatch("site-a", []checker.Diagnosis{{
		Device: checker.Device{Name: "Camera", IP: "192.168.1.10", Port: 554, Type: checker.DeviceCamera},
		Level:  checker.LevelStream,
		Status: checker.StatusUp,
	}}, time.Second)
	validBody, err := json.Marshal(validBatch)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name        string
		body        string
		token       string
		contentType string
		wantStatus  int
	}{
		{name: "wrong token", body: string(validBody), token: "wrong", contentType: "application/json", wantStatus: http.StatusUnauthorized},
		{name: "unsupported content type", body: `{}`, token: testAgentToken, contentType: "text/plain", wantStatus: http.StatusUnsupportedMediaType},
		{name: "malformed JSON", body: `{`, token: testAgentToken, contentType: "application/json", wantStatus: http.StatusBadRequest},
		{name: "oversized JSON", body: strings.Repeat("x", report.MaxReportBytes+1), token: testAgentToken, contentType: "application/json", wantStatus: http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/api/v1/reports", strings.NewReader(tt.body))
			request.Header.Set("Content-Type", tt.contentType)
			request.Header.Set("Authorization", "Bearer "+tt.token)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != tt.wantStatus {
				t.Fatalf("POST status = %d, want %d", response.Code, tt.wantStatus)
			}
		})
	}
}

func TestSubmitRejectsUnregisteredSiteAndOlderReports(t *testing.T) {
	api, err := NewServer(map[string]string{"site-a": testAgentToken}, testAdminToken, t.TempDir())
	if err != nil {
		t.Fatalf("NewServer() error = %v", err)
	}
	handler := api.Handler()
	newBatch := report.NewBatch("site-a", []checker.Diagnosis{{
		Device: checker.Device{Name: "Camera", IP: "192.168.1.10", Port: 554, Type: checker.DeviceCamera},
		Level:  checker.LevelStream,
		Status: checker.StatusUp,
	}}, time.Second)

	postBatch := func(batch report.Batch) int {
		body, err := json.Marshal(batch)
		if err != nil {
			t.Fatal(err)
		}
		request := httptest.NewRequest(http.MethodPost, "/api/v1/reports", bytes.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Authorization", "Bearer "+testAgentToken)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		return response.Code
	}

	unregistered := newBatch
	unregistered.SiteID = "site-b"
	if got := postBatch(unregistered); got != http.StatusUnauthorized {
		t.Fatalf("unregistered site status = %d, want %d", got, http.StatusUnauthorized)
	}
	if got := postBatch(newBatch); got != http.StatusAccepted {
		t.Fatalf("new report status = %d, want %d", got, http.StatusAccepted)
	}
	older := newBatch
	older.GeneratedAt = newBatch.GeneratedAt.Add(-time.Minute)
	if got := postBatch(older); got != http.StatusConflict {
		t.Fatalf("older report status = %d, want %d", got, http.StatusConflict)
	}
}

func TestLoadAgentsUsesTokenEnvironmentReferences(t *testing.T) {
	t.Setenv("CAMWATCH_TEST_SITE_TOKEN", testAgentToken)
	path := filepath.Join(t.TempDir(), "agents.yaml")
	if err := os.WriteFile(path, []byte("agents:\n  - id: site-a\n    token_env: CAMWATCH_TEST_SITE_TOKEN\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	agents, err := LoadAgents(path)
	if err != nil {
		t.Fatalf("LoadAgents() error = %v", err)
	}
	if agents["site-a"] != testAgentToken {
		t.Fatal("LoadAgents() did not resolve site token from environment")
	}
}
