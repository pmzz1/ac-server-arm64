# ac-server (AssettoServer ARM64)

Configuration templates and installer script for running [AssettoServer](https://github.com/compujuckel/AssettoServer) (`v0.0.55-pre49`) natively on Linux ARM64 alongside `assetto-server-manager` and `ac-stracker`.

## Key Configuration Notes

1. **`cfg/extra_cfg.yml`**:
   - `EnableLegacyPluginInterface: true` — required so `AssettoServer` exposes the Kunos UDP plugin protocol for `assetto-server-manager` (Live Timing / Map) and `ac-stracker` (laptime recording).
   - `IgnoreConfigurationErrors.MissingCarChecksums: true` — prevents server startup failure when selecting cars whose `data.acd` is not uploaded to `content/cars/`.
2. **`cfg/data_track_params.ini`**:
   - Sanitized copy of CSP track parameters with `#` comment lines and duplicate keys (`LATITUDE` in `[fln_long beach]`) cleaned so AssettoServer's strict INI parser loads cleanly.
3. **Game Assets (Excluded from Repo)**:
   - Copy `content/` and `system/` from your licensed Assetto Corsa installation into `/opt/ac-server/`.

## Installation

```bash
bash download_assettoserver.sh /opt/ac-server
cp cfg/server_cfg.ini.example /opt/ac-server/cfg/server_cfg.ini
cp cfg/entry_list.ini.example /opt/ac-server/cfg/entry_list.ini
cp cfg/extra_cfg.yml cfg/data_track_params.ini /opt/ac-server/cfg/
```
