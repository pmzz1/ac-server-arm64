# AC Hub 技术契约 (CONTRACT.md)

所有后端与前端子代理必须严格遵守本契约。严禁修改契约之外的目录。

## 1. 模块与目录归属

- Go Module: `github.com/pmzz1/ac-server-arm64/ac-hub`
- 共享骨架（只读，勿改动）: `internal/config/config.go`, `web/embed.go`, `docs/CONTRACT.md`
- 归属划分：
  - **后端-实时**：`internal/acudp/`, `internal/live/`, `internal/store/`, `internal/api/`, `internal/notify/`, `cmd/achub/`
  - **后端-管理**：`internal/admin/`
  - **前端**：`web/`（不可删除 `web/embed.go` 与 `web/dist/index.html`）
  - **Stracker 导入**：`internal/strackerimport/`, `cmd/import-stracker/`

## 2. 安全与开源规范（强制）

- **严禁**在任何代码、测试、mock 数据、注释或文档中出现真实服务器 IP、域名、邮箱、真实 SteamID 或线上密码。
- 示例统一使用 `127.0.0.1`、`example.com`、`90000008000000001`、占位符。
- 前端字体（Inter Variable、JetBrains Mono）必须通过 `@fontsource` 本地打包，**严禁**任何 Google Fonts / CDN 外链。

## 3. 配置 (`config.yml`)

结构由 `internal/config/config.go` 定义：
- `listen`: `"0.0.0.0:8780"`
- `db`: `"/opt/ac-hub/data/achub.db"`
- `ac_server_dir`: `"/opt/ac-server"`
- `plugin.listen`: `"127.0.0.1:12000"`
- `plugin.send`: `"127.0.0.1:11000"`
- `server.managed`: `false`（Phase A 仅观察，不管理 AssettoServer 进程）
- `server.binary`: `"/opt/ac-server/AssettoServer"`
- `server.restart_backoff`: `true`
- `public.server_name`, `public.join_url`
- `realtime_interval_ms`: `100`

## 4. SQLite Schema (`internal/store` 初始化，启用 WAL 与 foreign_keys)

```sql
PRAGMA journal_mode=WAL;
PRAGMA synchronous=NORMAL;
PRAGMA busy_timeout=5000;

CREATE TABLE IF NOT EXISTS drivers (
  guid TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  first_seen INTEGER NOT NULL, -- unix seconds
  last_seen INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS cars (
  model TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  brand TEXT NOT NULL DEFAULT '',
  skins_json TEXT NOT NULL DEFAULT '[]'
);

-- id 格式: 如果有 layout 为 "track|layout"，无 layout 为 "track"
CREATE TABLE IF NOT EXISTS tracks (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  length_m INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS sessions (
  id TEXT PRIMARY KEY, -- uuid 或 deterministic stracker:<session_id>
  track_id TEXT NOT NULL,
  type INTEGER NOT NULL, -- 1=Practice, 2=Qualify, 3=Race, 4=Drag, 5=Drift
  name TEXT NOT NULL,
  started_at INTEGER NOT NULL,
  ended_at INTEGER,
  duration_min INTEGER NOT NULL DEFAULT 0,
  laps INTEGER NOT NULL DEFAULT 0,
  weather TEXT NOT NULL DEFAULT '',
  results_file TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS laps (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  session_id TEXT NOT NULL,
  driver_guid TEXT NOT NULL,
  car_model TEXT NOT NULL,
  track_id TEXT NOT NULL,
  lap_ms INTEGER NOT NULL,
  s1_ms INTEGER,
  s2_ms INTEGER,
  s3_ms INTEGER,
  sectors_estimated INTEGER NOT NULL DEFAULT 0, -- 0=官方/Stracker, 1=spline估算
  cuts INTEGER NOT NULL DEFAULT 0,
  valid INTEGER NOT NULL DEFAULT 1, -- 1=valid, 0=invalid
  grip REAL NOT NULL DEFAULT 1.0,
  max_speed_kmh REAL NOT NULL DEFAULT 0,
  recorded_at INTEGER NOT NULL, -- unix seconds
  source TEXT NOT NULL DEFAULT 'live', -- 'live' | 'stracker'
  invalidated_by_admin INTEGER NOT NULL DEFAULT 0,
  external_key TEXT -- 可选唯一键用于幂等导入，如 "stracker:<lap_id>"
);
CREATE INDEX IF NOT EXISTS idx_laps_board ON laps(track_id, car_model, valid, invalidated_by_admin, lap_ms);
CREATE INDEX IF NOT EXISTS idx_laps_driver ON laps(driver_guid, recorded_at DESC);
CREATE INDEX IF NOT EXISTS idx_laps_session ON laps(session_id);
CREATE UNIQUE INDEX IF NOT EXISTS idx_laps_ext ON laps(external_key) WHERE external_key IS NOT NULL;

CREATE TABLE IF NOT EXISTS track_outline (
  track_id TEXT PRIMARY KEY,
  points_json TEXT NOT NULL, -- [{"x":0.0,"z":0.0,"s":0.0}, ...]
  updated_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS presets (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL UNIQUE,
  json TEXT NOT NULL,
  updated_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS admins (
  username TEXT PRIMARY KEY,
  pass_hash TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS notifiers (
  id TEXT PRIMARY KEY,
  kind TEXT NOT NULL, -- 'discord' | 'onebot' | 'webhook'
  url TEXT NOT NULL,
  token TEXT NOT NULL DEFAULT '',
  target TEXT NOT NULL DEFAULT '',
  events_json TEXT NOT NULL DEFAULT '["pb","record","session_end"]',
  enabled INTEGER NOT NULL DEFAULT 1
);

CREATE TABLE IF NOT EXISTS settings (
  key TEXT PRIMARY KEY,
  value_json TEXT NOT NULL
);
```

