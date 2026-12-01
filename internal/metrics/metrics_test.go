package metrics

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Arnel-rah/camwatch/internal/checker"
	"github.com/prometheus/client_golang/prometheus/testutil"
)

func TestExporterRecordsDeviceStatusAndMetrics(t *testing.T) {
	exporter, err := New()
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	device := checker.Device{
		Name: "Front camera",
		IP:   "192.168.1.10",
		Port: 554,
		Type: checker.DeviceCamera,
	}
	result := checker.Diagnosis{Device: device, Status: checker.StatusUp, Latency: 20 * time.Millisecond}
	exporter.Record([]checker.Diagnosis{result}, 25*time.Millisecond)
	result.Status = checker.StatusDegraded
	result.Latency = 40 * time.Millisecond
	exporter.Record([]checker.Diagnosis{result}, 45*time.Millisecond)

	labels := []string{device.Name, string(device.Type), device.IP, "554"}
	if got := testutil.ToFloat64(exporter.deviceStatus.WithLabelValues(append(labels, string(checker.StatusUp))...)); got != 0 {
		t.Errorf("UP status gauge = %v, want 0 after status transition", got)
	}
	if got := testutil.ToFloat64(exporter.deviceStatus.WithLabelValues(append(labels, string(checker.StatusDegraded))...)); got != 1 {
		t.Errorf("DEGRADED status gauge = %v, want 1", got)
	}
	if got := testutil.ToFloat64(exporter.deviceChecks.WithLabelValues(append(labels, string(checker.StatusUp))...)); got != 1 {
		t.Errorf("UP check counter = %v, want 1", got)
	}
	if got := testutil.ToFloat64(exporter.deviceChecks.WithLabelValues(append(labels, string(checker.StatusDegraded))...)); got != 1 {
		t.Errorf("DEGRADED check counter = %v, want 1", got)
	}
	if got := testutil.ToFloat64(exporter.deviceLatency.WithLabelValues(labels...)); got != 0.04 {
		t.Errorf("latency gauge = %v, want 0.04 seconds", got)
	}

	request := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	response := httptest.NewRecorder()
	exporter.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("/metrics status = %d, want %d", response.Code, http.StatusOK)
	}
	for _, metric := range []string{
		"camwatch_device_status",
		"camwatch_device_latency_seconds",
		"camwatch_device_last_check_timestamp_seconds",
		"camwatch_device_checks_total",
		"camwatch_scan_duration_seconds",
		`device="Front camera"`,
	} {
		if !strings.Contains(response.Body.String(), metric) {
			t.Errorf("/metrics response does not contain %q", metric)
		}
	}
}

func TestHealthEndpoint(t *testing.T) {
	exporter, err := New()
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	request := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	response := httptest.NewRecorder()
	exporter.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusOK || strings.TrimSpace(response.Body.String()) != "ok" {
		t.Fatalf("/healthz response = %d %q, want 200 ok", response.Code, response.Body.String())
	}

	request = httptest.NewRequest(http.MethodPost, "/healthz", nil)
	response = httptest.NewRecorder()
	exporter.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST /healthz status = %d, want %d", response.Code, http.StatusMethodNotAllowed)
	}
}
