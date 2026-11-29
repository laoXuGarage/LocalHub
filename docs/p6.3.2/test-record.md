# P6.3.2 测试记录与数据对比

功能代码提交：`5e5ebc30cf4948c533f67eb3df883ea336e6619e`
测试日期：2026-11-29
环境：Linux / Go 1.23 / Node 22 / SQLite schema 11

## 1. 自动化结果

| 检查 | 结果 | 证据 |
| --- | --- | --- |
| `gofmt -l .` | 无输出 | [`checks/gofmt.txt`](checks/gofmt.txt) |
| `go vet ./...` | 通过 | [`checks/go-vet.txt`](checks/go-vet.txt) |
| `go test ./...` | 全部包通过 | [`checks/go-test.txt`](checks/go-test.txt) |
| `go test ./internal/backup -run TestRestore -v -count=1` | 24 个顶层测试 PASS | [`checks/restore-backup-tests.log`](checks/restore-backup-tests.log) |
| `go test ./internal/approle -run TestRestore -v -count=1` | 4 个 HTTP 测试 PASS | [`checks/restore-http-tests.log`](checks/restore-http-tests.log) |
| 前端 `npm test -- --run` | 8 文件 / 92 测试 PASS | [`checks/web-tests.txt`](checks/web-tests.txt) |
| `npx tsc --noEmit` | 通过 | [`checks/web-tsc.txt`](checks/web-tsc.txt) |
| `npm run build` | 通过 | [`checks/web-build.txt`](checks/web-build.txt) |
| 真实 HTTP 端到端 | PASS | [`checks/e2e.log`](checks/e2e.log) |
| 进程重启后查询 | PASS | [`checks/restart.log`](checks/restart.log) |
| CI 容器真实端到端 + 重启 | PASS | Run `46213546478`、Artifact `15290952932` |

## 2. 验收测试项对照

| 编号 | 要求 | 测试/证据 | 结果 |
| --- | --- | --- | --- |
| 1 | 完整备份正常恢复成功 | `TestRestoreAllSuccessSnapshotAndCredentialIsolation`；e2e `task-all.json` | PASS |
| 2 | 书签与布局选择性恢复成功 | `TestSelectiveBookmarksLayoutsPreservesConfigAndIcons`；e2e `task-bookmarks-layouts.json` | PASS |
| 3 | 图标独立恢复成功 | `TestSelectiveIconsAndConfigPreserveBusinessData` | PASS |
| 4 | 必要配置选择性恢复成功 | `TestSelectiveIconsAndConfigPreserveBusinessData`；P6.3.1 预检验证 | PASS |
| 5 | 未选择数据恢复前后一致 | `TestSelectiveBookmarksLayouts...`、`TestSelectiveIconsAndConfig...`；e2e 配置保持 `p632-selective.local` | PASS |
| 6 | 数据库依赖正确 | `TestRestoreContentScopeDependencies`；e2e preview 的 `requested/selected` | PASS |
| 7 | 恢复前快照自动创建 | `TestRestoreAllSuccess...`；e2e 快照 `ready` 176128 bytes | PASS |
| 8 | 快照创建失败禁止恢复 | `TestRestoreSnapshotFailurePreventsWrites` | PASS |
| 9 | 恢复中第二次请求被拒绝 | `TestRestoreSecondRequestAndBackupAreRejectedWhileRunning`；HTTP 并发测试 | PASS |
| 10 | 人为制造数据库写入失败，验证自动回滚 | `TestRestoreRealDatabaseConstraintFailureRollsBack`；e2e 真实 SQLite 触发器 | PASS |
| 11 | 图标文件写入失败，验证自动回滚 | `TestRestoreDatabaseAndIconFailuresRollBack/icons` | PASS |
| 12 | 恢复后完整性检查失败，验证自动回滚 | `TestRestoreDatabaseAndIconFailuresRollBack/verify` | PASS |
| 13 | 回滚成功后数据库、图标、配置恢复原状态 | 三个失败子测试；e2e `after-rollback.json` | PASS |
| 14 | 回滚失败保留快照并进入 `rollback_failed` | `TestRestoreRollbackFailureKeepsSnapshotAndWork` | PASS |
| 15 | 恢复期间不能启动备份或另一恢复 | `TestRestoreSecondRequestAndBackupAreRejectedWhileRunning` | PASS |
| 16 | 未经管理员授权不能执行恢复 | `TestRestoreExecutionAdminOnlyAndPersistedStatus` 访客 401 | PASS |
| 17 | 任务状态在容器重启后仍可查询 | `TestRestoreTaskSurvivesManagerRestart`；本地进程真实重启 `restart-check` | PASS |
| 18 | 原始备份恢复前后 SHA-256 不变 | `TestRestoreAllSuccess...`；e2e 三阶段 SHA 一致 | PASS |
| 19 | 失败不影响首页、书签、Docker 只读、健康检查 | `TestRestoreFailureKeepsReadsHealthAndSession`；e2e `/health` 200 | PASS |
| 20 | 管理员凭据、会话不被历史备份覆盖 | `TestRestoreAllSuccess...` 密码/会话哈希断言 | PASS |

