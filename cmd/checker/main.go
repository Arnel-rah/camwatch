package main

import (
	"fmt"
	"time"

	"github.com/Arnel-rah/camwatch/internal/checker"
)

func main() {
	result := checker.Diagnose("104.21.52.197:443", 5*time.Second)
	fmt.Println(result.Message)
	if result.Err != nil {
		fmt.Printf("Error: %v\n", result.Err)
	}
}
