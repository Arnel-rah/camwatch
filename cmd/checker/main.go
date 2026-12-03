package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/Arnel-rah/camwatch/internal/checker"
	"github.com/Arnel-rah/camwatch/internal/config"
	"github.com/Arnel-rah/camwatch/internal/metrics"
	"github.com/Arnel-rah/camwatch/internal/report"
)

type jsonDiagnosis struct {
	Device    checker.Device `json:"device"`
	Level     checker.Level  `json:"level"`
	Status    checker.Status `json:"status"`
	LatencyMS float64        `json:"latency_ms"`
	Detail    string         `json:"detail,omitempty"`
	Message   string         `json:"message"`
	Change    string         `json:"change,omitempty"`
}

type jsonReport struct {
	DurationMS float64         `json:"duration_ms"`
	Summary    summary         `json:"summary"`
	Results    []jsonDiagnosis `json:"results"`
}

type summary struct {
	Total    int `json:"total"`
	Up       int `json:"up"`
	Degraded int `json:"degraded"`
	Down     int `json:"down"`
}

func main() {
	os.Exit(runWithSignals(os.Args[1:], os.Stdout, os.Stderr))
}

func runWithSignals(args []string, stdout, stderr io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	return runContext(ctx, args, stdout, stderr)
}

func run(args []string, stdout, stderr io.Writer) int {
	return runContext(context.Background(), args, stdout, stderr)
}

func runContext(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("camwatch", flag.ContinueOnError)
	flags.SetOutput(stderr)
	configPath := flags.String("config", "devices.yaml", "path to the devices YAML file")
	timeout := flags.Duration("timeout", checker.DefaultTimeout, "timeout for each diagnostic check")
	workers := flags.Int("workers", checker.DefaultWorkers, "maximum number of devices to check concurrently")
	format := flags.String("format", "table", "output format: table or json")
	watch := flags.Bool("watch", false, "run diagnostics continuously")
	interval := flags.Duration("interval", 30*time.Second, "delay between checks in watch mode")
	metricsAddr := flags.String("metrics-addr", "", "serve Prometheus metrics on this address (requires -watch)")
	reportURL := flags.String("report-url", "", "HTTPS URL of the central report API")
	siteID := flags.String("site-id", "", "site identifier registered with the central API")
	reportCA := flags.String("report-ca", "", "CA certificate PEM file for the central API (optional)")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 {
		fmt.Fprintf(stderr, "unexpected arguments: %s\n", strings.Join(flags.Args(), " "))
		return 2
	}
	if *timeout <= 0 {
		fmt.Fprintln(stderr, "timeout must be greater than zero")
		return 2
	}
	if *workers <= 0 {
		fmt.Fprintln(stderr, "workers must be greater than zero")
		return 2
	}
	if *interval <= 0 {
		fmt.Fprintln(stderr, "interval must be greater than zero")
		return 2
	}
	if *format != "table" && *format != "json" {
		fmt.Fprintf(stderr, "unsupported format %q (expected table or json)\n", *format)
		return 2
	}
	if *metricsAddr != "" && !*watch {
		fmt.Fprintln(stderr, "-metrics-addr requires -watch")
		return 2
	}
	if (*reportURL == "") != (*siteID == "") || (*reportCA != "" && *reportURL == "") {
		fmt.Fprintln(stderr, "-report-url and -site-id must be provided together; -report-ca requires -report-url")
		return 2
	}
	if *siteID != "" && !report.ValidSiteID(*siteID) {
		fmt.Fprintln(stderr, "site ID must start with a letter or digit and contain only letters, digits, hyphens, or underscores")
		return 2
	}
	var reportClient *report.Client
	if *reportURL != "" {
		token := os.Getenv("CAMWATCH_REPORT_TOKEN")
		client, clientErr := report.NewClientWithCA(*reportURL, token, *reportCA)
		if clientErr != nil {
			fmt.Fprintf(stderr, "configure central reporting: %v\n", clientErr)
			return 2
		}
		reportClient = client
	}

	devices, err := config.LoadDevices(*configPath)
	if err != nil {
		fmt.Fprintf(stderr, "load devices: %v\n", err)
		return 2
	}

	var exporter *metrics.Exporter
	var server *http.Server
	var serverErrors <-chan error
	if *metricsAddr != "" {
		exporter, err = metrics.New()
		if err != nil {
			fmt.Fprintf(stderr, "initialize metrics: %v\n", err)
			return 2
		}

		listener, err := net.Listen("tcp", *metricsAddr)
		if err != nil {
			fmt.Fprintf(stderr, "listen for metrics on %q: %v\n", *metricsAddr, err)
			return 2
		}
		server = &http.Server{
			Handler:           exporter.Handler(),
			ReadHeaderTimeout: 5 * time.Second,
		}
		errorsFromServer := make(chan error, 1)
		serverErrors = errorsFromServer
		go func() {
			errorsFromServer <- server.Serve(listener)
		}()
		defer func() {
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := server.Shutdown(shutdownCtx); err != nil {
				fmt.Fprintf(stderr, "shutdown metrics server: %v\n", err)
			}
		}()
	}

	var previous map[string]checker.Status
	runCycle := func() (bool, error) {
		started := time.Now()
		results, err := checker.DiagnoseAllWithOptions(devices, *timeout, *workers)
		if err != nil {
			return false, fmt.Errorf("run diagnostics: %w", err)
		}
		elapsed := time.Since(started)
		if *watch {
			previous = markChanges(results, previous)
		}
		if exporter != nil {
			exporter.Record(results, elapsed)
		}

		if *format == "json" {
			err = writeJSON(stdout, results, elapsed)
		} else {
			err = writeTableWithChanges(stdout, results, elapsed, *watch)
		}
		if err != nil {
			return false, fmt.Errorf("write results: %w", err)
		}

		if reportClient != nil {
			batch := report.NewBatch(*siteID, results, elapsed)
			if err := reportClient.Send(ctx, batch); err != nil {
				if !*watch {
					return false, fmt.Errorf("send central report: %w", err)
				}
				fmt.Fprintf(stderr, "send central report: %v\n", err)
			}
		}

		for _, result := range results {
			if result.Status != checker.StatusUp {
				return false, nil
			}
		}
		return true, nil
	}

	if *watch {
		if err := runWatchWithServerErrors(ctx, *interval, func() error {
			_, err := runCycle()
			return err
		}, serverErrors); err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		return 0
	}

	allUp, err := runCycle()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if allUp {
		return 0
	}
	return 1
}

