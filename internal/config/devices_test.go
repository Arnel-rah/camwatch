package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Arnel-rah/camwatch/internal/checker"
)

func TestLoadDevices(t *testing.T) {
	path := writeConfig(t, `devices:
  - name: Front camera
    ip: 192.168.1.10
    port: 554
    type: camera
  - name: Office switch
    ip: 192.168.1.2
    port: 80
    type: switch
`)

	devices, err := LoadDevices(path)
	if err != nil {
		t.Fatalf("LoadDevices() error = %v", err)
	}
	if len(devices) != 2 {
		t.Fatalf("LoadDevices() returned %d devices, want 2", len(devices))
	}
	if devices[0] != (checker.Device{
		Name: "Front camera",
		IP:   "192.168.1.10",
		Port: 554,
		Type: checker.DeviceCamera,
	}) {
		t.Fatalf("first device = %+v, want the camera configuration", devices[0])
	}
	if devices[1].Type != checker.DeviceSwitch {
		t.Fatalf("second device type = %q, want %q", devices[1].Type, checker.DeviceSwitch)
	}
}

func TestLoadDevicesRejectsInvalidConfiguration(t *testing.T) {
	tests := []struct {
		name string
		yaml string
		want string
	}{
		{
			name: "empty list",
			yaml: "devices: []\n",
			want: "contains no devices",
		},
		{
			name: "missing address",
			yaml: "devices:\n  - name: camera\n    port: 554\n    type: camera\n",
			want: "IP is required",
		},
		{
			name: "invalid port",
			yaml: "devices:\n  - name: camera\n    ip: 127.0.0.1\n    port: 70000\n    type: camera\n",
			want: "port must be between",
		},
		{
			name: "unsupported type",
			yaml: "devices:\n  - name: camera\n    ip: 127.0.0.1\n    port: 554\n    type: printer\n",
			want: "unsupported type",
		},
		{
			name: "unknown field",
			yaml: "devices:\n  - name: camera\n    ip: 127.0.0.1\n    port: 554\n    type: camera\n    protocol: rtsp\n",
			want: "field protocol not found",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := writeConfig(t, tt.yaml)
			_, err := LoadDevices(path)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("LoadDevices() error = %v, want an error containing %q", err, tt.want)
			}
		})
	}
}

func writeConfig(t *testing.T, contents string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "devices.yaml")
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}
