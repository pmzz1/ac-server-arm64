<div align="center">
  <img src="./assets/banner.svg" alt="ac-server-arm64 banner" width="100%" />

  <p>
    <a href="./README.md">简体中文</a> | <strong>English</strong>
  </p>

  <p>
    <img src="https://img.shields.io/badge/Platform-Linux_ARM64_(aarch64)-0f172a?style=flat-square&logo=linux&logoColor=white" alt="Platform: Linux ARM64" />
    <img src="https://img.shields.io/badge/Backend-Go_1.26-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go 1.26" />
    <img src="https://img.shields.io/badge/Frontend-React_19_+_TypeScript-38bdf8?style=flat-square&logo=react&logoColor=white" alt="React 19 + TypeScript" />
    <img src="https://img.shields.io/badge/Database-SQLite_WAL_(CGO--Free)-a855f7?style=flat-square&logo=sqlite&logoColor=white" alt="SQLite WAL" />
    <img src="https://img.shields.io/badge/Engine-AssettoServer_v0.0.55--pre49-e10600?style=flat-square" alt="AssettoServer v0.0.55-pre49" />
    <img src="https://img.shields.io/badge/License-MIT_(Original_Code)-22c55e?style=flat-square" alt="License: MIT" />
  </p>
</div>

---

## Overview

`ac-server-arm64` is a production-hardened, native Linux ARM64 (`aarch64`) multiplayer server stack for **Assetto Corsa**, verified on Ubuntu 22.04+ ARM64 instances (such as Oracle Cloud Always Free Ampere A1 `VM.Standard.A1.Flex`).

The repository pairs native `AssettoServer` configuration templates with two generations of telemetry and server management tooling:

- **v2 Unified Single-Binary Platform (Recommended: `ac-hub/` + `ac-server/`)**: **AC Hub** combines a Go 1.26 backend, an embedded React 19 + TypeScript SPA (`go:embed all:dist`), and a pure-Go SQLite WAL database (`modernc.org/sqlite`, `CGO_ENABLED=0`) into a single static binary. Without requiring Node.js, Python, or Docker on the host, it delivers an F1 TV-style live timing tower, a 5 Hz WebSocket + 60 fps interpolated live track map, persistent laptime leaderboards, structured server configuration, 32 MiB chunked mod uploads, and dedicated showcase pages for parallel 24/7 freeroam servers (such as Shutoko C1 and Mount Akina).
- **v1 Classic Modular Stack (Legacy Compatibility: `ac-server-manager/` + `ac-stracker/`)**: Dockerized ARM64 build automation for `assetto-server-manager v1.7.9` and a Python 3.8-patched `ac-stracker` container. AC Hub ships with an idempotent `import-stracker` SQLite migration command and a two-phase (`Phase A -> Phase B`) cutover design for zero-downtime upgrades.

---

## Key Features

