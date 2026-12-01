package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Arnel-rah/camwatch/internal/checker"
)

func TestWriteJSONIncludesSummaryAndLatency(t *testing.T) {
	var output bytes.Buffer
	results := []checker.Diagnosis{{
		Device:  checker.Device{Name: "Front camera", IP: "192.168.1.10", Port: 554, Type: checker.DeviceCamera},
		Level:   checker.LevelStream,
		Status:  checker.StatusUp,
		Latency: 12 * time.Millisecond,
		Message: "Front camera: tout répond",
	}}

	if err := writeJSON(&output, results, 15*time.Millisecond); err != nil {
		t.Fatalf("writeJSON() error = %v", err)
	}

	var report struct {
		DurationMS float64 `json:"duration_ms"`
		Summary    struct {
			Total int `json:"total"`
			Up    int `json:"up"`
		} `json:"summary"`
		Results []struct {
			Device struct {
				Name string `json:"name"`
				IP   string `json:"ip"`
			} `json:"device"`
			Status    string  `json:"status"`
			LatencyMS float64 `json:"latency_ms"`
		} `json:"results"`
	}
	if err := json.Unmarshal(output.Bytes(), &report); err != nil {
		t.Fatalf("output is not valid JSON: %v", err)
	}
	if report.Summary.Total != 1 || report.Summary.Up != 1 {
		t.Fatalf("summary = %+v, want total 1 and up 1", report.Summary)
	}
	if len(report.Results) != 1 || report.Results[0].Status != string(checker.StatusUp) ||
		report.Results[0].LatencyMS != 12 || report.Results[0].Device.Name != "Front camera" ||
		report.Results[0].Device.IP != "192.168.1.10" {
		t.Fatalf("results = %+v, want one UP result with 12ms latency", report.Results)
	}
	if report.DurationMS != 15 {
		t.Fatalf("duration = %vms, want 15ms", report.DurationMS)
	}
}

func TestWriteTableIncludesDeviceAndSummary(t *testing.T) {
	var output bytes.Buffer
	results := []checker.Diagnosis{{
		Device:  checker.Device{Name: "Office switch", IP: "192.168.1.2", Port: 80, Type: checker.DeviceSwitch},
		Level:   checker.LevelPort,
		Status:  checker.StatusDegraded,
		Latency: 8 * time.Millisecond,
		Message: "Office switch: réseau OK, port KO",
		Detail:  "connection refused",
	}}

	if err := writeTable(&output, results, 10*time.Millisecond); err != nil {
		t.Fatalf("writeTable() error = %v", err)
	}
	for _, want := range []string{"Office switch", "DEGRADED", "8.00 ms", "connection refused", "Total: 1", "DEGRADED: 1"} {
		if !strings.Contains(output.String(), want) {
			t.Errorf("table output does not contain %q:\n%s", want, output.String())
		}
	}
}

func TestRunRejectsInvalidOptions(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{name: "non-positive timeout", args: []string{"-timeout", "0s"}, want: "timeout must be greater than zero"},
		{name: "non-positive workers", args: []string{"-workers", "0"}, want: "workers must be greater than zero"},
		{name: "unsupported format", args: []string{"-format", "xml"}, want: "unsupported format"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := run(tt.args, &stdout, &stderr); code != 2 {
				t.Fatalf("run() exit code = %d, want 2", code)
			}
			if !strings.Contains(stderr.String(), tt.want) {
				t.Fatalf("stderr = %q, want it to contain %q", stderr.String(), tt.want)
			}
		})
	}
}
