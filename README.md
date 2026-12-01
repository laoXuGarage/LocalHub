# LocalHub

本地优先的 NAS 书签与服务面板。P0–P7 已完成，当前版本 **v0.7.1**，达到个人日常使用状态。

- 后端：Go 1.23 + 纯 Go SQLite（modernc.org/sqlite，无 CGO）
- 前端：React 18 + TypeScript + Vite，构建产物 embed 进 Go 二进制
- 镜像：`gcr.io/distroless/static-debian12`，单二进制双角色（init / app），无 Shell、无包管理器
- 权限：单管理员 + 访客只读；不提供注册、多管理员或 2FA

## 功能

- 书签 CRUD、分组、网格布局、编辑模式、Spotlight 搜索、导入导出与本地图标
- 网络模式 AUTO / LAN / WAN；路由器、旁路由、NAS 三种 HTTP 探测目标；在服务面板打开完整网络详情
- Docker 只读发现：单容器内直接读取只读挂载的 Docker Socket，展示状态、容器与书签关联，不提供容器管理
- 备份与恢复：本地计划、保留数量、手动备份、归档校验、选择性恢复、失败回滚、WebDAV 异地备份
- 统一系统设置：外观、网络、Docker、备份、账户、系统状态六个页签；顶部常驻健康摘要与系统提醒
- 通知：成功/失败 Toast 显示可读原因；离线、超时、服务不可达、鉴权失效分别说明

## 快速开始

```bash
cp .env.example .env
# 编辑 .env：至少改 LOCALHUB_DATA_DIR 为你自己的宿主机目录
# 默认管理员账号 admin / admin，可直接登录
docker compose up -d --build
curl -s http://127.0.0.1:11050/health | python3 -m json.tool
```

期望：`"status": "ok"`、`database.status == "ok"`、`data.writable == true`、`process.uid == 1000`、`process.is_root == false`。

默认账号和密码均为 `admin`；首次登录后建议在系统设置 → 账户修改密码（口令不限长度，最长 72 字节）。

## 配置

| 环境变量 | 默认 | 说明 |
|---|---|---|
| `PUID` / `PGID` | 1000 / 1000 | 业务进程 UID/GID；入口会把 `/data` 属主修正为该值 |
| `ALLOW_ROOT` | 0 | 仅排障用；设为 1 才允许 PUID=0，并会在日志与 `/health` 标注 |
| `TZ` | Asia/Shanghai | 时区 |
| `LOCALHUB_DATA_DIR` | `/data` | **容器内**数据根，固定约定，不要改 |
| `LOCALHUB_DATA_ALLOWED_ROOT` | 同 `LOCALHUB_DATA_DIR` | 允许访问的根，用于拒绝符号链接逃逸 |
| `LOCALHUB_DB_PATH` | `/data/localhub.db` | 必须位于数据根之内 |
| `LOCALHUB_HTTP_ADDR` / `LOCALHUB_HTTP_PORT` | 0.0.0.0 / 11050 | 监听地址与端口 |
| `LOCALHUB_LOG_LEVEL` | info | debug / info / warn / error |
| `LOCALHUB_ADMIN_USERNAME` / `LOCALHUB_ADMIN_PASSWORD` | admin / admin | 仅管理员表为空时初始化；默认固定 admin/admin；自定义口令不限长度，最长 72 字节 |
| `LOCALHUB_SESSION_TTL` | 2160h（90 天） | 服务端会话有效期，最长 8760h（365 天） |
| `LOCALHUB_COOKIE_SECURE` | 0 | HTTPS 前置代理时设为 1 |
| `LOCALHUB_DOCKER_API_URL` | `unix:///var/run/docker.sock` | Docker API 地址；默认直连只读挂载的 Unix Socket，后端不向前端暴露该地址 |
| `LOCALHUB_DOCKER_GID` | `999` | 宿主机 Docker Socket 组号，作为业务进程补充组 |
| `LOCALHUB_DOCKER_TIMEOUT` | 3s | Docker API 单次请求超时 |
| `LOCALHUB_DOCKER_REFRESH_INTERVAL` | 30s | 服务端容器发现刷新间隔 |
| `WRITE_CHECK_FATAL` | 1 | 启动写自检失败时是否退出（0 则 degraded 运行，用于排障） |
| `WRITE_CHECK_INTERVAL` | 60s | 周期性写自检间隔 |
| `CHOWN_RECURSIVE` | 0 | 仅当历史属主错乱需要一次性递归修正时设为 1 |

