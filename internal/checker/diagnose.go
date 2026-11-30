package checker

import (
	"net"
	"strconv"
	"sync"
	"time"
)

type DeviceType string

const (
	DeviceCamera DeviceType = "camera"
	DeviceSwitch DeviceType = "switch"
	DeviceServer DeviceType = "server"
)

type Device struct {
	Name string     `yaml:"name"`
	IP   string     `yaml:"ip"`
	Port int        `yaml:"port"`
	Type DeviceType `yaml:"type"`
}

type Level string

const (
	LevelNetwork Level = "réseau"
	LevelPort    Level = "port"
	LevelStream  Level = "flux"
)

type Status string

const (
	StatusUp       Status = "UP"
	StatusDown     Status = "DOWN"
	StatusDegraded Status = "DEGRADED"
)

type Diagnosis struct {
	Device  Device
	Level   Level
	Status  Status
	Message string
}

func Diagnose(device Device) Diagnosis {
	return diagnose(device, 5*time.Second, diagnosticChecks{
		ping: CheckPing,
		tcp:  CheckTCP,
		rtsp: CheckRTSP,
	})
}

func DiagnoseAll(devices []Device) []Diagnosis {
	return diagnoseDevices(devices, Diagnose)
}

func diagnoseDevices(devices []Device, diagnoseOne func(Device) Diagnosis) []Diagnosis {
	results := make([]Diagnosis, len(devices))
	var wg sync.WaitGroup
	wg.Add(len(devices))

	for i, device := range devices {
		go func(i int, device Device) {
			defer wg.Done()
			results[i] = diagnoseOne(device)
		}(i, device)
	}

	wg.Wait()
	return results
}

type diagnosticChecks struct {
	ping func(string, time.Duration) Result
	tcp  func(string, time.Duration) Result
	rtsp func(string, time.Duration) Result
}

func diagnose(device Device, timeout time.Duration, checks diagnosticChecks) Diagnosis {
	address := net.JoinHostPort(device.IP, strconv.Itoa(device.Port))

	ping := checks.ping(device.IP, timeout)
	if !ping.Up {
		return Diagnosis{
			Device:  device,
			Level:   LevelNetwork,
			Status:  StatusDown,
			Message: device.Name + ": réseau ou alimentation indisponible",
		}
	}

	port := checks.tcp(address, timeout)
	if !port.Up {
		return Diagnosis{
			Device:  device,
			Level:   LevelPort,
			Status:  StatusDegraded,
			Message: device.Name + ": réseau OK, port KO",
		}
	}

	if device.Type == DeviceCamera {
		stream := checks.rtsp(address, timeout)
		if !stream.Up {
			return Diagnosis{
				Device:  device,
				Level:   LevelStream,
				Status:  StatusDegraded,
				Message: device.Name + ": réseau OK, port OK, flux KO",
			}
		}

		return Diagnosis{
			Device:  device,
			Level:   LevelStream,
			Status:  StatusUp,
			Message: device.Name + ": tout répond",
		}
	}

	return Diagnosis{
		Device:  device,
		Level:   LevelPort,
		Status:  StatusUp,
		Message: device.Name + ": réseau et port OK",
	}
}
