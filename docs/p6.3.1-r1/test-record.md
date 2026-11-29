# P6.3.1-R1 测试记录

测试日期：2026-11-29
环境：`vm`，Linux；Go 1.23.x；Node 前端本地构建。

## 1. 后端

### 1.1 格式与静态检查

```text
$ gofmt -l .
(无输出)

$ go vet ./...
(无输出，exit=0)
```

证据：[`checks/gofmt.txt`](checks/gofmt.txt)、[`checks/go-vet.txt`](checks/go-vet.txt)

### 1.2 全量测试

```text
$ go test ./...
ok  github.com/laoXuHome/LocalHub/internal/approle
ok  github.com/laoXuHome/LocalHub/internal/auth
ok  github.com/laoXuHome/LocalHub/internal/backup
ok  github.com/laoXuHome/LocalHub/internal/bookmark
ok  github.com/laoXuHome/LocalHub/internal/config
ok  github.com/laoXuHome/LocalHub/internal/datadir
ok  github.com/laoXuHome/LocalHub/internal/db
ok  github.com/laoXuHome/LocalHub/internal/dockerclient
ok  github.com/laoXuHome/LocalHub/internal/favicon
ok  github.com/laoXuHome/LocalHub/internal/icon
ok  github.com/laoXuHome/LocalHub/internal/network
ok  github.com/laoXuHome/LocalHub/internal/probe
ok  github.com/laoXuHome/LocalHub/internal/transfer
```

证据：[`checks/go-test.txt`](checks/go-test.txt)

### 1.3 恢复定向测试

```text
$ go test ./internal/backup -run TestRestore -v -count=1
```

15 个测试全部 `PASS`：

- `TestRestorePreviewReadyAndContentScopes`
- `TestRestorePreviewZeroContentAvailabilityAndScopes`
- `TestRestoreContentScopeDependencies`
- `TestRestorePreviewRejectsSHAFileCorruptionAndMissing`
- `TestRestorePreviewRejectsTruncatedTar`
- `TestRestorePreviewRejectsSQLiteIntegrityFailure`
- `TestRestorePreviewRejectsSchemaIncompatible`
- `TestRestorePreviewRejectsPathTraversalAndSymlink`
- `TestRestorePreviewRejectsMissingRequiredIcon`
- `TestRestorePreviewRunNotFoundAndFailed`
- `TestRestorePreviewDoesNotChangeData`
- `TestRestorePreviewMarksOlderSchemaUpgradeable`
- `TestRestorePreviewRejectsDuplicateEntryAndReportsFailedSeparately`
- `TestRestorePreviewConcurrencyAndInternalFailureState`
- `TestRestorePreviewRejectsSymlinkArchive`

证据：[`checks/restore-backup-tests.txt`](checks/restore-backup-tests.txt)

## 2. 前端

```text
$ npm --prefix web test
Test Files  8 passed (8)
Tests       89 passed (89)
```

较 P6.3.1 的 87 个测试新增 2 个：

- 空内容时 `bookmarks_layouts/icons/config` 均不可选，`all` 可选。
- 仅图标可用时只允许 `icons`；仅书签可用时只允许 `bookmarks_layouts`，`config` 仍禁用。

证据：[`checks/web-tests.txt`](checks/web-tests.txt)

```text
$ npm --prefix web run build
✓ built in 1.20s
dist/assets/index-C20ySGAz.css   77.91 kB
dist/assets/index-Ba6KBB79.js   246.37 kB
```

证据：[`checks/web-build.txt`](checks/web-build.txt)

## 3. API 实测

本地实例数据目录 `/tmp/p63-r1-data`，管理员会话通过登录接口建立。执行一次真实本地备份：

- run id：`20261129T004027Z-8a081498`
- 文件大小：4325 bytes
- schema：`v10`
- 书签：1
- 布局：桌面 1、移动 1
- 图标：0
- 配置：3

分别请求四个 scope，响应保存为：

- [`api/preview-ready-all.json`](api/preview-ready-all.json)：`requested`/`selected` 均含数据库、书签、布局、配置；图标因 0 不纳入。
- [`api/preview-ready-bookmarks_layouts.json`](api/preview-ready-bookmarks_layouts.json)：`requested=[bookmarks,layouts]`，`selected=[database,bookmarks,layouts]`。
- [`api/preview-ready-icons.json`](api/preview-ready-icons.json)：`requested=[]`、`selected=[]`，图标 `available=false, count=0`。
- [`api/preview-ready-config.json`](api/preview-ready-config.json)：`requested=[config]`、`selected=[database,config]`。

旧 P6.3.1 样本仍在 `docs/p6.3.1/api/`，用于前后对照，不由 R1 覆盖。

## 4. 数据不变

对 `/tmp/p63-r1-data` 内所有普通文件（排除 SQLite `-wal`/`-shm`）记录相对路径、大小、SHA-256；再次预览后重算：

```text
$ diff -u /tmp/p63-r1-before.txt /tmp/p63-r1-after.txt
(无输出)
```

证据：[`checks/data-before-preview.txt`](checks/data-before-preview.txt)、[`checks/data-after-preview.txt`](checks/data-after-preview.txt)

## 5. 浏览器检查

- 桌面：1920×993 视口；浅色和深色；恢复预览、书签与布局选择、依赖提示。
- 移动：390×844 视口；浅色；预览摘要、全部恢复选择、书签与布局依赖提示。
- 空图标 scope 在界面上禁用并显示“备份不含图标”。
- 页面没有“执行恢复”按钮。

证据：[`checks/browser.md`](checks/browser.md)、[`screenshots/`](screenshots/)
