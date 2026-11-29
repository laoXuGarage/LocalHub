# P6.3.2-R1 中断恢复状态矩阵与人工抢救策略

批次：P6.3.2-R1
名称：Interrupted Restore Recovery Hardening｜中断恢复安全加固
功能代码提交：`22c630b3732dfe912201e8781be2f249946abda1`
测试日期：2026-11-29
环境：Linux / Go 1.23 / SQLite schema 11

## 1. 修正前缺陷

P6.3.2 已经具备启动时 `recoverInterruptedRestores`，但旧逻辑存在两个问题：

1. 对所有非终态任务一律先加载恢复前快照；快照不可用时直接标记 `failed + not_needed`。
2. 对 `validating / snapshotting / ready` 等尚未写入的状态也尝试快照回滚，状态语义不准确。

第 1 点会把“可能已经写过数据库或图标、但快照又不可用”的现场伪装成普通恢复失败，既没有进入 `rollback_failed`，也没有明确要求保留人工抢救证据。本次 R1 按“是否可能已经写入”拆分处理，并增加真实子进程中断测试。

## 2. 启动收尾状态矩阵

服务启动时扫描所有非终态恢复任务。状态判断以“是否可能已经发生正式数据写入”为唯一分界：

| 中断状态 | 是否可能已写入 | 启动时动作 | 任务终态 | 快照状态 | 工作区/快照保留 |
| --- | --- | --- | --- | --- | --- |
| `idle` | 否 | 直接标记失败，记录“未进入数据写入” | `failed` | 无快照则无；有快照记录则标 `failed` | 不主动删除 |
| `validating` | 否 | 直接标记失败，记录校验阶段中断 | `failed` | 若已登记 `creating`，标 `failed` | 不主动删除 |
| `snapshotting` | 否 | 直接标记失败；快照未确认，禁止使用 | `failed` | 标 `failed` | 保留 `restore-snapshots` 中已有文件 |
| `ready` | 否 | 直接标记失败；快照已就绪但未开始写入 | `failed` | 保持 `ready` | 保留快照 |
| `restoring` | 是，可能已写数据库或图标 | 校验快照；按原始 `selected` 选择性回滚 | 成功 `failed + success`；失败 `rollback_failed + failed` | 成功保持 `ready`；失败标 `failed` | 成功保留快照；失败保留快照与 `restore-work` |
| `verifying` | 是，数据写入已完成，最终验证未完成 | 同上 | 同上 | 同上 | 同上 |
| `rolling_back` | 是，上次回滚可能已部分执行 | 同上，重新执行选择性回滚 | 同上 | 同上 | 同上 |
| 未知非终态 | 按“是”处理 | 校验快照并回滚；无法确认则进入回滚失败 | `failed` 或 `rollback_failed` | 按结果 | 保留现场 |

机器可读矩阵：[`evidence/r1-e2e/state-matrix.json`](evidence/r1-e2e/state-matrix.json)。

四类终态 `succeeded / failed / rollback_failed` 不进入启动收尾。

## 3. 快照不可用的处理

对 `restoring / verifying / rolling_back` 以及未知非终态，启动收尾必须加载并校验恢复前快照：

- 快照元数据必须存在且 `state=ready`。
- 目录 `<dataDir>/restore-snapshots/<taskID>/` 必须存在。
- `manifest.json` 必须可读、格式和 `task_id` 正确。
- 数据库文件与 manifest 的 `size`、`sha256` 必须一致。
- 图标条目必须路径合法、大小与 SHA-256 一致。
- 整个 manifest 的 SHA-256 与 `restore_snapshots.sha256` 必须一致。

任一项失败时：

| 失败类型 | 任务状态 | `rollback_status` | 快照记录 | 现场 |
| --- | --- | --- | --- | --- |
| 快照目录/清单缺失 | `rollback_failed` | `failed` | `failed` | 保留 `restore-snapshots/`、`restore-work/` |
| 快照数据库损坏 | `rollback_failed` | `failed` | `failed` | 保留所有文件 |
| manifest SHA 与实际不符 | `rollback_failed` | `failed` | `failed` | 保留所有文件 |
| 快照不可读 | `rollback_failed` | `failed` | `failed` | 保留所有文件 |
| 原始 `selected` 缺失或非法 | `rollback_failed` | `failed` | 按查询结果 | 保留现场 |

不得把这类任务标记为普通 `failed + not_needed`，也不得伪造“已回滚”。任务 `error` 明确写出快照不可用原因；快照 `error` 同时记录“服务启动时恢复前快照不可用”。

## 4. 快照有效时的自动回滚

自动回滚沿用 P6.3.2 的选择性恢复逻辑，不做整库覆盖：

