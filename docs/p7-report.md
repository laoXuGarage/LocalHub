# P7 — 系统设置与通知整合报告

- 版本：**v0.7.0**
- 基线：`f0bb653c8d319370fd6f633193ea86b026b34ed4`（P6.3.3 交付完成）
- 范围：统一 Settings、通知与异常提示、界面整合、必要回归
- 结论：P7 一次实施完成，Settings 六项配置可用，桌面与移动端显示正常；P7 是最后阶段，不进入 P8

## 一、交付内容

### 1. 统一系统设置

原实现只有 `AccountSheet`、`NetworkSheet`、`DockerSheet`、`BackupSheet` 四个分散面板，没有 Settings 页面。P7 新增全屏 `SettingsSheet`，以六个页签集中管理，同时保留原面板承担各自的高频操作（如完整容器列表、备份历史与恢复）。

| 页签 | 能力 |
|---|---|
| 外观 | AUTO / LIGHT / DARK；仅保存在当前浏览器；桌面侧栏、移动底栏和面板共用同一套主题变量 |
| 网络 | AUTO / LAN / WAN；路由器、旁路由、NAS 地址编辑与启停；保存、重新判断、刷新结果、手动探测（15 秒超时） |
| Docker | Socket Proxy 只读连接状态、容器计数、手动刷新；不暴露 Socket 地址，不提供容器管理 |
| 备份 | 备份目录、保留数量、每日/每周/自定义间隔/仅手动、立即备份、最近备份状态；WebDAV 启用、保存、连接测试；恢复任务摘要；执行中自动轮询，完成后提示更新 |
| 账户 | 当前身份、管理员标记、会话到期、修改密码、退出登录；不提供注册、多管理员、2FA |
| 系统状态 | 版本、commit、构建时间、运行时长、时区、UID/GID、数据库、数据目录、Docker/网络/备份最近状态；支持刷新 |

页面顶部常驻健康摘要（正常/降级/异常、版本、运行时长、数据库、数据目录、提醒数量）和“系统提醒”列表。提醒直接聚合现有状态，不新建监控服务。

### 2. 通知与异常提示

新增 `web/src/errors.ts`，把不同失败路径收敛为可读文案：

| 情况 | 用户看到的内容 |
|---|---|
| 浏览器离线 | “当前处于离线状态”，detail 提示恢复联网后重试 |
| 请求超时 / Abort | “请求超时或已取消”，detail 提示未在预期时间内完成 |
| 401 / 403 | “管理会话已失效，请重新登录”，detail 带 HTTP 状态与错误码 |
| 409 | 优先展示后端冲突原因，否则“操作冲突，请刷新后重试” |
| 429 | 优先展示后端原因，否则“操作过于频繁，请稍后重试” |
| 503 / degraded | 优先展示后端 message，否则“服务暂时不可用” |
| 服务不可达 | “无法连接 LocalHub 服务”，detail 提示服务未启动、地址不可达或被代理拦截 |
| 其他异常 | 兜底文案 + 原始 message；detail 保留排查线索 |

Toast 支持可选的 `detail` 第二行，用于展示接口返回的具体原因；成功提示保持一行简洁。

系统提醒聚合以下异常：

- 离线、数据库异常、数据目录不可写、`/health` degraded；
- Docker `not_connected`、`connection_failed`、`permission_denied`、`service_unavailable`；
- 网络目标探测异常；
- 备份执行中、备份目录不可写、最近一次备份失败；
- 恢复任务 `failed`、`rollback_failed`、执行中，直接复用 P6 的任务状态与文案。

不建设消息队列、邮件、推送、审计系统。

### 3. 界面与导航

- 桌面与移动导航精简为：首页、服务、备份、设置。移除没有实际功能的“书签”入口和移动端重复的“我的”；搜索保留在 header，账户仍由头像打开。
- 桌面：左侧 222px 页签栏 + 内容区；卡片、间距、标题、按钮和状态标签统一。
- 移动：3×2 页签网格、94dvh 高度、单列表单、压缩头部；无横向截断、无大块空白。
- 修复“书签使用 LAN 地址 地址”重复文案、设置页 `quiet-button` 被全局拉满、移动页签截断、移动头部空白过大等问题。
- 不增加首页模块。

## 二、实现位置

