# P7 测试记录

## 一、环境

| 项 | 值 |
|---|---|
| 日期 | 2026-11-29 |
| 版本 | v0.7.0（本地构建 commit `local-p7`） |
| 实例 | `http://127.0.0.1:18095` |
| 数据目录 | `/tmp/p7-data` |
| 数据库 | SQLite schema 11 |
| 进程身份 | UID 1234 / GID 1234（非 root） |
| 时区 | Asia/Singapore（测试实例环境） |
| 浏览器 | Chromium，桌面 1920×993；移动模拟 390×844，DPR 2 |

## 二、自动化测试

### Go

```bash
cd LocalHub-P0
go test ./...
```

结果：全部包通过。`internal/approle` 24.853s，其余包 ok/cached。无失败。

### 前端

```bash
cd web
npm test
```

结果：`10 passed (10)`，`113 passed (113)`，9.50s。

新增：

- `src/settings.test.ts`：12 项，覆盖健康状态、数据库/目录标签、运行时长、短 commit、提醒聚合与恢复/备份异常。
- `src/errors.test.ts`：6 项，覆盖离线、Abort、401/403、409/429/503、TypeError 不可达、未知 Error。

### 构建

```bash
cd web
npm run build
```

结果：TypeScript 与 Vite 构建成功。

```text
dist/index.html                   1.34 kB │ gzip:   0.72 kB
dist/assets/index-DX_EM2Ox.css   99.64 kB │ gzip:  16.49 kB
dist/assets/index-CZUALYvA.js   292.26 kB │ gzip:  90.22 kB
```

构建产物已同步到 `internal/static/dist`，并重新编译 `/tmp/localhub-p7-new`。

### P7 冒烟

```bash
P7_BASE=http://127.0.0.1:18095 \
LOCALHUB_ADMIN_PASSWORD=P7-local-pass-67890 \
P7_ARTIFACT_DIR=/tmp/p7-artifacts-final \
python3 scripts/p7-ci.py
```

输出：

```text
health v0.7.0 db=11
login admin
auth-status admin
whoami admin
network-targets router,bypass_router,nas
network-results 3
docker-status not_connected
backup-overview retention=7 webdav=disabled
restore-tasks 0
guest-denied network,docker,backup
logout guest
P7 PASS
```

产物：`docs/p7/evidence/p7-summary.txt`、`docs/p7/evidence/p7-smoke.log`。

## 三、真实实例手动验证

| 步骤 | 结果 |
|---|---|
| 管理员登录 | 成功，进入首页 |
| 打开设置 | 六页签完整；顶部健康摘要为“运行正常”，版本 v0.7.0 |
| 外观切换 | 自动/浅色/深色切换即时生效；桌面、移动主题一致 |
| 网络目标保存 | NAS 启用并保存 `127.0.0.1`；主路由 `router.local`；旁路由禁用；提示保存成功 |
| 网络判断 | AUTO 当前 LAN；重新判断与刷新按钮正常；探测列表显示目标状态 |
| Docker 状态 | 未配置 Socket Proxy 时显示“未连接”；系统提醒出现；其他设置不受影响 |
| 备份计划 | 显示目录 `/tmp/p7-data/backups`、保留 7、每天 03:00；保存按钮可用 |
| 立即备份 | 成功生成 `20261129T055359Z-31096417`，4.8 KB，成功 1 / 失败 0 |
| 备份状态自动更新 | 再次点击“立即备份”，页面保持轮询；结束后提示自动变为“备份已完成：`20261129T061306Z-145f9e9d`”，无需手动刷新 |
| 最近备份 | 卡片显示版本、完成时间、大小、失败原因“—”、目录可写 |
| 修改密码 | 由 `P7-local-pass-12345` 改为 `P7-local-pass-67890`，成功提示；当前会话保持，页面提示其他设备会话注销 |
| 新密码登录 | 成功，身份 admin |
| 退出登录 | 成功回到访客状态 |
| 系统状态 | 版本、commit、构建时间、运行时长、时区、UID/GID、数据库、数据目录、关键服务均显示 |
| 刷新状态 | 运行时长由 13 秒更新到 40 秒，状态保持正常 |
| 访客边界 | `p7-ci.py` 验证 network/docker/backup 管理接口均 401 |

## 四、截图

| 文件 | 内容 |
|---|---|
| `screenshots/desktop-light-appearance.png` | 桌面浅色外观，六页签与系统提醒 |
| `screenshots/desktop-light-network.png` | 桌面浅色网络，AUTO→LAN，三目标与操作按钮 |
| `screenshots/desktop-light-docker.png` | 桌面浅色 Docker，未连接与只读状态 |
| `screenshots/desktop-light-backup.png` | 桌面浅色备份计划、最近成功备份 |
| `screenshots/desktop-light-account.png` | 桌面浅色账户安全、改密与退出 |
| `screenshots/desktop-light-system.png` | 桌面浅色系统状态、数据库与数据目录 |
| `screenshots/desktop-dark-appearance.png` | 桌面深色外观 |
| `screenshots/mobile-light-network.png` | 移动浅色设置，3×2 页签与网络表单 |
| `screenshots/mobile-dark-appearance.png` | 移动深色设置，压缩头部与页签 |
| `screenshots/mobile-light-home.png` | 移动浅色首页，四导航，无“书签/我的”重复入口 |

## 五、CI

| 项 | 值 |
|---|---|
| Run | `46232579128` |
| Commit | `3b400fcdae48c425b37755196938daf00b85182d` |
| 结果 | success，11/11 Jobs |
| P7 Job | `141251646096`，24s，`P7 PASS` |
| Artifact | `p7-verification-3b400fcdae48c425b37755196938daf00b85182d`，ID `15299070230` |

P7 Job 重新执行 `npm ci/test/build`、`go build`、`--version` 校验、真实实例 `/health`、静态 JS 含“系统设置”和 `scripts/p7-ci.py`。P6 全部场景 Job 与多架构镜像 Job 同时通过，未出现回归。

## 六、回归范围

- 书签：首页展示、搜索、编辑入口保持；`bookmark` Go 包测试通过。
- 登录权限：管理员/访客状态、改密、退出、访客 401 验证通过。
- 网络：AUTO/LAN/WAN、目标保存、判断与探测页面正常；P4 测试通过。
- Docker：只读状态接口与页面正常；P5 测试通过；未连接时降级不影响其他模块。
- 备份恢复：计划、手动备份、最近状态、恢复任务摘要正常；P6 测试通过；恢复机制未改动。
- 响应式：桌面与移动截图检查，无横向截断或遮挡。

## 七、未覆盖与说明

- 真实 WebDAV 服务器未在本轮重新搭建；WebDAV 客户端与重试逻辑沿用 P6，已有测试与 CI 覆盖。本轮只验证设置页启用/保存/测试入口和 disabled 状态渲染。
- 真实 Docker Socket Proxy 未在本轮连接；未连接状态、只读标记与异常提示已验证，连接成功路径沿用 P5。
- 恢复失败/回滚失败未在 P7 重新注入；沿用 P6.3.3 的测试与界面证据，P7 只验证提醒聚合文案。
