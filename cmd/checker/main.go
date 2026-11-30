package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/Arnel-rah/camwatch/internal/checker"
	"github.com/Arnel-rah/camwatch/internal/config"
)

func main() {
	configPath := flag.String("config", "devices.yaml", "path to the devices YAML file")
	flag.Parse()

	devices, err := config.LoadDevices(*configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "load devices: %v\n", err)
		os.Exit(1)
	}

	for _, result := range checker.DiagnoseAll(devices) {
		fmt.Printf("%-10s %-8s %s\n", result.Status, result.Level, result.Message)
	}
}