## 5. Kunos UDP 插件协议 (`internal/acudp`)

小端序；`string`(ASCII) = `u8 length` + N bytes ASCII；`wstring`(UTF-32LE) = `u8 rune_count` + `4*N` bytes UTF-32LE（无 BOM）。

- 服务器 -> 插件：
  - `50` NEW_SESSION / `59` SESSION_INFO: `version u8, sessIndex u8, currentSessionIndex u8, sessionCount u8, serverName wstring, track string, trackConfig string, name string, type u8, time u16, laps u16, waitTime u16, ambientTemp u8, roadTemp u8, weatherGraphics string, elapsedMs i32`
  - `51` NEW_CONNECTION / `52` CONNECTION_CLOSED: `driverName wstring, driverGuid wstring, carId u8, carModel string, carSkin string`
  - `53` CAR_UPDATE: `carId u8, pos [3]f32 (x,y,z), vel [3]f32, gear u8, rpm u16, splinePos f32`
  - `54` CAR_INFO: `carId u8, isConnected u8, carModel wstring, carSkin wstring, driverName wstring, driverTeam wstring, driverGuid wstring`
  - `55` END_SESSION: `filename wstring`
  - `56` VERSION: `version u8`
  - `57` CHAT: `carId u8, msg wstring`
  - `58` CLIENT_LOADED: `carId u8`
  - `60` ERROR: `msg wstring`
  - `73` LAP_COMPLETED: `carId u8, lapTime u32, cuts u8, carsCount u8`, 接 `carsCount` 项 `{carId u8, time u32, laps u16, completed u8}`, 最后 `grip f32`
  - `130` CLIENT_EVENT: `eventType u8` (10=撞车, 11=撞环境); 若 10 则 `carId u8, otherCarId u8`, 若 11 则 `carId u8`; 之后 `impactSpeed f32, worldPos [3]f32, relPos [3]f32`
- 插件 -> 服务器：
  - `200` REALTIMEPOS_INTERVAL: `intervalMs u16`
  - `201` GET_CAR_INFO: `carId u8`
  - `202` SEND_CHAT: `carId u8, msg wstring`
  - `203` BROADCAST_CHAT: `msg wstring`
  - `204` GET_SESSION_INFO: `sessionIndex i16` (`-1` 表示当前)
  - `206` KICK_USER: `carId u8`
  - `207` NEXT_SESSION: 无载荷
  - `208` RESTART_SESSION: 无载荷
  - `209` ADMIN_COMMAND: `command wstring`

## 6. 跨包 Go 接口（`admin` 与 `achub` 集成签名）

