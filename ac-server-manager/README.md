# ac-server-manager (ARM64 Build & Service)

Reproducible Docker-based native ARM64 (`aarch64`) build script, sanitized config template, and systemd unit for [JustaPenguin/assetto-server-manager](https://github.com/JustaPenguin/assetto-server-manager) (`v1.7.9`).

## Why a Custom ARM64 Build Script Is Needed

Upstream only ships x86_64 binaries for `v1.7.9`, and naive ARM64 builds hit three issues that `build_arm64.sh` solves automatically:
1. `node-sass@4.14.1` lacks ARM64 prebuilt binaries and requires `python2` + `build-essential` in `node:14-bullseye`.
2. Installing `github.com/mjibson/esc@latest` pulls newer `golang.org/x/tools` requiring Go 1.26+; `build_arm64.sh` builds `esc@v0.2.0` pinned to `golang.org/x/tools@v0.1.12`.
3. Passes `-buildvcs=false` to avoid Git safe-directory errors inside Docker containers.

## Usage

```bash
# 1. Build ARM64 binary into /opt/ac-server-manager/server-manager
bash build_arm64.sh /opt/ac-server-manager

# 2. Configure
cp config.yml.example /opt/ac-server-manager/config.yml
# Generate a random session key: openssl rand -hex 24
# Update http.session_key and http.server_manager_base_URL

# 3. Install systemd service
sudo cp ac-server-manager.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now ac-server-manager
```

## Pairing with AssettoServer & AC Stracker

1. Set `steam.install_path: /opt/ac-server` and `steam.executable_path: AssettoServer` in `config.yml`.
2. Ensure `/opt/ac-server/results` exists (`mkdir -p /opt/ac-server/results`).
3. In the web UI under `Server -> Options`:
   - `UDP Plugin Local Port`: `11000`
   - `UDP Plugin Address`: `127.0.0.1:12000`
   - `Admin Password`: set a strong password
4. Save and launch a race (`Races -> Quick Race` or `Custom Races`) so Server Manager rewrites `server_cfg.ini` and starts the UDP proxy.
