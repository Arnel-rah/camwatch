package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/Arnel-rah/camwatch/internal/checker"
	"github.com/Arnel-rah/camwatch/internal/config"
)

type jsonDiagnosis struct {
	Device    checker.Device `json:"device"`
	Level     checker.Level  `json:"level"`
	Status    checker.Status `json:"status"`
	LatencyMS float64        `json:"latency_ms"`
	Detail    string         `json:"detail,omitempty"`
	Message   string         `json:"message"`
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
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("camwatch", flag.ContinueOnError)
	flags.SetOutput(stderr)
	configPath := flags.String("config", "devices.yaml", "path to the devices YAML file")
	timeout := flags.Duration("timeout", checker.DefaultTimeout, "timeout for each diagnostic check")
	workers := flags.Int("workers", checker.DefaultWorkers, "maximum number of devices to check concurrently")
	format := flags.String("format", "table", "output format: table or json")
	if err := flags.Parse(args); err != nil {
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
	if *format != "table" && *format != "json" {
		fmt.Fprintf(stderr, "unsupported format %q (expected table or json)\n", *format)
		return 2
	}

	devices, err := config.LoadDevices(*configPath)
	if err != nil {
		fmt.Fprintf(stderr, "load devices: %v\n", err)
		return 2
	}

	started := time.Now()
	results, err := checker.DiagnoseAllWithOptions(devices, *timeout, *workers)
	if err != nil {
		fmt.Fprintf(stderr, "run diagnostics: %v\n", err)
		return 2
	}
	elapsed := time.Since(started)

	if *format == "json" {
		err = writeJSON(stdout, results, elapsed)
	} else {
		err = writeTable(stdout, results, elapsed)
	}
	if err != nil {
		fmt.Fprintf(stderr, "write results: %v\n", err)
		return 2
	}

	for _, result := range results {
		if result.Status != checker.StatusUp {
			return 1
		}
	}
	return 0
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
		})
	}
	return json.NewEncoder(w).Encode(report)
}

func writeTable(w io.Writer, results []checker.Diagnosis, elapsed time.Duration) error {
	table := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	if _, err := fmt.Fprintln(table, "STATUS\tDEVICE\tTYPE\tADDRESS\tLEVEL\tLATENCY\tMESSAGE"); err != nil {
		return err
	}
	for _, result := range results {
		device := result.Device
		if _, err := fmt.Fprintf(table, "%s\t%s\t%s\t%s\t%s\t%.2f ms\t%s\n",
			result.Status, device.Name, device.Type, net.JoinHostPort(device.IP, fmt.Sprint(device.Port)),
			result.Level, milliseconds(result.Latency), result.Message); err != nil {
			return err
		}
		if result.Detail != "" {
			if _, err := fmt.Fprintf(table, "\t\t\t\t\t\tDetail: %s\n", result.Detail); err != nil {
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
