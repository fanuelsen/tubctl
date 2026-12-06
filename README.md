<p align="center"><img src="logo.png" alt="tubctl logo" width="220"></p>

# tubctl

LAN-only control for Bestway Airjet hot tubs over the Gizwits GAgent protocol. No cloud, no Bestway account.

A small Go server + CLI that speaks directly to the WiFi module in your tub.

<p align="center"><img src="screenshot.png" alt="tubctl web interface" width="320"></p>

Disclaimer: This is absolutely not vibecoded!!!11 Every line of code was carefully engineered after asking Claude, please make this secure and bulletproof, make no mistakes.

## Why

The official Bestway Smart Hub app is the only first-party way to control these tubs from a phone, tubctl uses direct LAN connection: your browser talks to a service on your network, the service talks to the tub over plain TCP. Nothing leaves your house, nothing depends on Bestway's backend staying up (if using the cloud version).

## What it does

- **Web UI**: current/target temperature, toggles for heater/filter/bubbles/lock, and an auto-stop schedule that heats now and cuts off at a chosen time — either heat-only (leaving the filter pump circulating) or heat and filter together.
- **CLI**: read state, set attributes, stream live changes from a terminal.
- **HTTP API**: `GET /api/state`, `POST /api/set`.
- Single ~8 MB static binary, ~5 MB RAM at idle.
- Every change is logged with a before/after diff, so you can `docker logs -f tubctl` and audit what's happening on the tub.

## Compatibility

Supports two controller versions:

| Controller                        | Product key                           | Additional writable attributes                                                                |
|-----------------------------------|---------------------------------------|-----------------------------------------------------------------------------------------------|
| 2022 Bestway Airjet (S100201)     | `fbc861733103419b9c2a09c71584cfe5`    | Filter and bubble reservation and duration timers, earth-test switch                          |
| Airjet_V01                        | `d3ac9226d983470284b5d133cf4fd6b4`    | None. Filter and bubble runtime counters are distinct from reservation and duration timers.   |

It selects the Gizwits LAN layout on TCP 12416 from the status payload size.

The tub itself must be paired to your WiFi already (see **Pairing** below).

## Quick start

### Docker

```bash
docker run -d --restart unless-stopped \
  --name tubctl \
  -p 3000:3000 \
  -e TUB_HOST=192.168.1.50 \
  fanuelsen/tubctl:latest

# open http://localhost:3000
```

Images are published to both **Docker Hub** (`fanuelsen/tubctl`) and the
**GitHub Container Registry** (`ghcr.io/fanuelsen/tubctl`) — use whichever you
prefer; they're built from the same source and tagged identically (`latest` plus
each `vX.Y.Z` release). Both publish `linux/amd64` and `linux/arm64`.

Or with the included compose file:

```bash
git clone https://github.com/fanuelsen/tubctl.git
cd tubctl
TUB_HOST=192.168.1.50 docker compose up -d
```

### Standalone binary

