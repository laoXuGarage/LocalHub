# P6.2 功能清单

日期：2026-11-28
范围：P6.1 本地备份之上的可选 WebDAV 异地备份。
状态：代码、Go/前端测试、本地真实 HTTP 验收已完成；CI 与容器证据见 P6.2 报告及 `docs/p6.2/ci/`。

| ID | 功能 | 验收结果 | 证据 |
|---|---|---|---|
| F-01 | WebDAV 默认关闭 | 通过 | `local/default.json`：`enabled=false`、`state=disabled` |
| F-02 | 管理员读取/保存 WebDAV 配置 | 通过 | `PUT/GET /api/admin/backup/webdav`；`local/config-saved.json` |
| F-03 | 访客不能读取或修改 WebDAV 配置 | 通过 | 访客 401；`checks/local-api.md` |
| F-04 | 密码输入脱敏、读取不返回明文 | 通过 | `password_set=true`，无 `password` 字段；`checks/security.md` |
| F-05 | 密码加密存储 | 通过 | AES-256-GCM；密钥文件 0600 且不进入归档 |
| F-06 | 地址协议与合法性校验 | 通过 | 仅 http/https；拒绝凭据/query/fragment/`..`；`checks/security.md` |
| F-07 | 阻断云元数据、链路本地、组播、未指定地址 | 通过 | 169.254/16、100.100.100.200、fd00:ec2::254 保存返回 400；拨号阶段校验；Go 测试 |
| F-08 | 允许局域网 NAS 与 loopback | 通过 | RFC1918/127.0.0.1 可用；测试端点 `127.0.0.1:18095` |
| F-09 | 连接测试可区分成功/失败 | 通过 | 正确密码 connected；错误密码 failed；`local/connection-tests.json` |
| F-10 | 保存连接状态与最近测试结果 | 通过 | `last_test_at`、`last_test_ok`、`last_test_error` 持久化 |
| F-11 | WebDAV 不可用不影响主服务 | 通过 | 停服后 health/bookmarks/docker/login 正常；`checks/local-api.md` |
| F-12 | 固定上传顺序：本地创建→完整性校验→本地 success→远程 | 通过 | `manager.execute` 顺序；`remote-flow.md` |
| F-13 | 本地失败不上传 | 通过 | 版本 `20261128T150828Z-c1ea23dd` 本地 failed，远程为空 |
| F-14 | 未启用不发起上传请求 | 通过 | 默认关闭；Go 测试 `TestWebDAVLocalFailureNoRemoteRequest` |
| F-15 | 本地成功后自动上传 | 通过 | `20261128T150823Z-089c793b` 自动 success |
| F-16 | 手动与自动备份共用上传机制 | 通过 | 两种触发均走 `uploadAfterLocalSuccess` |
| F-17 | 上传后验证远程大小与 SHA-256 | 通过 | 远程 4198 bytes/SHA 与本地一致；`local/upload-files.json` |
| F-18 | 远程状态独立于本地状态 | 通过 | 远程列独立；本地 success + 远程 failed 并存 |
| F-19 | 五状态：未配置/等待/上传中/成功/失败 | 通过 | `RemoteStatus` 常量与前端 badge |
| F-20 | 记录远程路径、起止时间、大小、错误、尝试次数 | 通过 | `backup_runs.remote_*` 列；`local/runs.json` |
| F-21 | 本地成功远程失败明确展示 | 通过 | UI 显示“本地备份成功，异地备份失败” |
| F-22 | 远程失败可查询 | 通过 | `runs.json` 中 `remote_status=failed` 与 `remote_error` |
| F-23 | 单版本手动重试 | 通过 | `remote-retry` 202；重试后 success、attempts=2 |
| F-24 | 重试复用原本地文件 | 通过 | 本地版本数不变；`remote-failure-retry.txt` |
| F-25 | 重试不新增本地备份版本 | 通过 | 重试前后 runs 数不变 |
| F-26 | 同版本幂等覆盖，不生成第二个远程文件 | 通过 | 同名 remote path；文件数只 +1 |
| F-27 | 上传中/重复重试受限 | 通过 | 并发重试 202 + 409；Go 测试覆盖 |
| F-28 | 本地文件缺失或完整性失败拒绝上传 | 通过 | `validateLocalRun` 与 Go 测试 |
| F-29 | 重启恢复中断的上传状态 | 通过 | `RecoverRemoteInterrupted` 将遗留 uploading 标 failed |
| F-30 | 容器重启后配置/远程状态保留 | CI 验收 | `p62-ci.py after-restart`；`docs/p6.2/ci/` |
| F-31 | Backup 界面 WebDAV 区域 | 通过 | `desktop-*-webdav.png`、`mobile-*-webdav.png` |
| F-32 | 桌面端布局 | 通过 | 1280×960 截图 |
| F-33 | 移动端布局 | 通过 | 390×844 截图 |
| F-34 | AUTO/LIGHT/DARK 三主题 | 通过 | 三种主题截图 |
| F-35 | 失败通知接口保留统一事件边界 | 通过（本批 Toast/页面状态） | 不建独立通知中心 |
| F-36 | 不改 P6.1 本地成功判定与七版本保留 | 通过 | P6.1 回归 Job 依赖；本地 Go 测试 |
| F-37 | 不实现恢复/回滚/远程清理/多云 | 遵守范围 | 未新增相关代码 |
| F-38 | 不等待 ARM64 QEMU 作为验收前提 | 遵守范围 | P6.2 只构建/验证 linux/amd64 |

## 本批明确不做

备份恢复、恢复预览、选择性恢复、回滚、远程备份版本清理策略、多云服务商、独立通知中心、P6.3 功能。
