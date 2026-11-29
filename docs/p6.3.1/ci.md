# P6.3.1 CI 与交付记录

> **R1 修正**：本文件保留 P6.3.1 首次交付行为；可用性与 scope 依赖已由 P6.3.1-R1 修正，验收以 [`../p6.3.1-r1-report.md`](../p6.3.1-r1-report.md) 为准。

代码提交：`4cf7b6b54de773b90bb5953258df7c1da928a199`
分支：`main`
远端仓库：`https://github.com/laoXuHome/LocalHub`
提交时间：2026-11-29 01:36 +08:00（CI 记录为 UTC 2026-11-28 17:36）

## 1. CI 运行

| 项目 | 结果 |
| --- | --- |
| 运行 ID | `46171384900` |
| 链接 | https://github.com/laoXuHome/LocalHub/actions/runs/46171384900 |
| 状态 | completed |
| 结论 | success |
| Job 数 | 7，全部成功 |

## 2. Job 结果

| Job | Job ID | 结果 | 用时 |
| --- | --- | --- | --- |
| Go 质量与测试 | `141060357205` | success | 42s |
| 前端构建 | `141060357434` | success | 11s |
| P5.4 AMD64 集成验收 | `141060556142` | success | 1m14s |
| P6.3.1 恢复预览验收 | `141060556144` | success | 22s |
| 多架构镜像与 T12 验证 | `141060556161` | success | 1m58s |
| P6.1 AMD64 本地备份验收 | `141060900370` | success | 2m1s |
| P6.2 AMD64 WebDAV 异地备份验收 | `141061462449` | success | 1m13s |

说明：

- `Go 质量与测试` 执行 `gofmt`、`go vet ./...`、`go test ./...` 和无 CGO 静态编译。
- `前端构建` 执行 Vitest、TypeScript 类型检查与 Vite 构建。
- `P5.4 AMD64 集成验收` 执行 AMD64 镜像构建、Compose 启动与健康检查、真实 Docker 回归、P5.3/P5.4 验证和 Docker 故障恢复。
- `P6.1 AMD64 本地备份验收` 执行本地备份与容器卷回归。
- `P6.2 AMD64 WebDAV 异地备份验收` 执行真实 WebDAV 上传、重试、远程状态和重启持久化回归。
- `P6.3.1 恢复预览验收` 执行恢复后端测试、API 契约测试并上传截图。
- `多架构镜像与 T12 验证` 包含 AMD64 镜像构建与既有验证。

## 3. Artifact

| Artifact | ID | 大小 | 内容 |
| --- | --- | --- | --- |
| `p631-verification-4cf7b6b54de773b90bb5953258df7c1da928a199` | `15272799529` | `676,557 bytes` | 恢复测试日志、API 日志、验收摘要、4 张截图 |
| `verification-4cf7b6b54de773b90bb5953258df7c1da928a199` | `15273509863` | `35,190 bytes` | 既有整体验证记录 |
| `p54-verification-4cf7b6b54de773b90bb5953258df7c1da928a199` | `15274160343` | `25,060 bytes` | P5.4 AMD64 集成记录 |
| `p61-verification-4cf7b6b54de773b90bb5953258df7c1da928a199` | `15272904733` | `10,494 bytes` | P6.1 本地备份记录 |
| `p62-verification-4cf7b6b54de773b90bb5953258df7c1da928a199` | `15273219208` | `20,898 bytes` | P6.2 WebDAV 记录 |

P6.3.1 Artifact 已下载核验，包含：

- `summary.txt`：提交、运行、Job 与 13 个恢复后端测试、2 个 API 契约测试 PASS。
- `restore-backup-tests.log`：13 个恢复后端测试 PASS。
- `restore-http-tests.log`：2 个 API 契约测试 PASS。
- `desktop-light-restore-preview.png`
- `desktop-dark-restore-preview.png`
- `mobile-light-restore-preview.png`
- `mobile-light-restore-select.png`

本地留档：

- [`checks/ci-p631-summary.txt`](checks/ci-p631-summary.txt)
- [`checks/ci-p631-job.log`](checks/ci-p631-job.log)

## 4. 本地预检

正式 CI 前的本地质量门：

- `go test ./internal/backup -run TestRestore`：13 个 PASS。
- `go test ./internal/approle -run TestRestorePreview`：2 个 PASS。
- `go test ./...`：通过。
- `go vet ./...`：通过。
- `npm --prefix web test`：8 文件 / 87 测试通过。
- `npm --prefix web run build`：通过。

本地 AMD64/Compose 证据不作为正式验收依据，以 CI Job 为准。
