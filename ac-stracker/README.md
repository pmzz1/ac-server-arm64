# ac-stracker (Python 3.8 + ARM64 Docker)

Dockerized ARM64-compatible build of [AC Stracker](https://github.com/gregsqueeb/S-P-Tracker) (original author: Neys), patched to run cleanly on `python:3.8-slim` alongside `AssettoServer` + `assetto-server-manager`.

## Python 3.8 & Linux ARM64 Patches Included in `app/`

Upstream `S-P-Tracker` originally targeted Python 3.3–3.7 and distributed 32-bit x86 binaries. The following compatibility fixes have been applied in `app/`:

1. **`async` reserved keyword** (`ptracker_lib/async_worker.py`, `ptracker_lib/database.py`): renamed parameter `async` -> `is_async`.
2. **Optional PostgreSQL dependency** (`stracker.py`): guarded `PostgresqlBackend` import with `try/except` so SQLite3 deployments do not require `psycopg2`.
3. **Removed `time.clock()`** (`ptracker_lib/DBGuidMapper.py`, `ptracker_lib/profiler.py`): replaced with `time.perf_counter()` (prevents player registration / lap recording crash on Python 3.8).
4. **Removed `cgi.escape()`** (`stracker_lib/http_server.py`): replaced with `html.escape()`.
5. **Deprecated stdlib calls** (`ptracker_lib/lap_collector.py`, `ptracker_lib/sound.py`): `collections.Iterable` -> `collections.abc.Iterable`, `.isAlive()` -> `.is_alive()`.
6. **Removed Windows-only binaries**: stripped `ptracker_lib/stdlib/`, `stdlib64/`, `_imagingft.pyd`, and `.psd` source assets.

## Deployment

```bash
sudo mkdir -p /opt/ac-stracker/data
sudo cp -r app Dockerfile docker-compose.yml /opt/ac-stracker/
sudo cp stracker.ini.example /opt/ac-stracker/data/stracker.ini
# Edit admin_password, server_name, and WELCOME_MSG in /opt/ac-stracker/data/stracker.ini
cd /opt/ac-stracker
sudo docker compose up -d --build
```

Default ports (`network_mode: host`):
- Web UI: `http://127.0.0.1:23232` (reverse-proxy via Nginx)
- UDP Plugin: `rcvPort = 12000`, `sendPort = 11000` (matches `ac-server-manager` UDP proxy)
- In-game `ptracker` TCP port: `50042` (optional)
