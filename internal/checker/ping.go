package checker

import (
	"fmt"
	"time"

	probing "github.com/prometheus-community/pro-bing"
)

func CheckPing(host string, timeout time.Duration) Result {
	start := time.Now()
	pinger, err := probing.NewPinger(host)
	if err != nil {
		return Result{Latency: time.Since(start), Err: err}
	}

	pinger.Count = 1
	pinger.Timeout = timeout
	pinger.SetPrivileged(false)

	if err := pinger.Run(); err != nil {
		return Result{Latency: time.Since(start), Err: err}
	}

	stats := pinger.Statistics()
	if stats.PacketsRecv == 0 {
		return Result{
			Latency: time.Since(start),
			Err:     fmt.Errorf("no ICMP reply received from %s", host),
		}
	}

	return Result{
		Up:      true,
		Latency: stats.AvgRtt,
	}
}