1. 校验快照 `manifest`、数据库文件、图标目录和整体 SHA-256。
2. 读取任务原始 `selected`，拒绝空值、未知值和只有 `database` 的非法组合。
3. 仅复制 `selectedRestoreTables(selected)` 返回的表，固定顺序 `bookmarks → bookmark_layouts → network_targets`。
4. 只有选择 `icons` 或 `all` 时才原子替换 `icons/`。
5. 回滚后执行：

   - `PRAGMA integrity_check = ok`。
   - `PRAGMA foreign_key_check` 无行。
   - 选中表逐表指纹等于恢复前快照。
   - 未选中表逐表指纹等于恢复前快照。
   - 当前书签引用的图标文件存在。
   - 实际图标目录指纹等于快照 manifest 的图标集合。

6. 全部通过：任务 `failed`、`rollback_status=success`，保留快照。
7. 任一步失败：任务 `rollback_failed`、`rollback_status=failed`，保留快照与工作区。

## 5. 启动期间写保护

`NewManager` 启动时先在后台持有 `restoreMu` 与 `dataMu`，再扫描和收尾：

- 收尾完成前，新的备份、恢复执行和恢复预览都被拒绝：

  - 备份 `Start`：`ErrBusy`，HTTP 409。
  - 恢复预览 `PreviewRestore`：`ErrRestoreBusy`，HTTP 409。
  - 恢复执行 `StartRestore`：`ErrRestoreConflict`，HTTP 409。

- 收尾安全完成：释放两把锁，写入入口恢复。
- 收尾不安全（快照不可用、回滚失败、查询/记录失败、异常）：永久保持两把锁，直到人工处理并重启。服务仍可启动 HTTP，健康检查、书签读取、备份概览、恢复任务查询等只读接口可用。
- 不自动删除未完成任务工作区；`rollback_failed` 现场原样保留。

## 6. 真实进程中断测试

测试文件：`internal/backup/restore_recovery_test.go`。

中断方式：子进程 `TestP632R1ProcessHelper` 在指定恢复阶段打印 `P632R1 REAL INTERRUPT` 后执行 `os.Exit(97)`。父测试要求真实退出码必须为 97；随后启动第二个真实子进程 `mode=recover`，重新打开数据库、执行迁移、`NewManager` 并等待启动收尾。不是用函数返回值模拟中断。

| 编号 | 真实中断点 | 中断后状态 | 启动收尾结果 |
| --- | --- | --- | --- |
| 1 | 校验完成、快照开始前 | `validating` | `failed + not_needed` |
| 2 | 快照阶段、快照未确认 | `snapshotting` | `failed + not_needed`，快照标 `failed` |
| 3 | 快照完成、正式写入前 | `ready` | `failed + not_needed` |
| 4 | SQLite 事务写入中 | `restoring` | `failed + success` |
| 5 | 事务提交后、图标替换前 | `restoring` | `failed + success` |
| 6 | 图标目录替换中 | `restoring` | `failed + success` |
| 7 | 数据写入完成、最终验证前 | `verifying` | `failed + success` |
| 8 | 回滚中 | `rolling_back` | `failed + success` |
| 9 | 中断任务快照目录缺失 | `restoring` | `rollback_failed + failed` |
| 10 | 中断任务快照数据库损坏 | `restoring` | `rollback_failed + failed` |
| 11 | 中断任务 manifest SHA 不匹配 | `restoring` | `rollback_failed + failed` |
| 12 | 不安全启动收尾后读取与写门闩 | `rollback_failed` | 备份/预览/恢复均被拒绝，健康、概览、任务读取可用 |
| 13 | 启动收尾期间手动持有两把锁 | `restoring` | 备份/预览/恢复均被拒绝 |
| 14 | 启动收尾完成后 HTTP | 无活动任务 | `/health` 200、`/api/bookmarks` 200 |

测试日志：[`checks/restore-recovery-tests.log`](checks/restore-recovery-tests.log)。

## 7. 恢复前后指纹证据

日志中的 `恢复前后指纹一致 baseline=...` 记录：

- `bookmarks` 行数与 SHA-256。
- `bookmark_layouts` 行数与 SHA-256。
- `network_targets` 行数与 SHA-256。
- `icons` 文件数及每个文件路径与 SHA-256。
- `admin_users.password_hash` 与 `sessions` 数量。

所有成功回滚场景中，恢复后指纹与中断前基线完全一致。`bookmarks_layouts` 场景另外断言未选择的 `network_targets` 与 `icons` 与基线一致。

## 8. 人工抢救策略

`rollback_failed` 表示系统无法证明数据已经回到恢复前状态。此时：

1. 不要删除 `restore-snapshots/<taskID>/`、`restore-work/<taskID>/`、`.icons-restore-old-*` 或原始备份。
2. 不要运行新的备份、恢复或预览；启动门闩已保持写锁。
3. 先记录任务 `error`、`rollback_error`、快照 `error` 和目录清单。
4. 校验快照文件大小与 SHA-256，确认是否还有可用副本。
5. 由项目负责人决定是人工修复、替换快照还是从原始备份重新恢复。
6. 处理完成后重启服务；只有启动收尾确认安全，写入入口才会释放。

## 9. 边界

- 未进入 P6.3.3 或 P7。
- 未改变四种 scope 语义。
- 未修改 P6.1、P6.2 已验收功能。
- 未新增整库覆盖。
- 未删除原始备份或恢复前快照。
