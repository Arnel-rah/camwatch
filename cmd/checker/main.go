package main

import (
	"fmt"

	"github.com/Arnel-rah/camwatch/internal/checker"
)

func main() {
	device := checker.Device{
		Name: "test-camera",
		IP:   "127.0.0.1",
		Port: 8554,
		Type: checker.DeviceCamera,
	}
	result := checker.Diagnose(device)
	fmt.Println(result.Message)
}
