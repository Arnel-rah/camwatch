package report

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Arnel-rah/camwatch/internal/checker"
)

func TestClientSendsAuthenticatedReportOverHTTPS(t *testing.T) {
	const token = "0123456789abcdef0123456789abcdef"
	var received Batch
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/reports" {
			t.Errorf("request = %s %s, want POST /api/v1/reports", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer "+token {
			t.Errorf("Authorization = %q, want bearer token", got)
		}
		if got := r.Header.Get("Content-Type"); got != "application/json" {
			t.Errorf("Content-Type = %q, want application/json", got)
		}
		if err := json.NewDecoder(r.Body).Decode(&received); err != nil {
			t.Errorf("decode report: %v", err)
		}
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()

	client, err := NewClient(server.URL, token)
	if err != nil {
		t.Fatalf("NewClient() error = %v", err)
	}
	client.http = server.Client()

	batch := NewBatch("site-a", []checker.Diagnosis{{
		Device:  checker.Device{Name: "Camera", IP: "192.168.1.10", Port: 554, Type: checker.DeviceCamera},
		Level:   checker.LevelStream,
		Status:  checker.StatusUp,
		Latency: 12 * time.Millisecond,
		Message: "Camera: all checks passed",
	}}, 15*time.Millisecond)
	if err := client.Send(context.Background(), batch); err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if received.SiteID != batch.SiteID || received.Summary.Up != 1 || received.Results[0].LatencyMS != 12 {
		t.Fatalf("received report = %+v, want the submitted batch", received)
	}
}

func TestNewClientRequiresHTTPSAndStrongToken(t *testing.T) {
	tests := []struct {
		name     string
		endpoint string
		token    string
	}{
		{name: "plain HTTP", endpoint: "http://central.example", token: "0123456789abcdef0123456789abcdef"},
		{name: "short token", endpoint: "https://central.example", token: "short"},
		{name: "userinfo in URL", endpoint: "https://user:pass@central.example", token: "0123456789abcdef0123456789abcdef"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := NewClient(tt.endpoint, tt.token); err == nil {
				t.Fatal("NewClient() error = nil, want validation error")
			}
		})
	}
}

func TestValidateRejectsInvalidReport(t *testing.T) {
	batch := NewBatch("site-a", []checker.Diagnosis{{
		Device:  checker.Device{Name: "Camera", IP: "192.168.1.10", Port: 554, Type: checker.DeviceCamera},
		Level:   checker.LevelStream,
		Status:  checker.StatusUp,
		Message: "ok",
	}}, time.Second)
	batch.Summary.Down = 1
	if err := Validate(batch); err == nil {
		t.Fatal("Validate() error = nil, want summary mismatch error")
	}
}
