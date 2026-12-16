<div align="center">
  <img src="./assets/banner.svg" alt="ac-server-arm64 banner" width="100%" />

  <p>
    <strong>简体中文</strong> | <a href="./README_EN.md">English</a>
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

## 项目简介

`ac-server-arm64` 是一套专为原生 Linux ARM64（`aarch64`，已在 Ubuntu 22.04 ARM64 / Oracle Cloud Ampere A1 `VM.Standard.A1.Flex` 生产环境验证）打造的神力科莎（Assetto Corsa）多人联机全栈服务端方案。

本仓库由底层游戏引擎部署套件与两代控制/遥测架构组成：

- **v2 统一单二进制平台（推荐主栈：`ac-hub/` + `ac-server/`）**：基于 Go 1.26 + React 19 + 纯 Go SQLite（`modernc.org/sqlite`，`CGO_ENABLED=0`）构建的 **AC Hub**，通过 `go:embed` 将前端 SPA 与后端编译为单一静态可执行文件，无需在服务器上安装 Node.js、Python 运行时或 Docker，即同时接管赛事控制面板、5Hz 实时遥测赛道地图、F1 TV 风格计时塔、圈速排行榜与多实例 24/7 常驻巡航服（如首都高 C1、秋名山）展示页。
- **v1 经典分体组件（兼容保留：`ac-server-manager/` + `ac-stracker/`）**：面向 ARM64 适配的 `assetto-server-manager v1.7.9` 编译脚本与 Python 3.8 补丁版 `ac-stracker` 容器方案。AC Hub 内置幂等数据库迁移工具 `import-stracker` 与两阶段（Phase A -> Phase B）平滑切换机制，支持从 v1 零停机升级至 v2。

---

## 核心特性

- **单静态二进制与超低资源占用**：`CGO_ENABLED=0` 纯静态编译，`go:embed all:dist` 内嵌全部前端资源与本地 `@fontsource` 字体（Inter Variable / JetBrains Mono，零外部 CDN 依赖），搭配 SQLite WAL 模式，专为 ARM64 云主机内存与算力配额优化。
- **5Hz 实时遥测地图与 F1 TV 计时塔**：原生解析 Kunos 小端序 UDP 插件协议（`internal/acudp`），后端 5Hz WebSocket（`WS /api/live/ws`）节流推送 + 前端 60fps Canvas 线性插值动画；支持 24 微扇区、前后车距（Interval / Gap）、名次升降指示；优先加载赛道自带 `map.png` + `data/map.ini`，缺失底图时自动按 `splinePos` 分 1000 桶采样有效圈轨迹生成高精矢量赛道轮廓。
- **高精度扇区估算与车手生涯档案**：基于相邻 `CAR_UPDATE` 样条线坐标线性插值计算 `S1` / `S2` / `S3` 分段成绩（全场最佳紫、个人最佳绿、偏慢黄）与组合理论最佳圈（Theoretical Best）；提供赛道/车型/周期（全部 / 30 天 / 7 天）排行榜、车手个人最佳（PB）汇总及基于 uPlot 的历史圈速进步曲线。
- **结构化赛事面板与穿透式分块上传**：可视化管理 `server_cfg.ini`、`entry_list.ini` 与 `extra_cfg.yml`（严格保留 `AssettoServer` 大小写规范与未知扩展键，写盘前自动备份）；内置基于本地 `content/` 资产目录的赛道布局、车型涂装、合法轮胎与天气选择器；支持 **32 MiB 分块 ZIP 上传**（`/api/admin/content/upload/*`），无需修改 Cloudflare 免费版 100 MB 单次请求限制即可在浏览器直传 GB 级大型赛道与车包。
- **24/7 多服常驻巡航专区与闲置潮汐仿真**：`cruises` 配置数组支持并行接入多个常驻跑山/街车服（如 `/shutoko` 首都高 C1 车流服、`/akina` 秋名山上下坡服及通用 `/cruise/:cruiseId`），实时轮询各实例 `/INFO` 在线人数、展示准入车型预览与模组下载提取码；可选开启零玩家闲置高速物理巡航仿真（`cruise.autopilot`，基于 `fast_lane.ai` 样条线与 IDM 跟车模型，默认采用昼夜自然起伏的 `tidal` 潮汐调度，任一真实玩家上线即刻归零释放全部算力）。
- **两阶段零停机演进与多通道捷报推送**：支持 `Phase A`（只读监听 UDP 遥测，不干预外部 `AssettoServer` 进程）与 `Phase B`（由 AC Hub 守护启停 `AssettoServer` 并输出实时 WebSocket 控制台日志 `WS /api/admin/logs`）；内置 Discord Webhook、OneBot v11（QQ 机器人）与通用 Webhook 推送（支持 `pb`、`record`、`session_end` 事件）。

