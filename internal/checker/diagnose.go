package checker

import (
	"fmt"
	"net"
	"strconv"
	"sync"
	"time"
)

const DefaultTimeout = 5 * time.Second
const DefaultWorkers = 10

type DeviceType string

const (
	DeviceCamera DeviceType = "camera"
	DeviceSwitch DeviceType = "switch"
	DeviceServer DeviceType = "server"
)

type Device struct {
	Name string     `yaml:"name" json:"name"`
	IP   string     `yaml:"ip" json:"ip"`
	Port int        `yaml:"port" json:"port"`
	Type DeviceType `yaml:"type" json:"type"`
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
	Device  Device        `json:"device"`
	Level   Level         `json:"level"`
	Status  Status        `json:"status"`
	Latency time.Duration `json:"-"`
	Detail  string        `json:"detail,omitempty"`
	Message string        `json:"message"`
	Change  string        `json:"change,omitempty"`
}

func Diagnose(device Device) Diagnosis {
	return DiagnoseWithTimeout(device, DefaultTimeout)
}

func DiagnoseWithTimeout(device Device, timeout time.Duration) Diagnosis {
	return diagnose(device, timeout, diagnosticChecks{
		ping: CheckPing,
		tcp:  CheckTCP,
		rtsp: CheckRTSP,
	})
}

func DiagnoseAll(devices []Device) []Diagnosis {
	if len(devices) == 0 {
		return []Diagnosis{}
	}
	workers := min(DefaultWorkers, len(devices))
	return diagnoseDevices(devices, workers, Diagnose)
}

func DiagnoseAllWithOptions(devices []Device, timeout time.Duration, workers int) ([]Diagnosis, error) {
	if timeout <= 0 {
		return nil, fmt.Errorf("timeout must be greater than zero")
	}
	if workers <= 0 {
		return nil, fmt.Errorf("worker count must be greater than zero")
	}
	if len(devices) == 0 {
		return []Diagnosis{}, nil
	}
	if workers > len(devices) {
		workers = len(devices)
	}
	return diagnoseDevices(devices, workers, func(device Device) Diagnosis {
		return DiagnoseWithTimeout(device, timeout)
	}), nil
}

func diagnoseDevices(devices []Device, workers int, diagnoseOne func(Device) Diagnosis) []Diagnosis {
	results := make([]Diagnosis, len(devices))
	jobs := make(chan int)
	var wg sync.WaitGroup

	wg.Add(workers)
	for range workers {
		go func() {
			defer wg.Done()
			for i := range jobs {
				results[i] = diagnoseOne(devices[i])
			}
		}()
	}

	for i := range devices {
		jobs <- i
	}
	close(jobs)

	wg.Wait()
	return results
}

type diagnosticChecks struct {
	ping func(string, time.Duration) Result
	tcp  func(string, time.Duration) Result
	rtsp func(string, time.Duration) Result
}

func diagnose(device Device, timeout time.Duration, checks diagnosticChecks) Diagnosis {
	started := time.Now()
	address := net.JoinHostPort(device.IP, strconv.Itoa(device.Port))

	ping := checks.ping(device.IP, timeout)
	if !ping.Up {
		return Diagnosis{
			Device:  device,
			Level:   LevelNetwork,
			Status:  StatusDown,
			Latency: time.Since(started),
			Detail:  errorDetail(ping.Err),
			Message: device.Name + ": réseau ou alimentation indisponible",
		}
	}

	port := checks.tcp(address, timeout)
	if !port.Up {
		return Diagnosis{
			Device:  device,
			Level:   LevelPort,
			Status:  StatusDegraded,
			Latency: time.Since(started),
			Detail:  errorDetail(port.Err),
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
				Latency: time.Since(started),
				Detail:  errorDetail(stream.Err),
				Message: device.Name + ": réseau OK, port OK, flux KO",
			}
		}

		return Diagnosis{
			Device:  device,
			Level:   LevelStream,
			Status:  StatusUp,
			Latency: time.Since(started),
			Message: device.Name + ": tout répond",
		}
	}

	return Diagnosis{
		Device:  device,
		Level:   LevelPort,
		Status:  StatusUp,
		Latency: time.Since(started),
		Message: device.Name + ": réseau et port OK",
	}
}

func errorDetail(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
