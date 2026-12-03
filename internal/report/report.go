package report

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"

	"github.com/Arnel-rah/camwatch/internal/checker"
)

const (
	MaxReportBytes = 1 << 20
	MaxDevices     = 1000
)

var siteIDPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,63}$`)

type Summary struct {
	Total    int `json:"total"`
	Up       int `json:"up"`
	Degraded int `json:"degraded"`
	Down     int `json:"down"`
}

type DeviceResult struct {
	Device    checker.Device `json:"device"`
	Level     checker.Level  `json:"level"`
	Status    checker.Status `json:"status"`
	LatencyMS float64        `json:"latency_ms"`
	Detail    string         `json:"detail,omitempty"`
	Message   string         `json:"message"`
	Change    string         `json:"change,omitempty"`
}

type Batch struct {
	SiteID      string         `json:"site_id"`
	GeneratedAt time.Time      `json:"generated_at"`
	DurationMS  float64        `json:"duration_ms"`
	Summary     Summary        `json:"summary"`
	Results     []DeviceResult `json:"results"`
}

func NewBatch(siteID string, results []checker.Diagnosis, duration time.Duration) Batch {
	batch := Batch{
		SiteID:      siteID,
		GeneratedAt: time.Now().UTC(),
		DurationMS:  float64(duration) / float64(time.Millisecond),
		Summary:     Summary{Total: len(results)},
		Results:     make([]DeviceResult, 0, len(results)),
	}
	for _, result := range results {
		switch result.Status {
		case checker.StatusUp:
			batch.Summary.Up++
		case checker.StatusDegraded:
			batch.Summary.Degraded++
		case checker.StatusDown:
			batch.Summary.Down++
		}
		batch.Results = append(batch.Results, DeviceResult{
			Device:    result.Device,
			Level:     result.Level,
			Status:    result.Status,
			LatencyMS: float64(result.Latency) / float64(time.Millisecond),
			Detail:    result.Detail,
			Message:   result.Message,
			Change:    result.Change,
		})
	}
	return batch
}

func Validate(batch Batch) error {
	if !siteIDPattern.MatchString(batch.SiteID) {
		return fmt.Errorf("invalid site_id")
	}
	if batch.GeneratedAt.IsZero() {
		return fmt.Errorf("generated_at is required")
	}
	now := time.Now()
	if batch.GeneratedAt.After(now.Add(5*time.Minute)) || batch.GeneratedAt.Before(now.Add(-24*time.Hour)) {
		return fmt.Errorf("generated_at is outside the accepted time window")
	}
	if !validNonNegative(batch.DurationMS) {
		return fmt.Errorf("duration_ms must be a finite non-negative number")
	}
	if len(batch.Results) == 0 || len(batch.Results) > MaxDevices {
		return fmt.Errorf("results must contain between 1 and %d devices", MaxDevices)
	}
	if batch.Summary.Total != len(batch.Results) {
		return fmt.Errorf("summary.total does not match results")
	}

	counts := Summary{Total: len(batch.Results)}
	seen := make(map[string]struct{}, len(batch.Results))
	for i, result := range batch.Results {
		device := result.Device
		if strings.TrimSpace(device.Name) == "" || len(device.Name) > 256 {
			return fmt.Errorf("results[%d].device.name is required", i)
		}
		if strings.TrimSpace(device.IP) == "" || device.Port < 1 || device.Port > 65535 {
			return fmt.Errorf("results[%d].device address is invalid", i)
		}
		switch device.Type {
		case checker.DeviceCamera, checker.DeviceSwitch, checker.DeviceServer:
		default:
			return fmt.Errorf("results[%d].device.type is invalid", i)
		}
		key := fmt.Sprintf("%s\x00%s\x00%d", device.Name, device.IP, device.Port)
		if _, exists := seen[key]; exists {
			return fmt.Errorf("results[%d] duplicates a device", i)
		}
		seen[key] = struct{}{}
		if !validNonNegative(result.LatencyMS) {
			return fmt.Errorf("results[%d].latency_ms must be a finite non-negative number", i)
		}
		switch result.Status {
		case checker.StatusUp:
			counts.Up++
		case checker.StatusDegraded:
			counts.Degraded++
		case checker.StatusDown:
			counts.Down++
		default:
			return fmt.Errorf("results[%d].status is invalid", i)
		}
		switch result.Level {
		case checker.LevelNetwork, checker.LevelPort, checker.LevelStream:
		default:
			return fmt.Errorf("results[%d].level is invalid", i)
		}
	}
	if counts != batch.Summary {
		return fmt.Errorf("summary counts do not match results")
	}
	return nil
}

func validNonNegative(value float64) bool {
	return value >= 0 && !math.IsNaN(value) && !math.IsInf(value, 0)
}

func ValidSiteID(siteID string) bool {
	return siteIDPattern.MatchString(siteID)
}