---

## 系统架构

```mermaid
flowchart TB
    subgraph Clients["客户端与外部入口"]
        Player["AC 客户端 / Content Manager"]
        Browser["浏览器 Web SPA (React 19 + Canvas 60fps)"]
        Notify["Discord / OneBot v11 / Webhook"]
    end

    subgraph Proxy["边缘与主机网络层"]
        Nginx["Nginx TLS 反向代理 (HTTPS / 302 一键进服)"]
    end

    subgraph ACHub["AC Hub 单二进制服务 (Go 1.26, TCP 8780)"]
        Router["REST API + WebSocket 网关 (chi + go:embed SPA)"]
        LiveHub["实时遥测与扇区解算引擎 (internal/acudp + internal/live)"]
        AdminMgr["赛事配置 / 32MiB 分块上传 / 进程守护 (internal/admin)"]
        CruiseSvc["多服巡航状态轮询与潮汐仿真 (internal/cruise)"]
        SQLite[("SQLite WAL 数据库 (achub.db)")]
    end

    subgraph GameServers["AssettoServer 原生 ARM64 实例群"]
        MainAC["主比赛服 AssettoServer (TCP/UDP 9600, HTTP 8081)"]
        CruiseSRP["常驻巡航服 1: 首都高 SRP (HTTP 8082 /INFO)"]
        CruiseAkina["常驻巡航服 2: 秋名山 Akina (HTTP 8083 /INFO)"]
    end

    subgraph Legacy["历史数据平滑迁移"]
        StrackerDB[("旧版 Stracker 数据库 (stracker.db3)")]
    end

    Player -->|"联机握手与物理同步 (TCP/UDP 9600, HTTP 8081)"| MainAC
    Browser -->|"HTTPS / WSS"| Nginx
    Nginx -->|"反向代理 http://127.0.0.1:8780"| Router
    Nginx -->|"302 跳转 acstuff.club 进服链接"| Player

    Router <--> LiveHub
    Router <--> AdminMgr
    Router <--> CruiseSvc
    LiveHub --> SQLite
    AdminMgr --> SQLite
    LiveHub -->|"PB / 全场纪录 / 完赛通知"| Notify

    MainAC <-->|"Kunos UDP 插件协议 (127.0.0.1:12000 / 11000)"| LiveHub
    AdminMgr -->|"Phase B: 进程守护 + cfg 读写 + stdout 日志流"| MainAC
    CruiseSvc -->|"HTTP 轮询 /INFO"| MainAC
    CruiseSvc -->|"HTTP 轮询 /INFO"| CruiseSRP
    CruiseSvc -->|"HTTP 轮询 /INFO"| CruiseAkina
    StrackerDB -.->|"achub import-stracker 幂等导入"| SQLite
```

---

## 目录结构

