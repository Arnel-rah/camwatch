package checker

import (
	"bufio"
	"errors"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"
)

func TestCheckRTSP(t *testing.T) {
	tests := []struct {
		name     string
		response string
		wantUp   bool
		wantAuth bool
	}{
		{name: "accepts 200 OK", response: "RTSP/1.0 200 OK\r\n\r\n", wantUp: true},
		{name: "reports authentication required", response: "RTSP/1.0 401 Unauthorized\r\n\r\n", wantAuth: true},
		{name: "rejects other status", response: "RTSP/1.0 404 Not Found\r\n\r\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()

			go func() {
				conn, err := listener.Accept()
				if err != nil {
					return
				}
				defer conn.Close()

				_, _ = bufio.NewReader(conn).ReadString('\n')
				_, _ = fmt.Fprint(conn, tt.response)
			}()

			result := CheckRTSP(listener.Addr().String(), time.Second)
			if result.Up != tt.wantUp {
				t.Fatalf("CheckRTSP().Up = %t, want %t; error: %v", result.Up, tt.wantUp, result.Err)
			}
			if tt.wantUp && result.Err != nil {
				t.Fatalf("CheckRTSP() error = %v, want nil", result.Err)
			}
			if tt.wantAuth && !errors.Is(result.Err, ErrRTSPAuthenticationRequired) {
				t.Fatalf("CheckRTSP() error = %v, want ErrRTSPAuthenticationRequired", result.Err)
			}
			if tt.wantAuth && !strings.Contains(result.Err.Error(), "401") {
				t.Fatalf("CheckRTSP() error = %v, want the RTSP status code", result.Err)
			}
			if !tt.wantUp && !tt.wantAuth && (result.Err == nil || !strings.Contains(result.Err.Error(), "404")) {
				t.Fatalf("CheckRTSP() error = %v, want an error containing status 404", result.Err)
			}
		})
	}
}