- **Zero-Dependency Static Binary**: Compiled with `CGO_ENABLED=0` and self-hosted `@fontsource` typography (Inter Variable and JetBrains Mono, zero external Google Fonts or CDN requests), keeping resident memory minimal on ARM64 cloud VMs.
- **5 Hz Live Telemetry Map & F1 TV Timing Tower**: Speaks the little-endian Kunos UDP plugin protocol natively (`internal/acudp`), streaming 5 Hz snapshots/deltas over `WS /api/live/ws` to a 60 fps interpolated HTML5 Canvas map with 24 mini-sectors, live gaps/intervals, and position-change indicators. Automatically serves track `map.png` + `data/map.ini` when present, or falls back to a 1,000-bucket spline outline sampled directly from valid laps.
- **Spline-Interpolated Sectors & Driver Career Analytics**: Computes `S1` / `S2` / `S3` splits via linear `splinePos` interpolation across `CAR_UPDATE` frames (color-coded purple for overall best, green for personal best, yellow for slower) alongside combined Theoretical Best laps; includes filterable leaderboards (`all`, `30d`, `7d`), driver career profiles, and uPlot laptime progression charts.
- **Structured Admin Panel & Cloudflare-Friendly Chunked Uploads**: Content-driven UI pickers for tracks, layouts, cars, skins, legal tyres, and weather; writes `server_cfg.ini`, `entry_list.ini`, and `extra_cfg.yml` with automatic backups while preserving exact `AssettoServer` key casing and unknown fields; supports **32 MiB chunked ZIP uploads** (`/api/admin/content/upload/*`) to upload multi-gigabyte track and car packs cleanly behind Cloudflare's 100 MB per-request limit.
- **24/7 Parallel Multi-Cruise Showcases & Idle Tidal Autopilot**: Configure multiple parallel freeroam/traffic servers via `cruises[]` (e.g., `/shutoko` C1 Highway, `/akina` Downhill Touge, or `/cruise/:cruiseId`) with live `/INFO` player counts, allowed JDM car cards, one-click Content Manager join links, and mod download codes; includes an optional zero-player highway physics simulator (`cruise.autopilot`, IDM car-following over `fast_lane.ai` splines with an organic `tidal` daily/weekend raised-cosine schedule that drops to `0%` CPU immediately when any real driver joins).
- **Two-Phase Zero-Downtime Cutover & Multi-Channel Webhooks**: Run in `Phase A` (`server.managed: false`, passive UDP telemetry observer) or `Phase B` (`server.managed: true`, full `AssettoServer` process supervision with crash backoff and live `WS /api/admin/logs` streaming); push `pb`, `record`, and `session_end` alerts to Discord Webhooks, OneBot v11, or generic HTTP Webhooks.

---

## System Architecture

```mermaid
flowchart TB
    subgraph Clients["Clients & External Integrations"]
        Player["AC Client / Content Manager"]
        Browser["Web SPA Client (React 19 + 60fps Canvas)"]
        Notify["Discord / OneBot v11 / Webhook"]
    end

    subgraph Proxy["Edge & Reverse Proxy Layer"]
        Nginx["Nginx TLS Reverse Proxy (HTTPS & 302 Join Redirects)"]
    end

    subgraph ACHub["AC Hub Single Static Binary (Go 1.26, TCP 8780)"]
        Router["REST API + WebSocket Router (chi + go:embed SPA)"]
        LiveHub["Live Telemetry & Sector Engine (internal/acudp + internal/live)"]
        AdminMgr["Config Editor / 32MiB Chunked Upload / Process Supervisor (internal/admin)"]
        CruiseSvc["Multi-Cruise /INFO Poller & Tidal Autopilot (internal/cruise)"]
        SQLite[("SQLite WAL Store (achub.db)")]
    end

    subgraph GameServers["Native ARM64 AssettoServer Fleet"]
        MainAC["Main Race AssettoServer (TCP/UDP 9600, HTTP 8081)"]
        CruiseSRP["24/7 Cruise Instance 1: Shutoko SRP (HTTP 8082 /INFO)"]
        CruiseAkina["24/7 Cruise Instance 2: Mount Akina (HTTP 8083 /INFO)"]
    end

    subgraph Legacy["Historical Laptime Migration"]
        StrackerDB[("Legacy Stracker DB (stracker.db3)")]
    end

    Player -->|"Multiplayer Sync (TCP/UDP 9600, HTTP 8081)"| MainAC
    Browser -->|"HTTPS / WSS"| Nginx
    Nginx -->|"Proxy Pass http://127.0.0.1:8780"| Router
    Nginx -->|"302 Redirect to acstuff.club Join URL"| Player

    Router <--> LiveHub
    Router <--> AdminMgr
    Router <--> CruiseSvc
    LiveHub --> SQLite
    AdminMgr --> SQLite
    LiveHub -->|"PB / Track Record / Session End"| Notify

    MainAC <-->|"Kunos UDP Plugin Protocol (127.0.0.1:12000 / 11000)"| LiveHub
    AdminMgr -->|"Phase B: Process Supervision + cfg Read/Write + stdout Stream"| MainAC
    CruiseSvc -->|"HTTP Poll /INFO"| MainAC
    CruiseSvc -->|"HTTP Poll /INFO"| CruiseSRP
    CruiseSvc -->|"HTTP Poll /INFO"| CruiseAkina
    StrackerDB -.->|"Idempotent Import (achub import-stracker)"| SQLite
```