```text
ac-server-arm64/
├── ac-hub/                          # [v2 核心] Go + React 统一遥测、排行榜与服务端管理平台
│   ├── cmd/
│   │   ├── achub/                   # 主程序入口（HTTP/WS 服务、passwd 与 import-stracker 子命令）
│   │   └── import-stracker/         # 独立 Stracker SQLite 历史数据迁移命令行工具
│   ├── internal/
│   │   ├── acudp/                   # Kunos 小端序 UDP 插件协议编解码与双向客户端
│   │   ├── admin/                   # Cookie 会话认证、cfg 读写校验、预设、32MiB 分块上传、进程守护
│   │   ├── api/                     # 公开 REST/WS 路由、车辆预览图/车标与赛道底图/轮廓接口
│   │   ├── config/                  # YAML 配置模型、默认值与多巡航服兼容归一逻辑
│   │   ├── cruise/                  # 多服 /INFO 在线状态轮询与 fast_lane.ai 闲置潮汐物理仿真
│   │   ├── live/                    # 实时状态机、splinePos 三扇区线性插值与 5Hz 广播中心
│   │   ├── notify/                  # Discord / OneBot v11 / 通用 Webhook 异步事件通知
│   │   ├── store/                   # 纯 Go SQLite (WAL) Schema 初始化与排行榜/生涯聚合查询
│   │   ├── strackerimport/          # Stracker 历史车手、会话与圈速幂等转换器
│   │   └── trackid/                 # 赛道与布局复合主键 (track|layout) 标准化工具
│   ├── web/                         # React 19 + TypeScript + Tailwind CSS 4 + uPlot 前端工程 (go:embed)
│   ├── deploy/ac-hub.service        # AC Hub 生产环境 systemd 守护单元文件
│   ├── docs/CONTRACT.md             # 前后端数据模型、UDP 报文与 REST/WS 接口规范契约
│   ├── build.ps1                    # Windows 一键构建前端并交叉编译 Linux ARM64 静态二进制脚本
│   └── config.example.yml           # AC Hub 完整配置文件模板
├── ac-server/                       # AssettoServer (linux-arm64) 下载安装脚本与清洗后配置模板
│   ├── cfg/
│   │   ├── data_track_params.ini    # 清理非法注释与重复键后的 CSP 赛道时区/光照参数表
│   │   ├── extra_cfg.yml            # AssettoServer 扩展配置（已开启 Legacy UDP 插件接口与 IP 脱敏）
│   │   ├── server_cfg.ini.example   # 服务端基础参数模板
│   │   └── entry_list.ini.example   # 参赛车辆列表模板
│   └── download_assettoserver.sh    # 自动拉取并部署 AssettoServer v0.0.55-pre49 ARM64 脚本
├── deploy/                          # 主机内核调优与反向代理模板
│   ├── nginx-ac.conf.example        # Nginx HTTPS 反代（支持 WebSocket 与一键进服 302 跳转）
│   └── sysctl-ac-udp.conf           # Linux 内核 UDP 收发缓冲区调优参数 (2 MB)
├── ac-server-manager/               # [v1 兼容] assetto-server-manager v1.7.9 ARM64 容器化编译脚本
└── ac-stracker/                     # [v1 兼容] Python 3.8 + ARM64 补丁版 Stracker 遥测容器套件
```

---

## 端口与服务矩阵

| 组件 | 默认监听地址 / 端口 | 协议 | 暴露范围 | 用途说明 |
| --- | --- | --- | --- | --- |
| `AssettoServer`（主服） | `0.0.0.0:9600` | TCP + UDP | 公网开放 | 游戏联机握手与车辆实时物理同步 |
| `AssettoServer`（主服 HTTP） | `0.0.0.0:8081` | TCP (HTTP) | 公网开放 | 服务器列表查询（`/INFO`）与 Content Manager 进服元数据 |
| `AC Hub`（Web 与 API） | `0.0.0.0:8780` | TCP (HTTP/WS) | 建议仅本机反代 | Web SPA、公开排行榜 API、5Hz 实时遥测 WS 与管理后台 |
| `AC Hub`（UDP 插件接收） | `127.0.0.1:12000` | UDP | 仅本机回环 | 接收 `AssettoServer` 推送的会话、位置、完圈与碰撞报文 |
| `AC Hub`（UDP 插件发送） | `127.0.0.1:11000` | UDP | 仅本机回环 | 向 `AssettoServer` 发送广播聊天、踢人、切场与重开指令 |
| 并行巡航服（可选多实例） | `127.0.0.1:8082` / `8083` 等 | TCP (HTTP) | 公网对应游戏端口 | 常驻地图服（如首都高 / 秋名山），供 AC Hub 轮询 `/INFO` |
| `ac-server-manager`（仅 v1） | `0.0.0.0:8772` | TCP (HTTP) | 仅本机反代 | v1 旧版管理面板（升级至 AC Hub Phase B 后停用） |
| `ac-stracker`（仅 v1） | `0.0.0.0:23232` / `50042` | TCP | 反代 / 可选公网 | v1 旧版圈速网页与 `ptracker` 端口（升级至 AC Hub 后停用） |

---