- `admin.New(cfg *config.Config, db *sql.DB, sender config.PluginSender, testNotifier config.TestNotifier, logger *slog.Logger) (*admin.Manager, error)`
- `(m *admin.Manager) Routes(r chi.Router)`：挂载 `/api/auth/*` 与 `/api/admin/*`（包含 `GET /api/admin/logs` WS 与所有管理端点）。
- `admin.RunPasswd(cfg *config.Config, args []string) error`：处理 `achub passwd <username> <password>` 子命令。
- `strackerimport.Run(hubDBPath string, strackerDBPath string) (strackerimport.Stats, error)`：供 `cmd/import-stracker` 与 `achub import-stracker <path>` 调用。

## 7. REST & WebSocket API 契约（全部 camelCase JSON）

### 7.1 公开接口 (`/api/...`)

- `GET /api/server/info`:
  ```json
  {
    "serverName": "string",
    "siteTitle": "AC Hub",
    "trackId": "spa",
    "trackName": "Spa-Francorchamps",
    "sessionType": 1,
    "sessionName": "Practice",
    "connectedDrivers": 2,
    "maxClients": 18,
    "joinUrl": "https://...",
    "managed": false,
    "udpConnected": true
  }
  ```
- `GET /api/live/state`:
  返回完整实时快照 `LiveSnapshot`：
  ```json
  {
    "session": {
      "id": "string",
      "serverName": "string",
      "trackId": "spa",
      "trackName": "Spa-Francorchamps",
      "name": "Practice",
      "type": 1,
      "timeSec": 3600,
      "laps": 0,
      "elapsedMs": 120000,
      "ambientTemp": 22,
      "roadTemp": 28,
      "weather": "clear",
      "grip": 0.98
    },
    "cars": [
      {
        "carId": 0,
        "connected": true,
        "driverName": "Player",
        "driverGuid": "9000000...",
        "carModel": "ks_ferrari_f2004",
        "carName": "Ferrari F2004",
        "carSkin": "00_default",
        "pos": {"x": 0, "y": 0, "z": 0},
        "vel": {"x": 0, "y": 0, "z": 0},
        "speedKmh": 284.5,
        "gear": 6,
        "rpm": 17200,
        "splinePos": 0.412,
        "lapsCompleted": 3,
        "bestLapMs": 118420,
        "lastLapMs": 119100,
        "lastS1Ms": 32100,
        "lastS2Ms": 48900,
        "lastS3Ms": 38100,
        "bestS1Ms": 31900,
        "bestS2Ms": 48700,
        "bestS3Ms": 37820,
        "gapMs": 0,
        "intervalMs": 0,
        "position": 1,
        "positionChange": 0,
        "currentSector": 2,
        "curS1Ms": 32050,
        "curS2Ms": 0,
        "lastLapCuts": 0,
        "miniSectors": [3, 2, 1, 2, 3, 2, 1, 2, 3, 1, 2, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0]
      }
    ],
    "bestSectors": {"s1Ms": 31900, "s2Ms": 48700, "s3Ms": 37820},
    "chat": [{"time": 1733500000, "driverName": "Player", "message": "hello"}],
    "events": [{"time": 1733500000, "type": "lap|connect|disconnect|collision", "text": "..."}]
  }
  ```
- `WS /api/live/ws`:
  消息统一外层 `{ "type": "...", "data": ... }`：
  - `snapshot`: `LiveSnapshot`（连上立即下发）
  - `cars`: `{"t": 1733500000123, "cars": [...]}`（后端节流 5Hz，可包含精简车辆位置+遥测或完整 LiveCar 列表）
  - `lap`: 完圈事件（含 lapMs, s1Ms, s2Ms, s3Ms, valid, driverName, driverGuid, carModel, isPb, isRecord）
  - `session`: 会话切换
  - `connect` / `disconnect` / `chat` / `event`
