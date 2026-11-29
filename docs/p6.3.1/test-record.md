# P6.3.1 测试记录与验收证据

> **R1 修正**：本文件保留 P6.3.1 首次交付行为；可用性与 scope 依赖已由 P6.3.1-R1 修正，验收以 [`../p6.3.1-r1-report.md`](../p6.3.1-r1-report.md) 为准。

记录时间：2026-11-29 01:22 +08:00
代码状态：P6.3.1 功能代码已完成，提交 SHA 见实施报告。
测试环境：`vm`，Linux，Go 1.23 兼容工具链，Node 22，前端为 Vite 构建。

## 1. 自动化测试

### 1.1 后端恢复校验

命令：

```bash
go test ./internal/backup -run 'TestRestore' -v -count=1
```

结果：13 个测试全部通过，退出码 0。

| 测试 | 覆盖场景 | 结果 |
| --- | --- | --- |
| `TestRestorePreviewReadyAndContentScopes` | 正常归档 + 四种 scope | PASS |
| `TestRestorePreviewRejectsSHAFileCorruptionAndMissing` | SHA 不匹配、文件缺失、记录大小不一致 | PASS |
| `TestRestorePreviewRejectsTruncatedTar` | TAR/GZIP 截断损坏 | PASS |
| `TestRestorePreviewRejectsSQLiteIntegrityFailure` | SQLite 完整性失败 | PASS |
| `TestRestorePreviewRejectsSchemaIncompatible` | 低版本/高版本 schema 不兼容 | PASS |
| `TestRestorePreviewRejectsPathTraversalAndSymlink` | `..` 路径穿越、符号链接逃逸 | PASS |
| `TestRestorePreviewRejectsMissingRequiredIcon` | 书签引用图标缺失 | PASS |
| `TestRestorePreviewRunNotFoundAndFailed` | 版本不存在、失败版本 | PASS |
| `TestRestorePreviewDoesNotChangeData` | 预览前后数据库、布局、配置、图标、归档不变 | PASS |
| `TestRestorePreviewMarksOlderSchemaUpgradeable` | 可升级 schema 标记为 `upgradeable` | PASS |
| `TestRestorePreviewRejectsDuplicateEntryAndReportsFailedSeparately` | 重复条目与内部失败状态区分 | PASS |
| `TestRestorePreviewConcurrencyAndInternalFailureState` | 并发互斥、内部异常返回 `failed` | PASS |
| `TestRestorePreviewRejectsSymlinkArchive` | 本地归档本身为符号链接时拒绝 | PASS |

证据：[`checks/restore-backup-tests.txt`](checks/restore-backup-tests.txt)。

### 1.2 API 契约

命令：

```bash
go test ./internal/approle -run 'TestRestorePreview' -v -count=1
```

结果：2 个测试通过，退出码 0。

| 测试 | 覆盖场景 | 结果 |
| --- | --- | --- |
| `TestRestorePreviewAdminOnlyAndContract` | 访客 401、管理员预览、icons scope、非法 scope 400、版本不存在 404、失败版本 409 | PASS |
| `TestRestorePreviewCorruptionDoesNotBreakOtherAPIs` | 损坏预览时首页、书签、布局、Docker、备份、WebDAV 接口均无 5xx | PASS |

证据：[`checks/restore-http-tests.txt`](checks/restore-http-tests.txt)。

### 1.3 全量 Go 质量门

```bash
gofmt -l ./cmd ./internal
go vet ./...
go test ./... -count=1
```

结果：

- `gofmt -l` 无输出。
- `go vet` 无输出。
- `go test ./...` 所有包含测试的包均为 `ok`。

证据：[`checks/go-all-tests.txt`](checks/go-all-tests.txt)、[`checks/go-vet.txt`](checks/go-vet.txt)。

### 1.4 前端质量门

```bash
npm --prefix web test
npm --prefix web run build
```

结果：

- Vitest：8 个测试文件，87 个测试全部通过。
- TypeScript `tsc --noEmit` 通过。
- Vite 生产构建通过，产物 `index-DCSf3Woo.css`、`index-B3ihTCh-.js`。

证据：[`checks/web-tests.txt`](checks/web-tests.txt)、[`checks/web-build.txt`](checks/web-build.txt)。

## 2. 本地 API 证据

