# Camwatch

Camwatch is a small network and RTSP monitoring CLI written in Go. It is designed as a learning project around a practical infrastructure-monitoring workflow: inventory devices, check their reachability, and report actionable status.

## What it checks

For each configured device, Camwatch runs checks in order:

1. ICMP ping for network reachability.
2. TCP connection to the configured port, even when ping receives no reply.
3. RTSP `OPTIONS` request for cameras only, when the TCP port is reachable.

The diagnostic stops when neither ICMP nor TCP confirms reachability, or when a required service check fails.

Devices are checked concurrently with a configurable worker limit. Results preserve the inventory order and include the status, failed level, elapsed time, and technical error detail where available. Camwatch does not read or record video.

Statuses:

- `UP`: the configured TCP port and all applicable RTSP checks passed. A missing ICMP reply does not override successful service checks.
- `DEGRADED`: the device is reachable, but its TCP service or RTSP check failed, or the camera requested RTSP authentication.
- `DOWN`: neither ICMP nor TCP confirmed that the device is reachable.

## Requirements

- Go 1.26.5 or later.
- Network access to the configured devices.
- On Linux, unprivileged ICMP ping may be blocked by system permissions or the network (see `net.ipv4.ping_group_range`). Camwatch still checks the TCP port after a ping failure, so cameras that block ICMP can be recognized as reachable.

## Configure devices

Edit `devices.yaml` or provide a path to another YAML file:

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
  - name: Monitoring server
    ip: 192.168.1.20
    port: 443
    type: server
```

Supported types are `camera`, `switch`, and `server`. Each device requires a name, IP address or resolvable host name, port (`1`-`65535`), and type. Switches and servers are checked by ping and TCP only. For cameras, an RTSP `401 Unauthorized` response is reported as `DEGRADED` with an authentication-required message; Camwatch does not currently authenticate to the camera.

## Run

```sh
go run ./cmd/checker
```

Available options:

```text
-config   path to the device YAML file (default: devices.yaml)
-timeout  timeout for each individual check (default: 5s)
-workers  maximum devices checked concurrently (default: 10)
-format   output format: table or json (default: table)
-watch    continuously repeat diagnostics until interrupted
-interval delay between checks in watch mode (default: 30s)
-metrics-addr serve Prometheus metrics on this address (disabled by default; requires -watch)
-report-url  HTTPS URL of the central report API
-site-id     site identifier registered with the central API
-report-ca   optional CA PEM file for a private central API certificate
```

Examples:

```sh
go run ./cmd/checker -config devices.yaml -timeout 3s -workers 5
go run ./cmd/checker -format json
go run ./cmd/checker -watch -interval 1m
go run ./cmd/checker -watch -interval 30s -format json
go run ./cmd/checker -watch -interval 30s -metrics-addr 127.0.0.1:9090
CAMWATCH_REPORT_TOKEN="$SITE_A_TOKEN" go run ./cmd/checker -watch -report-url https://monitor.example.com -site-id site-a
```

`-report-url` and `-site-id` must be used together. The agent reads its bearer token from `CAMWATCH_REPORT_TOKEN`; it sends one report after each scan, or after every scan in watch mode. The URL must use HTTPS. For a private CA, pass its PEM certificate with `-report-ca`.

Watch mode marks each device as `INITIAL`, `UNCHANGED`, or `CHANGED` when its health status transitions, and stops cleanly with `Ctrl+C` after the current check cycle. In watch mode, JSON output is newline-delimited (one report per cycle).

## Prometheus metrics

Metrics are opt-in and available while Camwatch is running in watch mode:

```sh
curl http://127.0.0.1:9090/healthz
curl http://127.0.0.1:9090/metrics
```

The exporter reports current device status, latest diagnostic latency, last-check timestamp, status counters, and total scan duration. Configure Prometheus to scrape `127.0.0.1:9090`. The endpoint has no authentication and exposes device names and IP addresses; keep it on loopback or a trusted, access-controlled network.

The JSON output includes a summary and per-device latency in milliseconds for scripts and other tools. In one-shot mode, the process exits with `0` when all devices are `UP`, `1` when one or more devices are `DEGRADED` or `DOWN`, and `2` for configuration, argument, or output errors.

## Send reports to a central server

The optional HTTPS reporting client sends one inventory snapshot after each diagnostic cycle. Configure the site ID and HTTPS API URL, and provide that site's bearer token via the `CAMWATCH_REPORT_TOKEN` environment variable. Generate independent random tokens of at least 32 characters and keep them in a secret manager or protected environment configuration; do not put token values in YAML or commit them. The client does not follow redirects, so credentials cannot be forwarded to a redirected endpoint.

Create a site token and a separate admin token in your deployment's secret manager. Copy [agents.example.yaml](./agents.example.yaml) to the ignored local `agents.yaml`; it contains environment-variable names only. Start the central API with a TLS certificate whose name matches the DNS name agents use:

```sh
CAMWATCH_ADMIN_TOKEN="$ADMIN_TOKEN" \
CAMWATCH_SITE_A_TOKEN="$SITE_A_TOKEN" \
go run ./cmd/server \
  -listen 0.0.0.0:8443 \
  -tls-cert server.crt \
  -tls-key server.key \
  -agents agents.yaml
```

The listener defaults to loopback. Bind to a routable interface only behind a firewall and with a valid TLS certificate. Open only the API port to the agent sites. Agents initiate outbound HTTPS, so camera ports do not need to be exposed. A private CA can be supplied on the agent with `-report-ca server-ca.crt`.

The API persists the latest report per site in `data/reports/` with restricted file permissions. An admin token can list reports; agents are not authorized to read them:

```sh
curl --fail --cacert server-ca.crt \
  -H "Authorization: Bearer $ADMIN_TOKEN" \
  https://monitor.example.com:8443/api/v1/reports
```

Run an agent at the site with:

```sh
CAMWATCH_REPORT_TOKEN="$SITE_A_TOKEN" \
go run ./cmd/checker \
  -watch \
  -interval 30s \
  -report-url https://monitor.example.com:8443 \
  -site-id site-a \
  -report-ca server-ca.crt
```

The API validates report contents and the token-to-site mapping. The first version does not queue reports while offline. In watch mode a failed upload is printed to stderr and the agent continues scanning; in one-shot mode it returns an error. It uses bearer tokens over TLS (not mTLS yet), stores only the latest report per site, and is a prototype rather than a hardened multi-tenant service.

## Try locally with MediaMTX

Start a local RTSP server:

```sh
docker run --rm -p 8554:8554 bluenviron/mediamtx
```

Add a camera pointing to `127.0.0.1:8554` in the YAML file, then run Camwatch. Stop MediaMTX and run it again to see the status change.

## Test and validate

```sh
go test ./...
go test -race ./...
go vet ./...
```
