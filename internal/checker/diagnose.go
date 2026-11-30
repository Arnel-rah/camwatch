package checker

import (
	"fmt"
	"net"
	"time"
)

type Stage string

const (
	StageNetwork Stage = "network"
	StagePort    Stage = "port"
	StageStream  Stage = "stream"
)

type Diagnosis struct {
	NetworkOK bool
	PortOK    bool
	StreamOK  bool
	FailedAt  Stage
	Message   string
	Err       error
}

func Diagnose(address string, timeout time.Duration) Diagnosis {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return Diagnosis{
			FailedAt: StageNetwork,
			Message:  "Adresse invalide",
			Err:      fmt.Errorf("invalid address %q: %w", address, err),
		}
	}

	ping := CheckPing(host, timeout)
	if !ping.Up {
		return Diagnosis{
			FailedAt: StageNetwork,
			Message:  "Réseau KO (ping ICMP)",
			Err:      ping.Err,
		}
	}

	result := Diagnosis{NetworkOK: true}
	port := CheckTCP(address, timeout)
	if !port.Up {
		result.FailedAt = StagePort
		result.Message = "Réseau OK, port TCP KO"
		result.Err = port.Err
		return result
	}
	result.PortOK = true

	stream := CheckRTSP(address, timeout)
	if !stream.Up {
		result.FailedAt = StageStream
		result.Message = "Réseau OK, port TCP OK, flux RTSP KO"
		result.Err = stream.Err
		return result
	}

	result.StreamOK = true
	result.Message = "Réseau OK, port TCP OK, flux RTSP OK"
	return result
}
