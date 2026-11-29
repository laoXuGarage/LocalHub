# P6.3.2 功能清单：恢复执行与失败回滚

批次：P6.3.2
实现日期：2026-11-29
功能代码提交：`5e5ebc30cf4948c533f67eb3df883ea336e6619e`
P6.3.2-R1 修正提交：`22c630b3732dfe912201e8781be2f249946abda1`

| 编号 | 功能 | 状态 | 实现位置 | 验收方式 |
| --- | --- | --- | --- | --- |
| F01 | 管理员选择本地成功备份版本并执行恢复 | 已完成 | `internal/backup/restore_exec.go`、`internal/approle/backup_http.go` | `TestRestoreAllSuccessSnapshotAndCredentialIsolation`、本地 e2e |
| F02 | 恢复前调用 P6.3.1 完整性与兼容性检查 | 已完成 | `restore_exec.go` 的 `validateBackupForExecution` | `TestRestoreAllSuccess...`、失败注入测试 |
| F03 | 选择 `all/bookmarks_layouts/icons/config` | 已完成 | `restore_task.go`、`restore.go` | 恢复测试、API e2e |
| F04 | 展示主动选择、实际纳入与依赖 | 已完成 | `BackupSheet.tsx`、`backup.ts` | 桌面/移动截图、R1 预览测试 |
| F05 | 管理员二次确认，未确认拒绝执行 | 已完成 | `StartRestore`、`BackupSheet.tsx` | `TestRestoreRejectsMissingConfirmationAndNoContent`、`TestRestoreExecutionAdminOnlyAndPersistedStatus` |
| F06 | 执行前自动创建恢复前快照 | 已完成 | `createRestoreSnapshot` | `TestRestoreAllSuccess...`、e2e `task-all.json` |
| F07 | 快照使用 VACUUM INTO 一致性机制 | 已完成 | `createRestoreSnapshot` | 代码检查、快照 `PRAGMA integrity_check` |
| F08 | 快照包含数据库、图标和清单，不含会话 | 已完成 | `createRestoreSnapshot`、`sanitizeSnapshot` | `TestRestoreAllSuccess...` 会话/密码断言 |
| F09 | 快照独立 ID、时间、大小、SHA-256、状态 | 已完成 | `restore_snapshots` 表、`manifest.json` | e2e 快照 JSON、UI 截图 |
| F10 | 快照失败禁止恢复 | 已完成 | `runRestore` 的 snapshot 阶段 | `TestRestoreSnapshotFailurePreventsWrites` |
| F11 | 快照不被普通备份保留策略清理 | 已完成 | `restore-snapshots/` 独立目录、`cleanupRetention` 只处理 `backups/` | `TestRestoreSnapshotSurvivesBackupRetention` |
| F12 | 数据库按表选择性复制，不整库替换 | 已完成 | `applySelectedTablesTx`、`selectedRestoreTables` | `TestSelectiveBookmarksLayouts...`、`TestSelectiveIconsAndConfig...` |
| F13 | 书签与布局恢复自动包含数据库，不覆盖配置与图标 | 已完成 | `bookmarks_layouts` 映射 | `TestSelectiveBookmarksLayoutsPreservesConfigAndIcons` |
| F14 | 图标独立恢复，不改数据库与其他业务数据 | 已完成 | `replaceIcons` | `TestSelectiveIconsAndConfigPreserveBusinessData` |
| F15 | 必要配置恢复自动包含数据库，不覆盖书签/布局/图标 | 已完成 | `config` 映射 | `TestSelectiveIconsAndConfigPreserveBusinessData` |
| F16 | 恢复期间禁止第二次恢复与备份 | 已完成 | `restoreMu`、`dataMu`、`ErrRestoreConflict` | `TestRestoreSecondRequestAndBackupAreRejectedWhileRunning`、HTTP 测试 |
| F17 | 数据库/图标/校验失败自动回滚 | 已完成 | `finishAfterFailure`、`rollbackRestore` | `TestRestoreDatabaseAndIconFailuresRollBack`、真实触发器测试 |
| F18 | 回滚成功后恢复数据库、图标、配置原状态 | 已完成 | `rollbackRestore` | 三个失败子测试、e2e `after-rollback.json` |
| F19 | 回滚失败进入 `rollback_failed` 并保留证据 | 已完成 | `terminalForRollback`、工作区保留 | `TestRestoreRollbackFailureKeepsSnapshotAndWork` |
| F20 | 恢复后数据库/文件/引用完整性检查 | 已完成 | `verifyAfterRestore`、`verifyRestoredState` | 全部成功测试、verify 故障回滚测试 |
| F21 | 原始备份归档恢复前后不变 | 已完成 | 只读备份、`verifyOriginalBackup` | e2e 前后 SHA-256、`TestRestoreAllSuccess...` |
| F22 | 恢复任务状态持久化 | 已完成 | `restore_tasks` 表、`restore_task.go` | `TestRestoreTaskSurvivesManagerRestart`、容器重启查询 |
| F23 | 页面刷新/重新登录后按任务 ID 查询 | 已完成 | `GET /api/admin/backup/restores/{id}`、前端轮询 | `TestRestoreExecutionAdminOnlyAndPersistedStatus` |
| F24 | 执行期间禁用重复提交 | 已完成 | `BackupSheet.tsx` `disabled={...}` | 源码检查、截图 |
| F25 | 显示成功、失败、回滚中、回滚成功、回滚失败 | 已完成 | `restoreTaskStateLabel/Tone`、任务面板 | 前端状态测试、截图 |
| F26 | 显示开始/完成时间、当前步骤、失败原因、快照 ID | 已完成 | 任务面板 | 成功/回滚截图 |
| F27 | 管理员会话强制鉴权，访客不可见 | 已完成 | admin 路由、HTTP 测试 | `TestRestoreExecutionAdminOnlyAndPersistedStatus` |
| F28 | 失败不影响首页、书签、Docker 只读状态、健康检查 | 已完成 | 失败路径不关闭服务 | `TestRestoreFailureKeepsReadsHealthAndSession`、e2e health |
| F29 | 不覆盖当前管理员凭据和会话 | 已完成 | 保留表清单、表指纹校验 | `TestRestoreAllSuccess...` 密码/会话哈希断言 |
| F30 | 桌面/移动及 AUTO/LIGHT/DARK 一致 | 已完成 | 响应式 CSS、主题变量 | 6 张截图 |
| F31 | 启动扫描所有非终态恢复任务 | 已完成 | `recoverInterruptedRestores`、`ActiveRestoreTasks` | `TestP632R1*` |
| F32 | 区分尚未写入与可能已写入 | 已完成 | `restoreStateMayWrite`、`restoreStateReason` | 启动状态矩阵、真实中断测试 |
| F33 | 快照不可用进入 `rollback_failed` 并保留现场 | 已完成 | `loadRestoreSnapshot` 失败分支、`FailRestoreSnapshot` | `TestP632R1InvalidSnapshotBecomesRollbackFailed` |
| F34 | 快照有效时按原始 selected 自动选择性回滚 | 已完成 | `rollbackRestore`、`validRecoverySelected` | 6 个真实写入阶段中断测试 |
| F35 | 收尾完成前拒绝备份/恢复/预览 | 已完成 | 启动时持有 `restoreMu + dataMu` | `TestP632R1RecoveryGateRejectsWrites`、`TestP632R1UnsafeStartup...` |
| F36 | 收尾完成后健康检查与只读接口可用 | 已完成 | HTTP 只读路由不等待写锁 | `TestP632R1StartupRecoveryHealthAndBookmarks` |

## 非目标

- WebDAV 远程备份直接下载恢复。
- 修改 P6.1 本地备份策略或备份格式。
- 修改 P6.2 WebDAV 上传、重试和远程状态。
- 自动定期恢复、多用户、公开注册。
- 修改 Docker 只读权限边界。
- 无关 UI 重构。
- 删除原始备份或恢复前快照。