- `GET /api/tracks`: `[{"id":"spa","name":"Spa-Francorchamps","lengthM":7004,"lapCount":12}]`
- `GET /api/cars`: `[{"model":"ks_ferrari_f2004","name":"Ferrari F2004","brand":"Ferrari","lapCount":12}]`
- `GET /api/tracks/{id}/map`:
  ```json
  {
    "trackId": "spa",
    "mode": "image", // "image" | "outline" | "none"
    "imageUrl": "/api/tracks/spa/map.png", // mode=="image" 时有效
    "mapIni": {"width": 1000, "height": 1000, "xOffset": 600, "zOffset": 500, "scaleFactor": 1.5, "margin": 20},
    "outline": [{"x": 0, "z": 0, "s": 0.0}]
  }
  ```
  - 同时提供 `GET /api/tracks/{id}/map.png`（当本地存在时直接返回 PNG 图片）。注意 `{id}` 若包含 `|` 需用 URL 编码 `%7C` 或查询参数兼容（chi 路由支持 `{id}` 传 `track|layout` 或 `track%7Clayout`）。
- `GET /api/leaderboard?track=&car=&period=all|30d|7d&validOnly=1&limit=100`:
  ```json
  {
    "trackId": "spa",
    "carModel": "ks_ferrari_f2004",
    "theoreticalBest": {"lapMs": 118420, "s1Ms": 31900, "s2Ms": 48700, "s3Ms": 37820},
    "entries": [
      {
        "rank": 1,
        "lapId": 12,
        "driverGuid": "9000000...",
        "driverName": "Player",
        "carModel": "ks_ferrari_f2004",
        "carName": "Ferrari F2004",
        "trackId": "spa",
        "lapMs": 118890,
        "gapMs": 0,
        "s1Ms": 32010,
        "s2Ms": 48700,
        "s3Ms": 38180,
        "sectorsEstimated": true,
        "cuts": 0,
        "valid": true,
        "grip": 0.99,
        "maxSpeedKmh": 328.4,
        "recordedAt": 1733500000,
        "source": "live",
        "invalidatedByAdmin": false
      }
    ]
  }
  ```
  *(注意：当 `validOnly=0` 时也允许在榜中或返回无效圈标记；未指定 `track` 或 `car` 时按查询条件筛选，如某赛道所有车型或默认第一条有数据的组合。)*
- `GET /api/records`: 按 `(trackId, carModel)` 返回每组最快有效圈列表：
  `[{"trackId":"spa","trackName":"Spa","carModel":"ks_ferrari_f2004","carName":"Ferrari F2004","driverGuid":"...","driverName":"Player","lapMs":118890,"recordedAt":1733500000,"totalLaps":5}]`
- `GET /api/drivers`: `[{"guid":"...","name":"Player","totalLaps":10,"validLaps":8,"bestTrack":"spa","lastSeen":1733500000}]`
- `GET /api/drivers/{guid}`:
  ```json
  {
    "driver": {"guid":"...","name":"Player","firstSeen":1733400000,"lastSeen":1733500000,"totalLaps":10,"validLaps":8},
    "pbs": [ /* LeaderboardEntry 列表 */ ],
    "recentLaps": [ /* LeaderboardEntry 列表 */ ],
    "progression": [{"recordedAt":1733400000,"lapMs":140873,"valid":true,"trackId":"spa","carModel":"ks_ferrari_f2004"}]
  }
  ```
- `GET /api/sessions?limit=50`:
  `[{"id":"...","trackId":"spa","trackName":"Spa","type":1,"name":"Practice","startedAt":1733500000,"endedAt":1733503600,"lapCount":5,"driverCount":2}]`
- `GET /api/sessions/{id}`:
  `{"session": {...}, "classification": [{"rank":1,"driverGuid":"...","driverName":"Player","carModel":"...","carName":"...","bestLapMs":118890,"totalLaps":5,"validLaps":4,"cuts":2,"gapMs":0}], "laps": [/* 所有圈 */]}`

### 7.2 管理接口 (`/api/auth/*`, `/api/admin/*`)

认证使用 `HttpOnly; SameSite=Strict; Path=/` Cookie (`achub_session`)；除 `/api/auth/login` 与 WebSocket 握手外，所有 `POST/PUT/DELETE` 管理请求须校验 `X-Requested-With: XMLHttpRequest`（或非空值）。未登录返回 `401`。

