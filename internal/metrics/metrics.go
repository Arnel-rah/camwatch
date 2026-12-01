package metrics

import (
	"fmt"
	"net/http"
	"time"

	"github.com/Arnel-rah/camwatch/internal/checker"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

type Exporter struct {
	registry      *prometheus.Registry
	deviceStatus  *prometheus.GaugeVec
	deviceLatency *prometheus.GaugeVec
	lastCheck     *prometheus.GaugeVec
	deviceChecks  *prometheus.CounterVec
	scanDuration  prometheus.Gauge
}

func New() (*Exporter, error) {
	exporter := &Exporter{
		registry: prometheus.NewRegistry(),
		deviceStatus: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "camwatch_device_status",
			Help: "Current device status as a one-hot gauge by status.",
		}, []string{"device", "type", "ip", "port", "status"}),
		deviceLatency: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "camwatch_device_latency_seconds",
			Help: "Duration of the latest device diagnostic in seconds.",
		}, []string{"device", "type", "ip", "port"}),
		lastCheck: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "camwatch_device_last_check_timestamp_seconds",
			Help: "Unix timestamp of the latest device diagnostic.",
		}, []string{"device", "type", "ip", "port"}),
		deviceChecks: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "camwatch_device_checks_total",
			Help: "Total number of device diagnostics by final status.",
		}, []string{"device", "type", "ip", "port", "status"}),
		scanDuration: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "camwatch_scan_duration_seconds",
			Help: "Duration of the latest complete scan in seconds.",
		}),
	}

	collectors := []prometheus.Collector{
		exporter.deviceStatus,
		exporter.deviceLatency,
		exporter.lastCheck,
		exporter.deviceChecks,
		exporter.scanDuration,
	}
	for _, collector := range collectors {
		if err := exporter.registry.Register(collector); err != nil {
			return nil, fmt.Errorf("register Prometheus collector: %w", err)
		}
	}

	return exporter, nil
}

func (e *Exporter) Record(results []checker.Diagnosis, scanDuration time.Duration) {
	e.scanDuration.Set(scanDuration.Seconds())

	for _, result := range results {
		device := result.Device
		labels := []string{device.Name, string(device.Type), device.IP, fmt.Sprint(device.Port)}
		for _, status := range []checker.Status{
			checker.StatusUp,
			checker.StatusDegraded,
			checker.StatusDown,
		} {
			value := 0.0
			if result.Status == status {
				value = 1
			}
			e.deviceStatus.WithLabelValues(append(labels, string(status))...).Set(value)
		}
		e.deviceLatency.WithLabelValues(labels...).Set(result.Latency.Seconds())
		e.lastCheck.WithLabelValues(labels...).Set(float64(time.Now().UnixNano()) / float64(time.Second))
		e.deviceChecks.WithLabelValues(append(labels, string(result.Status))...).Inc()
	}
}

func (e *Exporter) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.HandlerFor(e.registry, promhttp.HandlerOpts{}))
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.WriteHeader(http.StatusOK)
		if r.Method == http.MethodGet {
			_, _ = fmt.Fprintln(w, "ok")
		}
	})
	return mux
}
