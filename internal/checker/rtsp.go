package checker

import (
	"bufio"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"
)

var ErrRTSPAuthenticationRequired = errors.New("RTSP authentication required")

func CheckRTSP(address string, timeout time.Duration) Result {
	start := time.Now()
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return Result{Latency: time.Since(start), Err: fmt.Errorf("invalid address %q: %w", address, err)}
	}

	conn, err := net.DialTimeout("tcp", address, timeout)
	if err != nil {
		return Result{Latency: time.Since(start), Err: err}
	}
	defer conn.Close()

	if timeout > 0 {
		if err := conn.SetDeadline(start.Add(timeout)); err != nil {
			return Result{Latency: time.Since(start), Err: err}
		}
	}

	uri := "rtsp://" + net.JoinHostPort(host, port) + "/"
	if _, err := fmt.Fprintf(conn, "OPTIONS %s RTSP/1.0\r\nCSeq: 1\r\nUser-Agent: camwatch\r\n\r\n", uri); err != nil {
		return Result{Latency: time.Since(start), Err: err}
	}

	statusLine, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil {
		return Result{Latency: time.Since(start), Err: err}
	}

	fields := strings.Fields(statusLine)
	if len(fields) >= 2 && fields[0] == "RTSP/1.0" && fields[1] == "401" {
		return Result{
			Latency: time.Since(start),
			Err:     fmt.Errorf("%w: %s", ErrRTSPAuthenticationRequired, strings.TrimSpace(statusLine)),
		}
	}
	if len(fields) < 3 || fields[0] != "RTSP/1.0" || fields[1] != "200" || fields[2] != "OK" {
		return Result{
			Latency: time.Since(start),
			Err:     fmt.Errorf("unexpected RTSP response: %s", strings.TrimSpace(statusLine)),
		}
	}

	return Result{
		Up:      true,
		Latency: time.Since(start),
	}
}