func writeJSON(w io.Writer, results []checker.Diagnosis, elapsed time.Duration) error {
	report := jsonReport{
		DurationMS: milliseconds(elapsed),
		Summary:    summarize(results),
		Results:    make([]jsonDiagnosis, 0, len(results)),
	}
	for _, result := range results {
		report.Results = append(report.Results, jsonDiagnosis{
			Device:    result.Device,
			Level:     result.Level,
			Status:    result.Status,
			LatencyMS: milliseconds(result.Latency),
			Detail:    result.Detail,
			Message:   result.Message,
			Change:    result.Change,
		})
	}
	return json.NewEncoder(w).Encode(report)
}

func writeTable(w io.Writer, results []checker.Diagnosis, elapsed time.Duration) error {
	return writeTableWithChanges(w, results, elapsed, false)
}

func writeTableWithChanges(w io.Writer, results []checker.Diagnosis, elapsed time.Duration, showChanges bool) error {
	table := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	header := "STATUS\tDEVICE\tTYPE\tADDRESS\tLEVEL\tLATENCY\tMESSAGE"
	if showChanges {
		header = "CHANGE\t" + header
	}
	if _, err := fmt.Fprintln(table, header); err != nil {
		return err
	}
	for _, result := range results {
		device := result.Device
		fields := []any{result.Status, device.Name, device.Type, net.JoinHostPort(device.IP, fmt.Sprint(device.Port)),
			result.Level, milliseconds(result.Latency), result.Message}
		format := "%s\t%s\t%s\t%s\t%s\t%.2f ms\t%s\n"
		if showChanges {
			fields = append([]any{result.Change}, fields...)
			format = "%s\t%s\t%s\t%s\t%s\t%s\t%.2f ms\t%s\n"
		}
		if _, err := fmt.Fprintf(table, format, fields...); err != nil {
			return err
		}
		if result.Detail != "" {
			indent := "\t\t\t\t\t\t"
			if showChanges {
				indent += "\t"
			}
			if _, err := fmt.Fprintf(table, "%sDetail: %s\n", indent, result.Detail); err != nil {
				return err
			}
		}
	}

	counts := summarize(results)
	if err := table.Flush(); err != nil {
		return err
	}
	_, err := fmt.Fprintf(w, "\nTotal: %d | UP: %d | DEGRADED: %d | DOWN: %d | Duration: %.2f ms\n",
		counts.Total, counts.Up, counts.Degraded, counts.Down, milliseconds(elapsed))
	return err
}

func summarize(results []checker.Diagnosis) summary {
	counts := summary{Total: len(results)}
	for _, result := range results {
		switch result.Status {
		case checker.StatusUp:
			counts.Up++
		case checker.StatusDegraded:
			counts.Degraded++
		case checker.StatusDown:
			counts.Down++
		}
	}
	return counts
}

func milliseconds(duration time.Duration) float64 {
	return float64(duration) / float64(time.Millisecond)
}

func markChanges(results []checker.Diagnosis, previous map[string]checker.Status) map[string]checker.Status {
	current := make(map[string]checker.Status, len(results))
	for i := range results {
		key := deviceKey(results[i].Device)
		oldStatus, exists := previous[key]
		switch {
		case !exists:
			results[i].Change = "INITIAL"
		case oldStatus != results[i].Status:
			results[i].Change = "CHANGED"
		default:
			results[i].Change = "UNCHANGED"
		}
		current[key] = results[i].Status
	}
	return current
}

func deviceKey(device checker.Device) string {
	return device.Name + "\x00" + net.JoinHostPort(device.IP, fmt.Sprint(device.Port))
}

func runWatch(ctx context.Context, interval time.Duration, poll func() error) error {
	return runWatchWithServerErrors(ctx, interval, poll, nil)
}

func runWatchWithServerErrors(ctx context.Context, interval time.Duration, poll func() error, serverErrors <-chan error) error {
	for {
		if ctx.Err() != nil {
			return nil
		}
		if err := poll(); err != nil {
			return err
		}

		timer := time.NewTimer(interval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil
		case <-timer.C:
		case err := <-serverErrors:
			timer.Stop()
			if err == nil {
				return fmt.Errorf("metrics server stopped unexpectedly")
			}
			if errors.Is(err, http.ErrServerClosed) {
				return nil
			}
			return fmt.Errorf("metrics server failed: %w", err)
		}
	}
}