---

## Directory Structure

```text
ac-server-arm64/
├── ac-hub/                          # [v2 Primary] Unified Go + React telemetry, leaderboard & manager
│   ├── cmd/
│   │   ├── achub/                   # Main binary entrypoint (HTTP/WS server, passwd & import-stracker)
│   │   └── import-stracker/         # Standalone CLI tool for Stracker SQLite migration
│   ├── internal/
│   │   ├── acudp/                   # Little-endian Kunos UDP plugin protocol codec & client
│   │   ├── admin/                   # Session auth, cfg validation/writer, presets, chunked upload, process mgr
│   │   ├── api/                     # Public REST/WS handlers, car previews/badges & track map/outline endpoints
│   │   ├── config/                  # YAML config schema, defaults & multi-cruise normalization
│   │   ├── cruise/                  # Parallel /INFO status poller & fast_lane.ai tidal highway simulation
│   │   ├── live/                    # Live session state machine, spline sector estimator & 5Hz broadcaster
│   │   ├── notify/                  # Discord / OneBot v11 / generic Webhook event dispatcher
│   │   ├── store/                   # CGO-free SQLite (WAL) schema & leaderboard/driver queries
│   │   ├── strackerimport/          # Idempotent Stracker database importer
│   │   └── trackid/                 # Canonical track|layout composite ID helpers
│   ├── web/                         # React 19 + TypeScript + Tailwind CSS 4 + uPlot SPA (embedded via go:embed)
│   ├── deploy/ac-hub.service        # Hardened systemd unit for AC Hub
│   ├── docs/CONTRACT.md             # Full SQLite schema, UDP packet spec & REST/WS API contract
│   ├── build.ps1                    # Windows PowerShell frontend build + Linux ARM64 cross-compile script
│   └── config.example.yml           # Annotated AC Hub configuration template
├── ac-server/                       # AssettoServer (linux-arm64) installer & sanitized configs
│   ├── cfg/
│   │   ├── data_track_params.ini    # Cleaned CSP track timezone/lighting parameters
│   │   ├── extra_cfg.yml            # AssettoServer config (Legacy UDP plugin & IP redaction enabled)
│   │   ├── server_cfg.ini.example   # Base server configuration template
│   │   └── entry_list.ini.example   # Entry list template
│   └── download_assettoserver.sh    # Installer script for AssettoServer v0.0.55-pre49 (linux-arm64)
├── deploy/                          # Host kernel tuning & reverse proxy templates
│   ├── nginx-ac.conf.example        # Nginx TLS reverse proxy & one-click Content Manager join redirect
│   └── sysctl-ac-udp.conf           # 2 MB Linux kernel UDP socket buffer tuning
├── ac-server-manager/               # [v1 Legacy] ARM64 Docker multi-stage build script for Server Manager v1.7.9
└── ac-stracker/                     # [v1 Legacy] Python 3.8 + ARM64 Dockerized Stracker stack
```

---

## Port & Service Matrix

| Component | Default Bind / Port | Protocol | Exposure | Purpose |
| --- | --- | --- | --- | --- |
| `AssettoServer` (Main) | `0.0.0.0:9600` | TCP + UDP | Public Internet | Multiplayer handshake and real-time vehicle physics sync |
| `AssettoServer` (HTTP) | `0.0.0.0:8081` | TCP (HTTP) | Public Internet | Lobby metadata (`/INFO`) and Content Manager join queries |
| `AC Hub` (Web & API) | `0.0.0.0:8780` | TCP (HTTP/WS) | Reverse Proxy | Embedded React SPA, public REST API, 5 Hz live WS & admin panel |
| `AC Hub` (UDP Listen) | `127.0.0.1:12000` | UDP | Loopback Only | Receives Kunos UDP telemetry packets from `AssettoServer` |
| `AC Hub` (UDP Send) | `127.0.0.1:11000` | UDP | Loopback Only | Sends chat, kick, next-session & restart commands to `AssettoServer` |
| Parallel Cruise Servers | `127.0.0.1:8082` / `8083` | TCP (HTTP) | Public Game Ports | Optional 24/7 freeroam `AssettoServer` `/INFO` endpoints polled by AC Hub |
| `ac-server-manager` (v1) | `0.0.0.0:8772` | TCP (HTTP) | Reverse Proxy | Legacy v1 web panel (retired after AC Hub Phase B cutover) |
| `ac-stracker` (v1) | `0.0.0.0:23232` / `50042` | TCP | Proxy / Optional | Legacy v1 Stracker web UI and `ptracker` port (retired after migration) |

