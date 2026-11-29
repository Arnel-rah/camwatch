package checker

import (
	"net"
	"time"
)

type Result struct {
	Up      bool
	Latency time.Duration
	Err     error
}

func CheckTCP(address string, timeout time.Duration) Result {
	start := time.Now()
	conn, err := net.DialTimeout("tcp", address, timeout)
	latency := time.Since(start)
	if err != nil {
		return Result{
			Latency: latency,
			Err:     err,
		}
	}
	defer conn.Close()

	return Result{
		Up:      true,
		Latency: latency,
	}
}
