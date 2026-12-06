# AC Hub

基于 Go + React + SQLite (`modernc.org/sqlite`) 打造的统一 Assetto Corsa 服务端控制面板、实时遥测地图与圈速排行榜，专为 ARM64（如 Oracle Ampere A1）设计，编译后仅单个静态二进制文件，常驻内存低，无需安装 Node/Python 运行时或 Docker。

## 架构概览

```text
+-------------------------------------------------------------------+
|                        AC Hub (单二进制)                           |
|                                                                   |
|  +-----------------+   UDP 12000/11000   +---------------------+  |
|  |  React SPA      | <---- WS 5Hz -----  | internal/acudp      |  |
|  |  (go:embed)     |                     | internal/live       |  |
|  +-----------------+                     +---------------------+  |
|          |                                          |             |
|       REST API                                SQLite WAL          |
|          v                                          v             |
|  +-----------------+   stdin/stdout    +-----------------------+  |
|  | internal/admin  | ----------------> | AssettoServer (引擎)  |  |
|  | 认证/配置/上传  |  (Phase B 接管)   | (保留原有二进制与插件)|  |
|  +-----------------+                   +-----------------------+  |
|          |                                                        |
|          v                                                        |
|  +-----------------+                                              |
|  | internal/notify | --> Discord Webhook / OneBot v11 (QQ)        |
|  +-----------------+                                              |
+-------------------------------------------------------------------+
```

## 核心特性

- **实时遥测与赛道地图**：5Hz WebSocket 推送 + 前端 60fps 客户端插值平滑动画；优先读取赛道自带 `map.png` + `map.ini`，无底图时自动采样有效圈轨迹生成高精赛道轮廓。
- **扇区估算与理论最佳圈**：结合 `splinePos` 线性插值估算 `S1`/`S2`/`S3`，支持全场最佳（紫）、个人最佳（绿）、偏慢（黄）着色及组合理论最佳圈计算。
- **车手档案与进步曲线**：支持按赛道/车型/时间周期检索圈速纪录、个人生涯详情页及 uPlot 圈速趋势图。
- **现代控制面板**：结构化编辑 `server_cfg.ini`、`entry_list.ini`、`extra_cfg.yml`（保留未知键）、预设切换、32MB 分块 Zip 上传（轻松绕过 Cloudflare 100MB 上传限制）、进程守护与实时 WebSocket 日志流。
- **平滑迁移**：内置 `achub import-stracker` / `import-stracker` 工具，幂等导入历史 Stracker SQLite 数据库。

## 构建（Windows 交叉编译 Linux ARM64）

```powershell
cd ac-hub
.\build.ps1
```

产物输出到上层目录 `..\antigravity_process\ac-hub\achub` 与 `import-stracker`。

## 部署与两阶段切换（Phase A -> Phase B）

### Phase A：并行观察模式（零停机接替 Stracker）

1. 在服务器上停止旧 `ac_stracker` 容器（释放 UDP `12000` 端口）并备份 `stracker.db3`。
2. 上传 `achub` 与 `config.yml`（保持 `server.managed: false`）到 `/opt/ac-hub/`。
3. 迁移历史圈速：
   ```bash
   /opt/ac-hub/achub --config /opt/ac-hub/config.yml import-stracker /opt/ac-stracker/data/stracker.db3
   ```
4. 安装并启动 systemd 服务：
   ```bash
   sudo cp deploy/ac-hub.service /etc/systemd/system/
   sudo systemctl daemon-reload
   sudo systemctl enable --now ac-hub
   ```
   首次启动若管理员表为空，会在日志中生成随机初始密码：`sudo journalctl -u ac-hub -n 50`。也可随时使用 `/opt/ac-hub/achub --config /opt/ac-hub/config.yml passwd admin <新密码>` 重置。

### Phase B：全面接管模式（替代旧 assetto-server-manager）

1. 停止并禁用旧 `ac-server-manager` 服务。
2. 编辑 `/opt/ac-hub/config.yml`，将 `server.managed` 改为 `true`。
3. 重启 `ac-hub`：`sudo systemctl restart ac-hub`。
4. 登录 AC Hub 管理面板，应用 `"当前配置"` 预设并启动 AssettoServer。
5. 将反向代理域名指向 `127.0.0.1:8780`。

### 回滚方案

1. 将 `config.yml` 中 `server.managed` 改回 `false` 或执行 `sudo systemctl stop ac-hub`。
2. 启动旧服务恢复原状：
   ```bash
   sudo systemctl start ac-server-manager
   sudo docker start ac_stracker
   ```
