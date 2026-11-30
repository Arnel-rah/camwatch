package config

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/Arnel-rah/camwatch/internal/checker"
	"gopkg.in/yaml.v3"
)

type deviceFile struct {
	Devices []checker.Device `yaml:"devices"`
}

func LoadDevices(path string) ([]checker.Device, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open device configuration %q: %w", path, err)
	}
	defer file.Close()

	decoder := yaml.NewDecoder(file)
	decoder.KnownFields(true)

	var configuration deviceFile
	if err := decoder.Decode(&configuration); err != nil {
		return nil, fmt.Errorf("decode device configuration %q: %w", path, err)
	}

	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			return nil, fmt.Errorf("device configuration %q must contain a single YAML document", path)
		}
		return nil, fmt.Errorf("decode device configuration %q: %w", path, err)
	}

	if len(configuration.Devices) == 0 {
		return nil, fmt.Errorf("device configuration %q contains no devices", path)
	}
	for i, device := range configuration.Devices {
		if strings.TrimSpace(device.Name) == "" {
			return nil, fmt.Errorf("device %d: name is required", i+1)
		}
		if strings.TrimSpace(device.IP) == "" {
			return nil, fmt.Errorf("device %q: IP is required", device.Name)
		}
		if device.Port < 1 || device.Port > 65535 {
			return nil, fmt.Errorf("device %q: port must be between 1 and 65535", device.Name)
		}
		switch device.Type {
		case checker.DeviceCamera, checker.DeviceSwitch, checker.DeviceServer:
		default:
			return nil, fmt.Errorf("device %q: unsupported type %q", device.Name, device.Type)
		}
	}

	return configuration.Devices, nil
}
