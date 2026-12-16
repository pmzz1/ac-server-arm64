# Third-Party Notices & Component Licensing

Original code, architecture, build scripts, and deployment templates in this repository (including the entire `ac-hub/` Go + React platform, `ac-server/` configuration templates and installer scripts, `ac-server-manager/` ARM64 build script, and `deploy/` templates) are Copyright (c) 2026 pmzz1 and licensed under the **MIT License** (see [`LICENSE`](./LICENSE)).

This repository also interacts with or includes legacy compatibility adaptations of the following upstream open-source projects, each governed by its own respective license:

---

## 1. Legacy `ac-stracker/app/` Directory (Isolated Container Process)

The legacy v1 telemetry component under `ac-stracker/app/` contains Python 3.8 and Linux ARM64 compatibility patches over upstream **S-P-Tracker (`stracker` / `sptracker`)** and its bundled **`pygal`** plotting library. It runs exclusively as an isolated standalone Docker container (`ac-stracker/Dockerfile`) and is never linked into or bundled with `ac-hub`.

- **S-P-Tracker (`stracker` / `ptracker_lib` / `stracker_lib`)**
  - Upstream Author: NEYS (`Copyright 2015-2016 NEYS`) / Community mirror: <https://github.com/gregsqueeb/S-P-Tracker>
  - License: **GNU General Public License v3.0 or later (`GPL-3.0-or-later`)** (see headers in `ac-stracker/app/` and disclaimer in `ac-stracker/app/README.txt`)
- **pygal (`ac-stracker/app/externals/pygal/`)**
  - Upstream Author: Kozea (`Copyright 2012-2015 Kozea`)
  - License: **GNU Lesser General Public License v3.0 or later (`LGPL-3.0-or-later`)**
- **acplugins4python (`ac-stracker/app/externals/acplugins4python/`)**
  - Upstream Author: Minolin (<https://github.com/minolin/acplugins>)
  - Included as part of upstream `stracker` externals (`ac-stracker/app/externals/README.txt`)

---

## 2. External Upstream Components (Fetched On Demand, Not Distributed Here)

- **AssettoServer** (<https://github.com/compujuckel/AssettoServer>)
  - `ac-server/download_assettoserver.sh` downloads official `linux-arm64` release archives directly from GitHub Releases at deployment time. No `AssettoServer` binaries or licensed Kunos Simulazioni game assets are distributed in this repository.
- **Assetto Server Manager** (<https://github.com/JustaPenguin/assetto-server-manager>)
  - `ac-server-manager/build_arm64.sh` clones the upstream `v1.7.9` source repository into a temporary build directory inside Docker at build time to compile an ARM64 binary on the user's host.