---

## Prerequisites & Quick Start (Ubuntu 22.04+ ARM64)

### Prerequisites

- **Target Host**: Linux `aarch64` (Ubuntu 22.04 / 24.04 LTS) with firewall rules allowing `9600/tcp`, `9600/udp`, `8081/tcp`, and your HTTPS reverse-proxy port.
- **Build Machine** (cross-compile from any Windows, macOS, or Linux workstation; no compiler toolchain needed on the server):
  - Go `>= 1.26`
  - Node.js `>= 20` and `npm`
- **Licensed Game Assets**: Copy `content/` (tracks and cars) and `system/` from a licensed Assetto Corsa installation into `/opt/ac-server/`.

### 1. Tune Kernel UDP Buffers

Prevent burst packet loss on high-frequency `CAR_UPDATE` telemetry datagrams:

```bash
sudo cp deploy/sysctl-ac-udp.conf /etc/sysctl.d/99-ac-udp.conf
sudo sysctl -p /etc/sysctl.d/99-ac-udp.conf
```

### 2. Install AssettoServer (ARM64)

```bash
sudo mkdir -p /opt/ac-server
sudo cp -r ac-server/cfg /opt/ac-server/
bash ac-server/download_assettoserver.sh /opt/ac-server

# Initialize configuration files (then upload your licensed content/ and system/ folders)
sudo cp /opt/ac-server/cfg/server_cfg.ini.example /opt/ac-server/cfg/server_cfg.ini
sudo cp /opt/ac-server/cfg/entry_list.ini.example /opt/ac-server/cfg/entry_list.ini
```

Ensure `/opt/ac-server/cfg/server_cfg.ini` (`[SERVER]` section) points to the local UDP plugin ports (and `EnableLegacyPluginInterface: true` remains enabled in `/opt/ac-server/cfg/extra_cfg.yml`):

```ini
UDP_PLUGIN_LOCAL_PORT=11000
UDP_PLUGIN_ADDRESS=127.0.0.1:12000
```

### 3. Build AC Hub Static Binaries

- **Cross-compile from Windows (PowerShell 5.1+)**:

```powershell
cd ac-hub
.\build.ps1
```

