# Assetto Corsa ARM64 Full Server Stack

Native Linux ARM64 (`aarch64`) deployment stack for Assetto Corsa multiplayer, built and verified on Ubuntu 22.04 ARM64 (e.g., Oracle Cloud Always Free `VM.Standard.A1.Flex`):

| Directory | Component | Upstream | Port(s) |
| --- | --- | --- | --- |
| [`ac-server/`](./ac-server/) | Game server (`AssettoServer v0.0.55-pre49` ARM64) + sanitized configs & CSP track params | [compujuckel/AssettoServer](https://github.com/compujuckel/AssettoServer) | TCP/UDP `9600`, TCP `8081` |
| [`ac-server-manager/`](./ac-server-manager/) | Web control panel (`v1.7.9`) ARM64 Docker build script + systemd service | [JustaPenguin/assetto-server-manager](https://github.com/JustaPenguin/assetto-server-manager) | TCP `8772` (reverse-proxied) |
| [`ac-stracker/`](./ac-stracker/) | Laptime & telemetry leaderboard (`stracker`) patched for Python 3.8 + ARM64 Docker | [gregsqueeb/S-P-Tracker](https://github.com/gregsqueeb/S-P-Tracker) | TCP `23232` (HTTP), TCP `50042` (`ptracker`), UDP `12000`/`11000` |
| [`deploy/`](./deploy/) | System UDP buffer tuning (`sysctl`) and Nginx HTTPS reverse proxy template | — | — |

## Architecture & UDP Telemetry Chain

`AssettoServer` exposes the legacy Kunos UDP plugin interface (`EnableLegacyPluginInterface: true`), `assetto-server-manager` proxies that UDP stream to power Live Timing / Live Map, and forwards it to `ac-stracker` on localhost:

```text
AssettoServer (dynamic local UDP port)
        ↕  (proxied by Server Manager)
ac-server-manager (UDP 11000 -> 12000)
        ↕
ac-stracker (listens UDP 12000, sends UDP 11000)
```

## Quick Start (Ubuntu 22.04 ARM64)

### 1. Tune UDP Buffers
```bash
sudo cp deploy/sysctl-ac-udp.conf /etc/sysctl.d/99-ac-udp.conf
sudo sysctl -p /etc/sysctl.d/99-ac-udp.conf
```

### 2. Install AssettoServer (ARM64)
```bash
sudo mkdir -p /opt/ac-server
sudo cp -r ac-server/cfg /opt/ac-server/
bash ac-server/download_assettoserver.sh /opt/ac-server
```
Copy your own Assetto Corsa `content/` (tracks/cars) and `system/` directories from a licensed AC installation into `/opt/ac-server/`, then copy `server_cfg.ini.example` and `entry_list.ini.example` to `server_cfg.ini` / `entry_list.ini`.

### 3. Build & Install AC Server Manager (ARM64)
```bash
bash ac-server-manager/build_arm64.sh /opt/ac-server-manager
cp ac-server-manager/config.yml.example /opt/ac-server-manager/config.yml
# Edit session_key and server_manager_base_URL in /opt/ac-server-manager/config.yml
sudo cp ac-server-manager/ac-server-manager.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now ac-server-manager
```
In the Server Manager Web UI (`Server -> Options`), configure:
- `UDP Plugin Local Port`: `11000`
- `UDP Plugin Address`: `127.0.0.1:12000`
- `Admin Password`: strong password

Save options and start an event under `Races -> Quick Race` or `Custom Races`.

### 4. Start AC Stracker (Python 3.8 ARM64 Docker)
```bash
sudo mkdir -p /opt/ac-stracker/data
sudo cp -r ac-stracker/app ac-stracker/Dockerfile ac-stracker/docker-compose.yml /opt/ac-stracker/
sudo cp ac-stracker/stracker.ini.example /opt/ac-stracker/data/stracker.ini
# Edit admin_password and server_name in /opt/ac-stracker/data/stracker.ini
cd /opt/ac-stracker && sudo docker compose up -d --build
```

### 5. Firewall / Reverse Proxy
- **Required public game ports**: TCP `9600`, UDP `9600`, TCP `8081` (optional TCP `50042` if players use the in-game `ptracker` app).
- **Web panels & one-click invite redirect**: see [`deploy/nginx-ac.conf.example`](./deploy/nginx-ac.conf.example).

## Upstream Credits & Licenses
- [compujuckel/AssettoServer](https://github.com/compujuckel/AssettoServer)
- [JustaPenguin/assetto-server-manager](https://github.com/JustaPenguin/assetto-server-manager)
- [gregsqueeb/S-P-Tracker](https://github.com/gregsqueeb/S-P-Tracker) (original author: Neys)