| 文件 | 作用 |
|---|---|
| `web/src/components/SettingsSheet.tsx` | 统一设置页、六页签与系统提醒 |
| `web/src/settings.ts` | 健康文案、运行时长、短 commit、提醒聚合 |
| `web/src/errors.ts` | 统一错误解释与离线/超时区分 |
| `web/src/api.ts` | `loadSystemHealth`，直接读取 `/health`，允许 503 响应体 |
| `web/src/types.ts` | `SystemHealth` 类型 |
| `web/src/components/Toast.tsx` | 可选 detail 两行提示 |
| `web/src/App.tsx` | Settings 接线、导航精简、加载与保存错误统一 |
| `web/src/style.css` | Settings、Toast detail、桌面/移动适配 |
| `web/src/components/Icons.tsx` | `SettingsIcon` |
| `web/src/components/{Network,Docker,Backup,Account}Sheet.tsx` | 旧面板错误提示统一到 `explainError` |

后端没有新增接口。系统状态直接使用已有 `/health`；Docker、网络、备份、恢复继续使用现有管理 API。

## 三、安全与边界

- Docker 连接地址由部署环境变量 `LOCALHUB_DOCKER_API_URL` 控制，后端不向前端暴露；Settings 只显示连接状态与容器数量，不可编辑地址，不可启动/停止/删除容器。
- 访客只看到外观、网络、账户登录、系统状态；Docker 与备份页签仅管理员可见，管理 API 仍由后端返回 401/403，前端隐藏不是唯一防线。
- 恢复沿用 P6 的恢复任务、快照、回滚和状态查询，不建立第二套恢复机制。
- 不增加注册、多管理员、2FA、容器管理、WebDAV 远程恢复、消息队列、邮件、推送或审计系统。

## 四、验证结果

### 自动化

```text
go test ./...                          通过（approle、backup 等全部包）
cd web && npm test                     10 files / 113 tests passed
cd web && npm run build                tsc + vite 构建成功
python3 scripts/p7-ci.py               P7 PASS
```

新增前端测试：

- `settings.test.ts` 12 项：健康状态、数据库/目录文案、运行时长、短 commit、提醒聚合与排序、恢复异常复用、备份异常。
- `errors.test.ts` 6 项：离线、超时、401/403、409/429/503、不可达、未知异常。

`scripts/p7-ci.py` 覆盖：`/health`、管理员登录、`auth-status`、`whoami`、网络目标与结果、Docker 只读状态、备份概览、恢复任务、访客管理接口 401、退出登录。输出见 `docs/p7/evidence/p7-summary.txt`。

### 真实实例手动验证

本地实例：`127.0.0.1:18095`，数据 `/tmp/p7-data`，SQLite schema 11，版本 `v0.7.0`。

- 管理员登录、修改密码、退出、使用新密码重新登录均成功；
- 手动备份生成 `20261129T055359Z-31096417`（4.8 KB，成功 1 / 失败 0）；
- 网络目标保存成功：NAS 启用 `127.0.0.1`，主路由 `router.local`，旁路由禁用；
- Docker 未配置时显示“未连接”，系统提醒同步出现，不阻塞其他设置；
- 桌面浅色/深色、移动浅色/深色、移动首页与设置页均已检查。

截图见 `docs/p7/screenshots/`，测试记录见 `docs/p7/test-record.md`，逐项对照见 `docs/p7/functional-checklist.md`。

## 五、CI

`.github/workflows/ci.yml` 版本更新为 `v0.7.0`，新增 `p7` Job：

- `npm ci` + `npm test` + `npm run build`，并嵌入 `internal/static/dist`；
- `go build` 后校验 `--version`；
- 启动真实实例，验证 `/health`、静态 JS 含“系统设置”、执行 `scripts/p7-ci.py`；
- 上传 `p7-verification-<sha>` Artifact。

实际运行：

- Run `46232579128`（commit `3b400fc`，2026-11-29）
- **11/11 Jobs success**：Go、前端、P5.4、P6.1、P6.2、P6.3.1、P6.3.1-R1、P6.3.2、P6.3.3、P7、多架构镜像
- P7 Job 耗时 24s，`P7 PASS`
- Artifact `p7-verification-3b400fc...`，ID `15299070230`，约 91 KB

## 六、已知限制

- Docker Socket 地址只能在部署层配置，这是既有只读安全边界，不是设置页缺陷。
- Settings 的备份页负责“计划配置 + 最近状态”；完整历史、选择性恢复和回滚仍在备份面板，二者分工明确。
- 主题保存在浏览器本地，不写入服务端；换浏览器需要重新选择。
- 系统状态读取 `/health` 和各模块最近一次结果，不做持续后台监控；需要最新状态时点“刷新状态”。

## 七、结束状态

P7 完成后停止施工，不启动 P8，也不新增开发阶段。等待项目负责人决定是否结束项目。
