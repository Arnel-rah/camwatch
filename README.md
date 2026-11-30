# Camwatch

A small Go tool for diagnosing a network device and its RTSP stream.

## Run the diagnostic

```sh
go run ./cmd/checker
```

The address and timeout are configured in `cmd/checker/main.go`. The diagnostic checks, in order:

1. Network availability via ICMP ping.
2. TCP port accessibility.
3. An RTSP `200 OK` response to an `OPTIONS` request.

The diagnostic stops at the first failure. On Linux, unprivileged ping depends on the system's ICMP configuration (`net.ipv4.ping_group_range`).

## Test with MediaMTX

Start a local RTSP server:

```sh
docker run --rm -p 8554:8554 bluenviron/mediamtx
```

Set the address to `127.0.0.1:8554` in `cmd/checker/main.go`, then run the diagnostic.