This builds the Vite SPA and outputs static `linux/arm64` binaries (`achub` and `import-stracker`) to `..\antigravity_process\ac-hub\`.

- **Build manually on Linux / macOS**:

```bash
cd ac-hub/web && npm ci && npm run build && cd ..
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags "-s -w" -o achub ./cmd/achub
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags "-s -w" -o import-stracker ./cmd/import-stracker
```

### 4. Deploy AC Hub & Two-Phase Cutover

Upload `achub` to `/opt/ac-hub/achub` and initialize `/opt/ac-hub/config.yml`:

```bash
sudo mkdir -p /opt/ac-hub/data
sudo cp ac-hub/config.example.yml /opt/ac-hub/config.yml
sudo chmod +x /opt/ac-hub/achub
sudo chown -R ubuntu:ubuntu /opt/ac-hub /opt/ac-server
```

#### Option A: Clean Install in Full Takeover Mode (Phase B)

1. Edit `/opt/ac-hub/config.yml`, setting `server.managed: true`, `public.server_name`, and `public.join_url`.
2. Set the initial administrator password (if omitted on an empty database, AC Hub generates a random password for `admin` on first boot and prints it to `journalctl -u ac-hub`):

```bash
/opt/ac-hub/achub --config /opt/ac-hub/config.yml passwd admin <ADMIN_PASSWORD>
```

3. Enable and start the `systemd` service:

```bash
sudo cp ac-hub/deploy/ac-hub.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now ac-hub
```

#### Option B: Zero-Downtime Upgrade from v1 (`ac-server-manager` + `ac-stracker`)

1. **Phase A (Passive Telemetry Observer & Stracker Migration)**:
   - Stop `ac_stracker` to release UDP port `12000` (`sudo docker stop ac_stracker`) and back up `/opt/ac-stracker/data/stracker.db3`.
   - Idempotently import all historical drivers, sessions, and laps (alternatively run standalone `import-stracker -db /opt/ac-hub/data/achub.db -src /opt/ac-stracker/data/stracker.db3`):

```bash
/opt/ac-hub/achub --config /opt/ac-hub/config.yml import-stracker /opt/ac-stracker/data/stracker.db3
```

   - Keep `server.managed: false` in `/opt/ac-hub/config.yml` and start `ac-hub` to verify live timing and migrated leaderboards alongside your running server.
2. **Phase B (Full Takeover)**:
   - Stop and disable the legacy manager: `sudo systemctl disable --now ac-server-manager`.
   - Set `server.managed: true` in `/opt/ac-hub/config.yml` and restart AC Hub: `sudo systemctl restart ac-hub`.

### 5. Configure Nginx HTTPS Reverse Proxy

Using [`deploy/nginx-ac.conf.example`](./deploy/nginx-ac.conf.example) as a template, proxy your domain to `http://127.0.0.1:8780` with WebSocket `Upgrade` / `Connection` headers enabled, and configure your one-click Content Manager invite subdomain (e.g., `https://race.<YOUR_DOMAIN>`) to redirect with:

```nginx
return 302 https://acstuff.club/s/q:race/online/join?ip=<YOUR_SERVER_IP>&httpPort=8081;
```

---

## Configuration Reference (`ac-hub/config.yml`)

| Key | Type | Default | Description |
| --- | --- | --- | --- |
| `listen` | `string` | `"0.0.0.0:8780"` | HTTP and WebSocket bind address (bind to `127.0.0.1:8780` behind local Nginx if preferred) |
| `db` | `string` | `"/opt/ac-hub/data/achub.db"` | Path to the SQLite WAL database file (auto-initialized on startup) |
| `ac_server_dir` | `string` | `"/opt/ac-server"` | Root `AssettoServer` directory containing `cfg/` and `content/` |
| `plugin.listen` | `string` | `"127.0.0.1:12000"` | Local UDP address receiving telemetry datagrams (`UDP_PLUGIN_ADDRESS`) |
| `plugin.send` | `string` | `"127.0.0.1:11000"` | Local UDP target for server control commands (`UDP_PLUGIN_LOCAL_PORT`) |
| `server.managed` | `bool` | `false` | `false`: Phase A passive observer; `true`: Phase B process supervision & config writing |
| `server.autostart` | `bool` | `true` | Automatically start `AssettoServer` on AC Hub boot when `server.managed=true` |
| `server.binary` | `string` | `"/opt/ac-server/AssettoServer"` | Path to the `AssettoServer` executable |
| `server.restart_backoff` | `bool` | `true` | Automatically restart `AssettoServer` with exponential backoff upon unexpected exit |
| `public.server_name` | `string` | `"AC Hub Server"` | Fallback display name before the first UDP session packet arrives |
| `public.site_title` | `string` | `"AC Hub"` | Browser document title suffix (`<Page> · <site_title>`) |
| `public.join_url` | `string` | `""` | Public one-click join URL displayed on the live banner |
| `realtime_interval_ms` | `int` | `100` | `REALTIMEPOS_INTERVAL` requested from `AssettoServer` in milliseconds |
| `cruises[]` | `array` | `[]` | Parallel 24/7 freeroam server showcase definitions (`id`, `enabled`, `nav_badge`, `nav_label`, `accent`, `track_id`, `join_url`, `info_url`, `max_players`, `cars`, `downloads`) |
| `cruise.main_info_url` | `string` | `""` | Main server `/INFO` URL (e.g., `http://127.0.0.1:8081/INFO`) used for global zero-player idle detection |
| `cruise.autopilot.enabled` | `bool` | `false` | Run background highway cruise physics simulation only when all servers have 0 players online |
| `cruise.autopilot.schedule` | `string` | `"tidal"` | Idle simulation pacing: `tidal` (C1-continuous midday/evening raised-cosine waves, `0%` off-peak) or `constant` |
| `cruise.autopilot.spline_path` | `string` | `""` | Path to a Kunos `fast_lane.ai` spline (falls back to a synthetic 30 km expressway loop if omitted) |
| `cruise.autopilot.car_count` | `int` | `24` | Number of simulated JDM cruise vehicles (`4..64`) |
| `cruise.autopilot.target_cpu_percent` | `int` | `25` | Peak target host CPU duty-cycle percentage (`5..60`) |