## 环境依赖与快速部署（Ubuntu 22.04+ ARM64）

### 环境准备

- **目标服务器**：Linux `aarch64`（Ubuntu 22.04 / 24.04 LTS），开放公网防火墙 `9600/tcp`、`9600/udp`、`8081/tcp` 及 HTTPS 反代端口。
- **构建机依赖**（可在本地 Windows / macOS / Linux 开发机交叉编译，目标服务器无需安装编译链）：
  - Go `>= 1.26`
  - Node.js `>= 20` 与 `npm`
- **正版游戏服务端资产**：需从本人合法拥有的 Assetto Corsa 客户端目录提取 `content/`（赛道与车辆）及 `system/` 目录上传至服务器 `/opt/ac-server/`。

### 1. 调优内核 UDP 缓冲区

防止高并发车辆实时位置报文（`CAR_UPDATE`）突发丢包：

```bash
sudo cp deploy/sysctl-ac-udp.conf /etc/sysctl.d/99-ac-udp.conf
sudo sysctl -p /etc/sysctl.d/99-ac-udp.conf
```

### 2. 安装 AssettoServer (ARM64)

```bash
sudo mkdir -p /opt/ac-server
sudo cp -r ac-server/cfg /opt/ac-server/
bash ac-server/download_assettoserver.sh /opt/ac-server

# 初始化服务端配置（随后上传正版 content/ 与 system/ 目录至 /opt/ac-server/）
sudo cp /opt/ac-server/cfg/server_cfg.ini.example /opt/ac-server/cfg/server_cfg.ini
sudo cp /opt/ac-server/cfg/entry_list.ini.example /opt/ac-server/cfg/entry_list.ini
```

确认 `/opt/ac-server/cfg/server_cfg.ini` 的 `[SERVER]` 段已指向本机 UDP 插件端口（且 `/opt/ac-server/cfg/extra_cfg.yml` 中保持 `EnableLegacyPluginInterface: true`）：

```ini
UDP_PLUGIN_LOCAL_PORT=11000
UDP_PLUGIN_ADDRESS=127.0.0.1:12000
```

### 3. 编译 AC Hub 单二进制包

- **在 Windows 开发机一键交叉编译（PowerShell 5.1+）**：

```powershell
cd ac-hub
.\build.ps1
```

构建完成后，Linux ARM64 静态可执行文件 `achub` 与 `import-stracker` 输出至仓库外上层目录 `..\antigravity_process\ac-hub\`。

- **在 Linux / macOS 手动构建**：

```bash
cd ac-hub/web && npm ci && npm run build && cd ..
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags "-s -w" -o achub ./cmd/achub
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags "-s -w" -o import-stracker ./cmd/import-stracker
```

### 4. 部署 AC Hub 与两阶段平滑切换

将编译产物 `achub` 上传至 `/opt/ac-hub/achub`，并准备配置文件：

```bash
sudo mkdir -p /opt/ac-hub/data
sudo cp ac-hub/config.example.yml /opt/ac-hub/config.yml
sudo chmod +x /opt/ac-hub/achub
sudo chown -R ubuntu:ubuntu /opt/ac-hub /opt/ac-server
```

#### 场景 A：全新部署或直接全面接管（Phase B）

1. 编辑 `/opt/ac-hub/config.yml`，设置 `server.managed: true`、`public.server_name` 及 `public.join_url`。
2. 初始化管理员密码（若跳过此步，首次启动时若 `admins` 表为空，程序也会自动创建 `admin` 账号并在 `journalctl` 日志打印随机初始密码）：

```bash
/opt/ac-hub/achub --config /opt/ac-hub/config.yml passwd admin <ADMIN_PASSWORD>
```

3. 安装并启动 `systemd` 服务：

```bash
sudo cp ac-hub/deploy/ac-hub.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now ac-hub
```

#### 场景 B：从旧版 v1（Server Manager + Stracker）零停机升级（Phase A -> Phase B）

1. **Phase A（并行观察接替 Stracker）**：
   - 停止旧 Stracker 容器以释放 UDP `12000` 端口：`sudo docker stop ac_stracker`，备份 `/opt/ac-stracker/data/stracker.db3`。
   - 幂等导入全部历史车手、会话与圈速记录（亦可使用独立工具 `import-stracker -db /opt/ac-hub/data/achub.db -src /opt/ac-stracker/data/stracker.db3`）：

```bash
/opt/ac-hub/achub --config /opt/ac-hub/config.yml import-stracker /opt/ac-stracker/data/stracker.db3
```

   - 保持 `/opt/ac-hub/config.yml` 中 `server.managed: false`，启动 `ac-hub` 服务核验实时遥测与历史榜单。
2. **Phase B（全面接管并下线旧 Server Manager）**：
   - 停用旧面板：`sudo systemctl disable --now ac-server-manager`。
   - 将 `/opt/ac-hub/config.yml` 中 `server.managed` 改为 `true`，执行 `sudo systemctl restart ac-hub`。

### 5. 配置 Nginx HTTPS 反向代理

参考 [`deploy/nginx-ac.conf.example`](./deploy/nginx-ac.conf.example)，将 Web 面板域名反向代理至 `http://127.0.0.1:8780`（务必保留 `Upgrade` / `Connection` WebSocket 请求头），并将一键进服域名（如 `https://race.<YOUR_DOMAIN>`）配置 `302` 重定向至：

