# P6.3.2 测试记录与数据对比

功能代码提交：`5e5ebc30cf4948c533f67eb3df883ea336e6619e`
P6.3.2-R1 修正提交：`22c630b3732dfe912201e8781be2f249946abda1`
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

## 6. P6.3.2-R1 真实验收

R1 全部使用真实子进程中断：`TestP632R1ProcessHelper` 在指定阶段打印 `P632R1 REAL INTERRUPT` 后 `os.Exit(97)`；父测试要求真实退出码 97，再启动第二个真实子进程重新打开数据库并执行启动收尾。不是 mock 返回值。

| 编号 | 要求 | 测试 | 结果 | 证据 |
| --- | --- | --- | --- | --- |
| 1 | 快照完成后、正式写入前中断 | `TestP632R1RealProcessInterrupts/after_snapshot_before_write` | PASS | `failed + not_needed`，快照 `ready` |
| 2 | SQLite 事务写入期间中断 | `.../transaction_in_progress` | PASS | `failed + success`，指纹回到基线 |
| 3 | 事务提交后、图标替换前中断 | `.../after_commit_before_icons` | PASS | `failed + success` |
| 4 | 图标目录替换过程中中断 | `.../icons_swap_in_progress` | PASS | `failed + success`，图标指纹回到基线 |
| 5 | 数据写入完成、最终验证前中断 | `.../before_final_verify` | PASS | `failed + success` |
| 6 | 回滚过程中中断，再次启动继续收尾 | `.../rollback_interrupted` | PASS | 原任务先 `verify` 失败，回滚中 `os.Exit(97)`；重启后 `failed + success` |
| 7 | 中断任务快照缺失 | `TestP632R1InvalidSnapshotBecomesRollbackFailed/missing` | PASS | `rollback_failed + failed`，快照 `failed`，工作区保留 |
| 8 | 快照损坏或 SHA 不一致 | `.../corrupted_database`、`.../manifest_sha_mismatch` | PASS | 均 `rollback_failed + failed`，错误为“快照数据库哈希不一致” |
| 9 | 快照有效时启动自动回滚成功 | 所有 `restoring/verifying/rolling_back` 子测试 | PASS | `failed + rollback success`，快照保留 |
| 10 | 未选中表、图标、配置保持不变 | `transaction_in_progress`（`bookmarks_layouts`）；全量指纹 | PASS | `network_targets`、`icons`、`admin_users`、`sessions` 与基线一致 |
| 11 | 收尾完成前拒绝备份/恢复/预览 | `TestP632R1UnsafeStartupKeepsGateAndReads`、`TestP632R1RecoveryGateRejectsWrites` | PASS | 分别返回 `ErrBusy / ErrRestoreBusy / ErrRestoreConflict` |
| 12 | 收尾完成后健康检查与书签读取正常 | `TestP632R1StartupRecoveryHealthAndBookmarks` | PASS | `/health` 200、`/api/bookmarks` 200 |

补充矩阵用例：

- `before_snapshot`：`validating` 中断，`failed + not_needed`，快照未生成。
- `during_snapshot`：`snapshotting` 中断，`failed + not_needed`，快照记录标 `failed`。

R1 自动化命令与日志：

```text
gofmt -l .                                     无输出
go vet ./...                                   通过
go test ./... -count=1                         全部包通过
go test ./internal/backup -run 'TestP632R1' -v  5 个顶层测试 PASS
go test ./internal/approle -run 'TestRestore|TestP632R1' -v  全部 PASS
CI Run 46217077251：Go、前端、P5.4、P6.1、P6.2、P6.3.1、P6.3.1-R1、P6.3.2 共 9 Job success；p632 内 R1 真实中断与 e2e 全部 PASS
```

证据：[`checks/restore-recovery-tests.log`](checks/restore-recovery-tests.log)、[`checks/restore-backup-tests-r1.log`](checks/restore-backup-tests-r1.log)、[`checks/restore-http-tests-r1.log`](checks/restore-http-tests-r1.log)、[`checks/go-test-r1.txt`](checks/go-test-r1.txt)。

### 6.1 恢复前后指纹

日志逐场景记录 `bookmarks`、`bookmark_layouts`、`network_targets` 的行数与 SHA-256，以及图标文件逐个 SHA-256、管理员密码哈希、会话数量。例如 `transaction_in_progress` 的中断前基线与启动收尾后完全一致：

```text
bookmarks=2/<sha256>
bookmark_layouts=2/<sha256>
network_targets=3/<sha256>
icons=2[icons/1-test.png:<sha256>;icons/2-test.png:<sha256>]
admin=<password_hash>
sessions=1
```

完整原始值见 [`checks/restore-recovery-tests.log`](checks/restore-recovery-tests.log) 的“恢复前后指纹一致 baseline=...”行。

### 6.2 本地真实 HTTP 端到端

在本地原生服务上重新执行 P6.3.2 e2e：

- 备份：`20261129T023411Z-37a5ed1a`
- `all`：`restore-20261129T023411Z-b3826bbd`，`succeeded`
- `bookmarks_layouts`：`restore-20261129T023412Z-837c9414`，`succeeded`
- 真实触发器失败回滚：`restore-20261129T023412Z-8e4a4dd7`，`failed + success`
- 进程重启后 3 个终态任务可查。

证据：[`checks/e2e-r1.log`](checks/e2e-r1.log)、[`checks/restart-r1.log`](checks/restart-r1.log)、[`evidence/r1-e2e/`](evidence/r1-e2e/)。