- `POST /api/auth/login`: `{username, password}` -> `{username}`
- `POST /api/auth/logout`: `{ok:true}`
- `GET /api/auth/me`: `{authenticated: true, username: "admin"}` (未登录也返回 401 或 `{authenticated:false}`，契约统一：`GET /api/auth/me` 未登录返回 `401`)
- `GET /api/admin/config` & `PUT /api/admin/config`: 结构化 `ServerFullConfig`：
  ```json
  {
    "server": {
      "name": "Server Name",
      "password": "",
      "adminPassword": "",
      "maxClients": 18,
      "udpPort": 9600,
      "tcpPort": 9600,
      "httpPort": 8081,
      "track": "spa",
      "configTrack": "",
      "cars": ["ks_ferrari_f2004"],
      "sunAngle": 48,
      "timeOfDayMult": 0,
      "legalTyres": "M;S",
      "fuelRate": 100,
      "damageMultiplier": 0,
      "tyreWearRate": 100,
      "allowedTyresOut": 3,
      "absAllowed": 1,
      "tcAllowed": 1,
      "stabilityAllowed": 0,
      "autoclutchAllowed": 0,
      "tyreBlanketsAllowed": 1,
      "forceVirtualMirror": 1,
      "pickupModeEnabled": 1,
      "lockedEntryList": 0,
      "loopMode": 1,
      "welcomeMessage": "motd.txt",
      "raceOverTime": 180,
      "resultScreenTime": 90,
      "startRule": 2
    },
    "sessions": {
      "practice": {"enabled": true, "name": "Practice", "time": 60, "laps": 0, "isOpen": 1, "waitTime": 0},
      "qualify": {"enabled": false, "name": "Qualify", "time": 15, "laps": 0, "isOpen": 1, "waitTime": 0},
      "race": {"enabled": false, "name": "Race", "time": 0, "laps": 10, "isOpen": 1, "waitTime": 60}
    },
    "weather": [{"graphics": "3_clear", "baseTemperatureAmbient": 22, "baseTemperatureRoad": 28, "variationAmbient": 1, "variationRoad": 1, "windBaseSpeedMin": 0, "windBaseSpeedMax": 5, "windBaseDirection": 0, "windVariationDirection": 15}],
    "dynamicTrack": {"sessionStart": 96, "randomness": 2, "sessionTransfer": 90, "lapGain": 10},
    "entryList": [{"carId": 0, "model": "ks_ferrari_f2004", "skin": "", "driverName": "", "team": "", "guid": "", "ballast": 0, "restrictor": 0, "spectatorMode": 0, "fixedSetup": ""}],
    "extraCfg": {
      "minimumCspVersion": 2651,
      "useSteamAuth": true,
      "enableWeatherFx": true,
      "enableRealTime": false,
      "enableAi": false,
      "enableCarReset": false,
      "enableGlobalDrs": true,
      "enableUnlimitedP2p": true,
      "forceLights": false,
      "serverDescription": ""
    }
  }
  ```
- Presets:
  - `GET /api/admin/presets`: `[{"id":"...","name":"...","updatedAt":1733500000}]`
  - `POST /api/admin/presets`: `{"name":"...","config": ServerFullConfig}`
  - `PUT /api/admin/presets/{id}`: `{"name":"...","config": ServerFullConfig}`
  - `DELETE /api/admin/presets/{id}`
  - `POST /api/admin/presets/{id}/apply`: 应用配置并重写 `cfg/`；当 `managed=false` 返回 `409` `{"error":"Phase A 只读观察模式下不允许重写并重启受控服务"}`。
- 进程控制：
  - `GET /api/admin/server/status`: `{"managed":false,"running":false,"pid":0,"uptimeSec":0,"restarts":0,"lastError":""}`
  - `POST /api/admin/server/start|stop|restart`: `managed=false` 返回 `409`。
  - `WS /api/admin/logs`: 需要认证，连接后发送最近缓冲日志行，之后实时流式推送 `{"line":"..."}`。
- 实时插件控制（Phase A 与 Phase B 均可用）：
  - `POST /api/admin/session/next`
  - `POST /api/admin/session/restart`
  - `POST /api/admin/chat`: `{"carId": null, "message": "..."}` (`carId` 为 null/负数时广播)
  - `POST /api/admin/kick`: `{"carId": 0}`
