package checker

import (
	"errors"
	"testing"
	"time"
)

var errTest = errors.New("check failed")

func TestDiagnoseStopsAtFirstFailure(t *testing.T) {
	tests := []struct {
		name        string
		ping        Result
		tcp         Result
		rtsp        Result
		wantLevel   Level
		wantStatus  Status
		wantMessage string
		wantCalls   string
	}{
		{
			name:        "ping failure",
			ping:        Result{Err: errTest},
			wantLevel:   LevelNetwork,
			wantStatus:  StatusDown,
			wantMessage: "Caméra parking: réseau ou alimentation indisponible",
			wantCalls:   "ping",
		},
		{
			name:        "port failure",
			ping:        Result{Up: true},
			tcp:         Result{Err: errTest},
			wantLevel:   LevelPort,
			wantStatus:  StatusDegraded,
			wantMessage: "Caméra parking: réseau OK, port KO",
			wantCalls:   "ping,tcp",
		},
		{
			name:        "RTSP failure",
			ping:        Result{Up: true},
			tcp:         Result{Up: true},
			rtsp:        Result{Err: errTest},
			wantLevel:   LevelStream,
			wantStatus:  StatusDegraded,
			wantMessage: "Caméra parking: réseau OK, port OK, flux KO",
			wantCalls:   "ping,tcp,rtsp",
		},
		{
			name:        "all checks pass",
			ping:        Result{Up: true},
			tcp:         Result{Up: true},
			rtsp:        Result{Up: true},
			wantLevel:   LevelStream,
			wantStatus:  StatusUp,
			wantMessage: "Caméra parking: tout répond",
			wantCalls:   "ping,tcp,rtsp",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var calls string
			checks := diagnosticChecks{
				ping: func(string, time.Duration) Result {
					calls += "ping"
					return tt.ping
				},
				tcp: func(string, time.Duration) Result {
					calls += ",tcp"
					return tt.tcp
				},
				rtsp: func(string, time.Duration) Result {
					calls += ",rtsp"
					return tt.rtsp
				},
			}

			got := diagnose(Device{Name: "Caméra parking", Type: DeviceCamera}, time.Second, checks)
			if got.Level != tt.wantLevel || got.Status != tt.wantStatus || got.Message != tt.wantMessage {
				t.Fatalf("diagnose() = {%q, %q, %q}, want {%q, %q, %q}",
					got.Level, got.Status, got.Message,
					tt.wantLevel, tt.wantStatus, tt.wantMessage)
			}
			if calls != tt.wantCalls {
				t.Fatalf("checks called in order %q, want %q", calls, tt.wantCalls)
			}
		})
	}
}

func TestDiagnoseSkipsRTSPForNonCamera(t *testing.T) {
	calledRTSP := false
	checks := diagnosticChecks{
		ping: func(string, time.Duration) Result { return Result{Up: true} },
		tcp:  func(string, time.Duration) Result { return Result{Up: true} },
		rtsp: func(string, time.Duration) Result {
			calledRTSP = true
			return Result{Up: true}
		},
	}

	got := diagnose(Device{Name: "Switch Agence", Type: DeviceSwitch}, time.Second, checks)
	if got.Status != StatusUp || got.Level != LevelPort {
		t.Fatalf("diagnose() = {%q, %q}, want {%q, %q}", got.Level, got.Status, LevelPort, StatusUp)
	}
	if calledRTSP {
		t.Fatal("RTSP check was called for a non-camera")
	}
}

func TestDiagnoseAllRunsConcurrentlyAndPreservesOrder(t *testing.T) {
	devices := []Device{
		{Name: "first"},
		{Name: "second"},
	}
	started := make(chan struct{}, len(devices))
	release := make(chan struct{})
	done := make(chan []Diagnosis, 1)

	go func() {
		done <- diagnoseDevices(devices, len(devices), func(device Device) Diagnosis {
			started <- struct{}{}
			<-release
			return Diagnosis{Device: device, Status: StatusUp}
		})
	}()

	for range devices {
		select {
		case <-started:
		case <-time.After(time.Second):
			close(release)
			t.Fatal("diagnostics did not start concurrently")
		}
	}

	close(release)

	select {
	case results := <-done:
		if len(results) != len(devices) {
			t.Fatalf("got %d results, want %d", len(results), len(devices))
		}
		for i, result := range results {
			if result.Device.Name != devices[i].Name {
				t.Errorf("result %d is for %q, want %q", i, result.Device.Name, devices[i].Name)
			}
		}
	case <-time.After(time.Second):
		t.Fatal("diagnostics did not finish")
	}
}

func TestDiagnoseAllWithOptionsValidatesInputs(t *testing.T) {
	tests := []struct {
		name    string
		timeout time.Duration
		workers int
	}{
		{name: "zero timeout", timeout: 0, workers: 1},
		{name: "negative timeout", timeout: -time.Second, workers: 1},
		{name: "zero workers", timeout: time.Second, workers: 0},
		{name: "negative workers", timeout: time.Second, workers: -1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := DiagnoseAllWithOptions(nil, tt.timeout, tt.workers); err == nil {
				t.Fatal("DiagnoseAllWithOptions() error = nil, want validation error")
			}
		})
	}
}