---

## Operations & Troubleshooting

1. **Dashboard shows `UDP Disconnected` or no live cars appear on the map**:
   - Confirm `EnableLegacyPluginInterface: true` is set in `/opt/ac-server/cfg/extra_cfg.yml`.
   - Confirm `UDP_PLUGIN_ADDRESS=127.0.0.1:12000` and `UDP_PLUGIN_LOCAL_PORT=11000` in `/opt/ac-server/cfg/server_cfg.ini` match `plugin.listen` and `plugin.send`.
   - Run `ss -ulnp | grep 12000` to ensure a legacy `ac_stracker` container is not still holding UDP port `12000`.
2. **Saving config, applying presets, or starting/stopping the server returns `HTTP 409 Conflict`**:
   - Expected safety guard while `server.managed: false` (Phase A observer mode). Switch `server.managed: true` in `/opt/ac-hub/config.yml` and restart `ac-hub` to enable full process and configuration control.
3. **Clients freeze for several minutes on initial join to Shutoko Revival Project (SRP) AI traffic servers**:
   - Loading a layout that ships a massive client-side `ai/fast_lane.ai` forces the client to compute spline curvature on startup. Use a client layout without an `ai/` directory (such as `shibaura_pa`) and place or symlink `ai/fast_lane.ai` only on the server side.
4. **Resetting a forgotten admin password**:
   - Run `/opt/ac-hub/achub --config /opt/ac-hub/config.yml passwd admin <NEW_STRONG_PASSWORD>` on the server at any time.
5. **Instant rollback to v1 stack**:
   - Stop AC Hub (`sudo systemctl stop ac-hub`) and start the legacy services (`sudo systemctl start ac-server-manager` and `sudo docker start ac_stracker`).

---

## Upstream Credits & Licensing

- **Original Code**: The `ac-hub/` platform, build scripts, configuration templates, and deployment manifests in this repository are licensed under the **MIT License** (see [`LICENSE`](./LICENSE) and [`THIRD_PARTY_NOTICES.md`](./THIRD_PARTY_NOTICES.md)).
- **Third-Party & Upstream Components**:
  - [compujuckel/AssettoServer](https://github.com/compujuckel/AssettoServer): Native ARM64 Assetto Corsa dedicated server and CSP AI traffic engine (downloaded on demand via `ac-server/download_assettoserver.sh`; no upstream binaries are distributed in this repo).
  - [JustaPenguin/assetto-server-manager](https://github.com/JustaPenguin/assetto-server-manager): Upstream v1 web manager cloned at build time by `ac-server-manager/build_arm64.sh`.
  - [gregsqueeb/S-P-Tracker](https://github.com/gregsqueeb/S-P-Tracker) (original author: NEYS) and `pygal` (Kozea): The legacy `ac-stracker/app/` directory contains Python 3.8 / ARM64 compatibility patches over upstream `sptracker` (`GPL-3.0-or-later`) and `pygal` (`LGPL-3.0-or-later`), executed strictly as an isolated container process and never linked with `ac-hub`.
