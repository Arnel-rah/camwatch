package main

import (
	"fmt"
	"time"

	"github.com/Arnel-rah/camwatch/internal/checker"
)

func main() {
	result := checker.CheckTCP("google.com:443", 5*time.Second)

	status := "down"
	if result.Up {
		status = "up"
	}

	fmt.Printf("Status: %s | latency: %s\n", status, result.Latency)
	if result.Err != nil {
		fmt.Printf("Error: %v\n", result.Err)
	}
}