```nginx
return 302 https://acstuff.club/s/q:race/online/join?ip=<YOUR_SERVER_IP>&httpPort=8081;
```

---

## 配置项参考（`ac-hub/config.yml`）

| 配置路径 | 类型 | 默认值 | 说明 |
| --- | --- | --- | --- |
| `listen` | `string` | `"0.0.0.0:8780"` | AC Hub HTTP / WebSocket 监听地址（生产环境建议置于反代后或绑定 `127.0.0.1:8780`） |
| `db` | `string` | `"/opt/ac-hub/data/achub.db"` | SQLite WAL 数据库文件路径（自动初始化表结构） |
| `ac_server_dir` | `string` | `"/opt/ac-server"` | `AssettoServer` 根目录（用于读写 `cfg/`、扫描 `content/cars` 与 `content/tracks`） |
| `plugin.listen` | `string` | `"127.0.0.1:12000"` | AC Hub 监听 Kunos UDP 插件遥测报文的地址（对应 `UDP_PLUGIN_ADDRESS`） |
| `plugin.send` | `string` | `"127.0.0.1:11000"` | AC Hub 发送控制指令的目标 UDP 地址（对应 `UDP_PLUGIN_LOCAL_PORT`） |
| `server.managed` | `bool` | `false` | `false` 为 Phase A 只读观察模式；`true` 为 Phase B 全面进程接管与配置写盘模式 |
| `server.autostart` | `bool` | `true` | `server.managed=true` 时，随 AC Hub 启动自动拉起 `AssettoServer` |
| `server.binary` | `string` | `"/opt/ac-server/AssettoServer"` | `AssettoServer` 可执行文件路径 |
| `server.restart_backoff` | `bool` | `true` | `AssettoServer` 异常退出时启用指数退避自动守护重启 |
| `public.server_name` | `string` | `"AC Hub Server"` | 未收到 UDP 会话报文前前端默认展示的服务器名称 |
| `public.site_title` | `string` | `"AC Hub"` | 浏览器标签页站点标题后缀（显示为 `<页面名> · <site_title>`） |
| `public.join_url` | `string` | `""` | 主比赛服一键进服跳转链接（如 `https://race.<YOUR_DOMAIN>`） |
| `realtime_interval_ms` | `int` | `100` | 向 `AssettoServer` 请求实时位置更新（`REALTIMEPOS_INTERVAL`）的毫秒间隔 |
| `cruises[]` | `array` | `[]` | 并行 24/7 常驻巡航服列表（支持 `id`、`enabled`、`nav_badge`、`nav_label`、`accent`、`track_id`、`join_url`、`info_url`、`max_players`、`cars`、`downloads`） |
| `cruise.main_info_url` | `string` | `""` | 主服 `/INFO` 地址（如 `http://127.0.0.1:8081/INFO`），用于判定全服是否处于零玩家空闲状态 |
| `cruise.autopilot.enabled` | `bool` | `false` | 是否在主服与所有巡航服均为 0 人在线时运行后台高速巡航物理仿真 |
| `cruise.autopilot.schedule` | `string` | `"tidal"` | 闲置仿真调度策略：`tidal`（午间/晚高峰余弦平滑潮汐起伏，静默时段 `0%`）或 `constant` |
| `cruise.autopilot.spline_path` | `string` | `""` | 采样道路样条线的 `fast_lane.ai` 路径（未配置时自动回退至 30 km 合成闭合高速环线） |
| `cruise.autopilot.car_count` | `int` | `24` | 虚拟巡航车队车辆数（有效范围 `4..64`） |
| `cruise.autopilot.target_cpu_percent` | `int` | `25` | 活跃峰值时段目标主机总 CPU 占空比上限百分比（有效范围 `5..60`） |