宿主机路径（`LOCALHUB_DATA_DIR` 冒号左侧、compose 文件位置）全部由部署者决定，仓库中不写死任何 NAS 实际路径。Docker 以单容器部署，Socket 只读挂载，客户端只发起 GET 请求。详见 [docs/deploy.md](docs/deploy.md)。

## 系统设置

- **外观**：AUTO / LIGHT / DARK，仅保存在当前浏览器；桌面与移动端共用主题变量。
- **网络**：手动模式优先；AUTO 用已启用目标判断。可编辑目标地址、重新判断、刷新结果、手动探测。
- **Docker**：展示连接状态、只读标记、容器计数与刷新；完整列表仍在服务面板。
- **备份**：本地目录、保留数量、每日/每周/自定义间隔/仅手动、立即备份、最近状态、WebDAV 启用与连接测试。
- **账户**：当前身份、会话到期、修改密码、退出登录。
- **系统状态**：版本、提交、运行时长、数据库、数据目录、Docker/网络/备份最近状态，可直接刷新。

系统提醒聚合自 `/health` 与各模块现有状态；恢复异常沿用 P6 的任务状态和文案，不另建恢复机制。

## 目录结构

```
cmd/localhub/           入口：init / app / --selftest / --healthcheck / --version
internal/config/        配置加载与校验（非法配置启动即失败）
internal/datadir/       /data 解析、越界与符号链接校验、属主修正、写自检
internal/initrole/      PID1：修属主 → Credential 降权启动 app → 转发信号 → 透传退出码
internal/approle/       app：写自检、SQLite + 迁移、/health、静态页面与全部 HTTP API
internal/auth/          单管理员、会话、改密与失败限制
internal/bookmark/      书签、分组、布局、导入导出
internal/icon/          图标抓取与本地文件
internal/network/       网络目标与 LAN/WAN 判断
internal/probe/         HTTP 探测
internal/dockerclient/  Docker 只读客户端
internal/backup/        计划、归档、WebDAV、恢复与回滚
internal/static/        前端产物 embed
web/                    Vite + React + TS
scripts/                T12 与各阶段验收脚本
.github/workflows/      CI：Go、前端、P5–P7 场景与镜像验证
```

## 验证命令

```bash
# 健康检查（容器内自检）
docker exec localhub /localhub --healthcheck; echo $?

# 以“业务进程真实身份”验证 /data 可写（必须在业务 UID 下执行）
docker exec --user 1000:1000 localhub /localhub --selftest

# 反向验证：非属主 UID 应当失败
docker exec --user 1001:1001 localhub /localhub --selftest; echo $?
```

> 以 root 执行 `--selftest` 会返回非零并说明“无法证明业务 UID 的写权限”，这是刻意设计。

## 本地开发

```bash
# 后端
go build ./cmd/localhub
LOCALHUB_DATA_DIR=/tmp/localhub-data PUID=$(id -u) PGID=$(id -g) ./localhub

# 前端热更新（/health 与 /api 代理到 11050）
cd web && npm install && npm run dev

# 无 Go 后端时的 UI 预览（构建产物 + 内存模拟 API）
cd web && npm run build && npm run preview:ui
# 打开 http://127.0.0.1:4173
```

测试：

```bash
go test ./... -count=1
cd web && npm test && npm run build
python3 scripts/p7-ci.py   # 需先启动本地实例并设置 P7_BASE / LOCALHUB_ADMIN_PASSWORD
```

## 边界

P7 是当前最后一个开发阶段。不提供注册、多管理员、2FA、Docker 容器管理、WebDAV 远程恢复、消息队列、邮件、推送或审计系统；P7 完成后不进入 P8。

## 文档

- [部署与权限说明](docs/deploy.md)
- [P7 实施报告](docs/p7-report.md)
- [P7 功能清单与验收对照](docs/p7/functional-checklist.md)
- [P7 测试记录](docs/p7/test-record.md)
- [P6.3.3 恢复管理交付](docs/p6.3.3-report.md)
- [P0 验收对照表](docs/p0-acceptance.md)