- 内容管理与分块上传（每块 <=32MB）：
  - `GET /api/admin/content`: `{"cars":[{"model":"...","name":"...","brand":"...","skins":["..."],"hasDataAcd":true}],"tracks":[{"id":"...","track":"...","layout":"...","name":"...","lengthM":7004,"hasMap":false,"ready":true}]}`
  - `POST /api/admin/content/upload/init`: `{"filename":"...","size":123456,"kind":"auto|car|track"}` -> `{"uploadId":"...","chunkSize":33554432}`
  - `POST /api/admin/content/upload/chunk?uploadId=...&index=0`: Raw body 或 multipart `chunk` 字段 -> `{"receivedBytes":...}`
  - `POST /api/admin/content/upload/complete`: `{"uploadId":"..."}` -> `{"kind":"car|track","installed":["..."]}`
  - `DELETE /api/admin/content/{kind}/{id}` (`kind`: `car` | `track`)
- 推送通知：
  - `GET /api/admin/notifiers`: `[{"id":"...","kind":"discord|onebot|webhook","url":"...","token":"...","target":"...","events":["pb","record","session_end"],"enabled":true}]`
  - `POST /api/admin/notifiers`
  - `PUT /api/admin/notifiers/{id}`
  - `DELETE /api/admin/notifiers/{id}`
  - `POST /api/admin/notifiers/{id}/test`
- 圈速管理与系统设置：
  - `POST /api/admin/laps/{id}/invalidate`: `{"invalidated": true}`
  - `GET|PUT /api/admin/settings`

## 8. 扇区估算与赛道轮廓规则

- 若 `settings` 中存在 `sectors:<trackId>` JSON `[s1End, s2End]`（例如 `[0.3333, 0.6667]`），使用该分界；否则默认 `[1/3, 2/3]`。
- 相邻两次 `CAR_UPDATE` `(sPrev, tPrev)` -> `(sCurr, tCurr)`：
  - `sPrev > 0.9 && sCurr < 0.1` 视为过终点线，线性插值出 `lapStartNs`；
  - 正常前进 `sPrev < split1 && sCurr >= split1` 插值出 `tS1`；
  - `sPrev < split2 && sCurr >= split2` 插值出 `tS2`；
  - 收到 `LAP_COMPLETED(lapTime)` 时，以官方 `lapTime` 为准：保留 `S1 = tS1 - lapStart`，`S2 = tS2 - tS1`，`S3 = lapTime - S1 - S2`；若缺失过线或任一扇区 `<= 0`，扇区全部置为 `nil`，`sectorsEstimated = false`；否则 `sectorsEstimated = true`。
  - `valid = (cuts == 0)`。
- `track_outline`: 若无 `content/tracks/<track>/<layout>/map.png` + `data/map.ini`（无 layout 时 `content/tracks/<track>/map.png`），则采集有效圈轨迹点，按 `splinePos` 分 `1000` 个桶求 `(x, z)` 均值并写入 `track_outline`。

## 9. 前端视觉与页面规范 (`web/`)

- 深色赛车遥测风：
  - 背景 `#0a0a0b`、Surface `#131316`、Border `#26262b`、Accent `#e10600`
  - 扇区颜色：全场最佳 `#a855f7`（紫）、个人最佳 `#22c55e`（绿）、普通/偏慢 `#eab308`（黄）
  - 字体：`@fontsource-variable/inter`（界面）+ `@fontsource/jetbrains-mono`（`tabular-nums` 等宽计时数字）
- 页面结构（简体中文 UI，保留 `S1`/`S2`/`S3`、`PB`、`Gap` 术语）：
  - `/` 实时赛道地图（Canvas 客户端线性插值动画）+ 实时计时塔 + 会话横幅 + 加入服务器按钮
  - `/leaderboard` 圈速榜（赛道/车型/时间段/有效圈筛选、理论最佳圈卡片）
  - `/drivers` 车手列表与 `/drivers/:guid` 车手详情（uPlot 进步曲线、各组合 PB、最近圈）
  - `/sessions/:id` 会话详情与分级成绩单
  - `/admin/*` 登录页 + 管理面板（概览/服务器控制与实时日志/赛事配置/Entry List/内容分块上传/推送通知/设置）
- 移动端 375px 宽度自适应（导航折叠/抽屉、表格横向平滑滚动或卡片化）。
- 支持 `VITE_MOCK=1` 模式，返回符合契约的高质量假数据便于本地预览与测试。