Download from the [GitHub releases page](https://github.com/fanuelsen/tubctl/releases) (linux/amd64), or build from source:

```bash
go build -o tubctl ./cmd/tubctl
TUB_HOST=192.168.1.50 ./tubctl serve
```

## Configuration

All configuration is via environment variables:

| variable | default | meaning |
|---|---|---|
| `TUB_HOST` | `172.31.0.105` | tub IP on the LAN |
| `TUB_PORT` | `12416` | Gizwits TCP control port |
| `PORT` | `3000` | HTTP server port (serve mode) |
| `TIME_FORMAT` | `24` | UI clock format: `24` or `12` |
| `TZ` | `UTC` | scheduler timezone (IANA name, e.g. `Europe/Oslo`) |
| `DATA_DIR` | `./data` | where recurring schedules persist (`schedules.json`); the Docker image uses `/data` |
| `AUTH_TOKEN` | _(unset)_ | optional shared secret required on write endpoints (see [Security model](#security-model)) |
| `ALLOWED_HOSTS` | _(unset)_ | optional comma-separated Host allowlist (anti DNS-rebinding) |
| `LOG_LEVEL` | `info` | `debug` / `info` / `warn` / `error` |

## CLI

The Docker image's default command is `serve`. The binary itself has more subcommands:

```bash
tubctl state                                # read and print current state
tubctl set heat_power=1 temp_set=38         # write attributes, verify each
tubctl set locked=0
tubctl watch                                # poll every 2s, print diffs
tubctl watch -interval 500ms
tubctl serve                                # what Docker runs by default
tubctl help
tubctl version
```

From inside the running container:

```bash
docker exec -it tubctl /tubctl state
docker exec -it tubctl /tubctl set wave_power=1
```

**Writable attributes**: `power`, `heat_power`, `filter_power`, `wave_power`, `locked`, `earth`, `temp_set_unit` (0=°F, 1=°C), `temp_set` (20-40 °C), `heat_appm_min`, `heat_timer_min`, `filter_appm_min`, `filter_timer_min`, `wave_appm_min`, `wave_timer_min`. The `*_appm_min` fields are countdown-to-start timers; the `*_timer_min` fields are duration-while-running timers (both in minutes, uint16).

## HTTP API

| method | path | body | returns |
|---|---|---|---|
| `GET`  | `/api/state`  | — | full current state, JSON |
| `POST` | `/api/set`    | `{"heat_power":1,"temp_set":38}` | new state after the write |
| `GET`  | `/api/health` | — | `{"ok":true,"connected":true}` |
| `GET`  | `/api/config` | — | UI config (e.g. `timeFormat`) |
| `GET`  | `/api/events` | — | server-sent event stream of live state changes (used by the web UI) |
| `GET`  | `/api/schedules` | — | recurring daily windows, JSON array |
| `PUT`  | `/api/schedules` | `[{"enabled":true,"start":"17:00","stop":"22:00","mode":"heat"}]` | the saved list |

State JSON shape matches the writable attribute names plus `temp_now` (read-only current water temp), `temp_unit` (`"C"`/`"F"` friendly alias), `heat_temp_reach` (water reached set temp), and `errors` (string list of any active fault flags).

### Recurring schedules

The tub firmware only has one-shot countdown timers, so it can't repeat a schedule
day to day. Instead, `tubctl serve` runs a small scheduler: each entry is a daily
window (`start`/`stop` as 24h `HH:MM`) that heats the tub between those times. At a
window's end, `mode` decides what stops — `"heat"` cuts the heater but keeps the
filter pump circulating (the heater needs that water flow), while `"all"` stops the
pump too. Windows persist to `${DATA_DIR}/schedules.json` and apply only while the
server is running.

## Security model

tubctl is designed for a **trusted LAN** — there is no per-user login. To stop a
malicious web page (CSRF / DNS rebinding) from driving the tub through a victim's
browser, the write endpoints (`POST /api/set`, `PUT /api/schedules`) enforce:

- `Content-Type: application/json` (blocks CORS "simple request" smuggling),
- rejection of cross-site requests (`Sec-Fetch-Site`),
- an optional **`AUTH_TOKEN`** — when set, writes require it via `X-Auth-Token`
  or `Authorization: Bearer`; the web UI prompts once and remembers it,
- an optional **`ALLOWED_HOSTS`** allowlist (defeats DNS rebinding).

Request bodies are size-limited and setpoints are range-validated server-side.
Read endpoints (`/api/state`, `/api/events`) are unauthenticated by design. Don't
expose the port to the public internet; if you must, put it behind a reverse
proxy with TLS and auth and set `AUTH_TOKEN` + `ALLOWED_HOSTS`.

## Pairing

tubctl assumes the tub is already on your home WiFi. Initial pairing still requires the official Bestway iOS/Android app: hold the tub's WiFi button for 10 seconds, then walk through the app's pairing flow — it joins the tub's temporary SoftAP and pushes your home WiFi credentials. tubctl could implement this (the Gizwits protocol command for it is documented) but it would require either monitor-mode WiFi capture to confirm the packet format, or a fake-AP setup; the value-to-effort ratio is low for something used once per device lifetime.

## Protocol notes

tubctl speaks the **Gizwits GAgent LAN protocol** on TCP 12416 (and UDP 12414 for discovery). Plaintext binary, well documented in:

- [Apollon77/node-ph803w PROTOCOL.md](https://github.com/Apollon77/node-ph803w/blob/main/PROTOCOL.md) — protocol reference for a different Gizwits device, same wire format.
- The Gizwits SoC SDK headers, e.g. [xuhongv/StudyInEsp8266/...gizwits_protocol.h](https://github.com/xuhongv/StudyInEsp8266/blob/master/Gizkit_soc_pet/app/Gizwits/gizwits_protocol.h).

A few gotchas worth recording for anyone implementing this from scratch:

- The `attrFlags` field in cmd `0x0093` (control device) is byte-order-exchanged by the device on receipt. Multi-byte attrFlags **must be sent big-endian on the wire** even though the C bitfield struct on the device expects little-endian after reversal. Sending little-endian silently fails — the device acks but ignores the write.
- Status reports use magic byte `0x03` (reply to read) or `0x04` (auto-pushed state-change report). Same payload layout; the parser must accept both.
- The product-specific datapoint layout is fetchable, no auth required:
  ```bash
  curl -H "X-Gizwits-Application-Id: 98754e684ec045528b073876c34c7348" \
    "http://usapi.gizwits.com/app/datapoint?product_key=<your_product_key>"
  ```
  Discover your product key via UDP broadcast on 12414 (see `internal/tub/client.go`).

## Building

```bash
go build -o tubctl ./cmd/tubctl

# static linux build for distribution
CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -trimpath -o tubctl ./cmd/tubctl
```

The static webapp files are embedded into the binary via `embed.FS`, so deployment is just the binary — no separate `public/` to ship.

## Project layout

```
cmd/tubctl/      subcommand dispatch + serve/state/set/watch entrypoints
internal/tub/    Gizwits LAN client (framing, UDP discover, TCP handshake, read/write)
internal/web/    HTTP handlers + embedded webapp (public/index.html)
data/            cached Gizwits datapoint spec for the verified tub
```

## Acknowledgements

- [Apollon77/node-ph803w](https://github.com/Apollon77/node-ph803w) — Gizwits protocol reverse-engineering notes that made this possible.
- [cdpuk/ha-bestway](https://github.com/cdpuk/ha-bestway) — Home Assistant integration that documents the Bestway-flavored attribute names. (Different approach: cdpuk uses the Bestway cloud API and requires a Bestway account; tubctl is LAN-only.)
- [visualapproach/WiFi-remote-for-Bestway-Lay-Z-SPA](https://github.com/visualapproach/WiFi-remote-for-Bestway-Lay-Z-SPA) — documents the underlying tub-controller serial protocol (the hardware-mod alternative to this software-only approach).
