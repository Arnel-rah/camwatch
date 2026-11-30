# Camwatch

A small Go tool for diagnosing a network device and its RTSP stream.

## Run the diagnostic

```sh
go run ./cmd/checker
```

By default, the tool loads devices from `devices.yaml`. Specify another file with:

```sh
go run ./cmd/checker -config path/to/devices.yaml
```

Example configuration:

```yaml
devices:
  - name: Front camera
    ip: 192.168.1.10
    port: 554
    type: camera
  - name: Office switch
    ip: 192.168.1.2
    port: 80
    type: switch
```

Supported device types are `camera`, `switch`, and `server`. Each device is checked concurrently, and results are printed in the same order as the YAML list. The diagnostic checks, in order:

1. Network availability via ICMP ping.
2. TCP port accessibility.
3. For cameras only, an RTSP `200 OK` response to an `OPTIONS` request.

The diagnostic stops at the first failure. On Linux, unprivileged ping depends on the system's ICMP configuration (`net.ipv4.ping_group_range`).

## Test with MediaMTX

Start a local RTSP server:

```sh
docker run --rm -p 8554:8554 bluenviron/mediamtx
```

The default `devices.yaml` targets `127.0.0.1:8554`, so run the diagnostic while MediaMTX is running.