本地实例端口 `11209`，数据目录 `/tmp/p61-ci-data`，管理员会话已登录。
测试版本：`20261128T151120Z-d78746a1`，schema v10，大小 6027 字节。
SHA-256：`850d4f06f1c7593c4b518850244d70f00ad9cde7db74fa6666c7918980e34deb`。

| 场景 | HTTP | 结果 | 证据 |
| --- | --- | --- | --- |
| 管理员，`scope=all` | 200 | `ready`，SHA/TAR/SQLite/必需文件/图标/兼容性全部通过 | [`api/preview-ready-all.json`](api/preview-ready-all.json) |
| 管理员，`scope=icons` | 200 | `ready`，`selected=["icons"]` | [`api/preview-ready-icons.json`](api/preview-ready-icons.json) |
| 访客访问 | 401 | `unauthorized`，无归档内容 | [`api/unauthorized.json`](api/unauthorized.json) |
| 不存在的版本 | 404 | `backup_run_not_found` | [`api/not-found.json`](api/not-found.json) |
| 失败备份版本 | 409 | `backup_not_restorable` | [`api/not-restorable.json`](api/not-restorable.json) |
| 非法 scope | 400 | `invalid_restore_scope` | [`api/invalid-scope.json`](api/invalid-scope.json) |

## 3. 浏览器验收

| 项目 | 结果 | 证据 |
| --- | --- | --- |
| 桌面浅色恢复预览 | 1280×1400，`ready`，全部恢复选中 | [`screenshots/desktop-light-restore-preview.png`](screenshots/desktop-light-restore-preview.png) |
| 桌面深色恢复预览 | 1280×1400，`ready` | [`screenshots/desktop-dark-restore-preview.png`](screenshots/desktop-dark-restore-preview.png) |
| 移动浅色恢复预览顶部 | 390×844，摘要两列，检查项完整 | [`screenshots/mobile-light-restore-preview.png`](screenshots/mobile-light-restore-preview.png) |
| 移动浅色恢复选择区 | 390×844，四种 scope 可选，已选择状态可见 | [`screenshots/mobile-light-restore-select.png`](screenshots/mobile-light-restore-select.png) |

浏览器实测：

1. 选择成功版本 `20261128T151120Z-d78746a1`，显示“可以确认”。
2. 显示备份版本、备份时间、文件大小、SHA-256、格式/schema、当前 schema、兼容性、书签/图标数量、布局数量。
3. 检查项逐条显示：备份文件、SHA-256、TAR/GZIP 结构、路径与文件类型、SQLite 完整性、必需文件、图标文件、版本兼容性。
4. 可恢复内容包含 SQLite 数据库、书签数据、桌面与移动布局、图标文件、必要业务配置；书签、布局、配置标注“依赖 SQLite 数据库；不能独立恢复”。
5. 从“全部恢复”切换到“图标”，界面“已选择”更新为“图标文件”，后端返回新的 `selected=["icons"]`。
6. 页面明确显示“本批不执行恢复、不覆盖数据库或图标”。
7. “不包含的敏感信息”列出管理员明文密码、登录会话、会话秘密、WebDAV 明文密码、WebDAV 加密密钥。

## 4. 数据不变核验

`TestRestorePreviewDoesNotChangeData` 在预览前后核验：

- 书签数量不变。
- `bookmark_layouts` 数量不变。
- `network_targets` 数量不变。
- 图标文件 SHA-256 不变。
- 原始归档 SHA-256 不变。

本地浏览器切换 scope 只产生新的预览响应，未调用任何写入接口，未修改备份文件或业务数据。

## 5. 已知截图限制

桌面 1280×1400 截图是视口截图，面板底部“不包含的敏感信息”列表末尾被 sheet 自身滚动区域截断；移动端两张截图分别覆盖顶部检查区和选择区，可完整核对敏感信息列表与 scope 选择。该截断不影响功能验收，报告同时用移动截图补足底部证据。

## 6. 未在本批执行

- 实际恢复、恢复前快照、失败回滚。
- WebDAV 远程文件直接恢复。
- ARM64 QEMU 运行（按任务要求不作为本批阻塞条件）。

AMD64 镜像、Compose 健康检查及 P5.4/P6.1/P6.2 回归由 CI 执行，结果见 [`ci.md`](ci.md)。