---

## 运维与故障排查

1. **面板显示 `UDP 未连接` 或实时地图无车辆轨迹**：
   - 检查 `/opt/ac-server/cfg/extra_cfg.yml` 是否已设置 `EnableLegacyPluginInterface: true`。
   - 检查 `/opt/ac-server/cfg/server_cfg.ini` 中 `UDP_PLUGIN_ADDRESS=127.0.0.1:12000` 与 `UDP_PLUGIN_LOCAL_PORT=11000` 是否与 `ac-hub/config.yml` 的 `plugin.listen` / `plugin.send` 一致。
   - 若曾运行过 v1 `ac_stracker` 容器，执行 `ss -ulnp | grep 12000` 确认旧容器已停止且未抢占 UDP `12000` 端口。
2. **后台保存配置、应用预设或启停服务器返回 `HTTP 409 Conflict`**：
   - 这是 `Phase A`（`server.managed: false`）的安全保护设计，防止在并行观察期意外改写正在由旧面板托管的配置。确认切换至 `Phase B` 后，将 `config.yml` 中 `server.managed` 设为 `true` 并重启 `ac-hub` 即可解锁。
3. **首都高（Shutoko Revival Project）AI 车流服玩家首次进服加载卡死数分钟**：
   - 客户端若加载带有超大 `ai/fast_lane.ai` 的布局，会在进服时耗费大量时间计算样条线曲率。推荐如 `config.example.yml` 所示，联机车流服采用客户端无 `ai/` 目录的 `shibaura_pa` 布局（仅在服务端赛道布局目录放置或软链 `ai/fast_lane.ai`）。
4. **管理员密码遗忘或需轮换**：
   - 随时在服务器执行 `/opt/ac-hub/achub --config /opt/ac-hub/config.yml passwd admin <NEW_STRONG_PASSWORD>` 即刻生效，无需清空数据库。
5. **应急回滚至 v1 旧架构**：
   - 若在迁移观察期需回退，只需执行 `sudo systemctl stop ac-hub`，随后恢复 `sudo systemctl start ac-server-manager` 与 `sudo docker start ac_stracker`。

---

## 上游致谢与许可证

- **原创代码许可**：本仓库中的原创核心平台 `ac-hub/` 以及构建脚本、配置模板与部署配置采用 **MIT License** 授权（详见 [`LICENSE`](./LICENSE) 与 [`THIRD_PARTY_NOTICES.md`](./THIRD_PARTY_NOTICES.md)）。
- **第三方与上游组件声明**：
  - [compujuckel/AssettoServer](https://github.com/compujuckel/AssettoServer)：提供高性能原生 Linux ARM64 神力科莎联机服务端与 CSP AI 车流扩展支持（通过 `ac-server/download_assettoserver.sh` 按需拉取官方发行包，本仓库不包含其二进制）。
  - [JustaPenguin/assetto-server-manager](https://github.com/JustaPenguin/assetto-server-manager)：v1 阶段管理面板上游项目（`ac-server-manager/build_arm64.sh` 在构建期临时克隆上游源码编译）。
  - [gregsqueeb/S-P-Tracker](https://github.com/gregsqueeb/S-P-Tracker)（原作者：NEYS）及 `pygal`（Kozea）：v1 兼容目录 `ac-stracker/app/` 中包含针对 Python 3.8 与 ARM64 兼容性修补的 `sptracker`（遵循上游 `GPL-3.0-or-later`）与 `pygal`（遵循上游 `LGPL-3.0-or-later`）代码，作为完全独立的容器进程运行，未与 `ac-hub` 进行任何代码级链接。