## 3. 真实端到端数据

### 3.1 阶段数据

| 阶段 | 书签名 | router 配置 | 触发器 | 原始归档 SHA-256 |
| --- | --- | --- | --- | --- |
| 备份后 | `P632 Smoke Bookmark` | `router.local` | 无 | `6043ede15958…` |
| `all` 恢复后 | `P632 Smoke Bookmark` | `router.local` | 无 | `6043ede15958…` |
| `bookmarks_layouts` 恢复后 | `P632 Smoke Bookmark` | `p632-selective.local` | 无 | `6043ede15958…` |
| 真实失败回滚后 | `P632 Rollback Anchor` | `p632-selective.local` | `p632_real_write_failure` | `6043ede15958…` |

结论：`all` 把书签与配置都恢复到备份状态；`bookmarks_layouts` 只收回书签与布局，未选择的配置保持恢复前值；失败回滚把书签、布局、配置恢复到快照状态。

### 3.2 任务与快照

| 场景 | 任务 ID | 状态 | 回滚 | 快照 | 大小 |
| --- | --- | --- | --- | --- | --- |
| 全部恢复 | `restore-20261129T015227Z-24afe63f` | `succeeded` | `not_needed` | `ready` | 176128 |
| 选择性恢复 | `restore-20261129T015228Z-c852ec6c` | `succeeded` | `not_needed` | `ready` | 176128 |
| 真实失败回滚 | `restore-20261129T015228Z-9d76f4a7` | `failed` | `success` | `ready` | 176128 |

原始备份：`20261129T015227Z-9a3becbd`，SHA-256：

```text
6043ede1595893a29822481c27d10d40a0cca61197ae34ce401b06e68fe3cb09
```

### 3.3 真实失败原因

```text
数据库恢复失败：复制 bookmarks 表失败：constraint failed: p632 real restore write failure (1811)
回滚结果：已自动回滚；已回滚到恢复前快照
```

该失败由测试在宿主机 SQLite 中创建 `BEFORE INSERT` 触发器产生，不是 mock 返回值。

## 4. 页面与视觉验证

- 桌面浏览器视口 1920×993（截图像素 1800×931）：浅色成功、深色失败回滚、AUTO 二次确认。
- 移动 CSS 视口 390×844（截图像素 780×1688，DPR 2）：浅色二次确认、深色成功、AUTO 失败回滚。
- 三种主题均使用同一套状态标签、快照信息与结果区域。
- 执行中按钮禁用、二次确认 checkbox 未勾选时执行按钮禁用。
- 刷新页面后恢复任务仍从 API 拉取并显示。

截图见 [`screenshots/`](screenshots/)。

## 5. 数据文件

- 本地真实触发器回滚对比：[`evidence/after-rollback.json`](evidence/after-rollback.json)、[`evidence/before-rollback.json`](evidence/before-rollback.json)。
- 全新实例端到端：[`evidence/local-e2e/`](evidence/local-e2e/)。
- 重启后任务状态：[`evidence/local-e2e/restart-status.json`](evidence/local-e2e/restart-status.json)。
