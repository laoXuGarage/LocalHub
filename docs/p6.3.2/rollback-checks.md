# P6.3.2 回滚检查与失败矩阵

## 1. 回滚触发条件

以下任一条件触发 `rolling_back`：

- 解压归档失败。
- 恢复计划/依赖/数据范围校验失败。
- 数据库事务写入或提交失败。
- 图标目录替换失败。
- 恢复后数据库完整性检查失败。
- 恢复后表指纹、引用关系、图标指纹不一致。
- 原始备份完整性检查失败。
- 恢复成功状态无法持久化。
- 恢复执行发生 panic（`recover` 后按失败处理）。

快照创建本身失败时没有可回滚对象，任务直接 `failed`、`rollback_status=not_needed`，不写入正式数据。

## 2. 回滚步骤

1. 任务状态更新为 `rolling_back`，当前步骤 `rollback`。
2. 若本次恢复选择了 `icons`，将快照 `icons/` 复制到独立目录 `restore-work/<taskID>-rollback-icons`，避免回滚过程中覆盖快照源。
3. 用快照数据库执行 `applySelectedTablesTx(..., faultOnCommit=false)`，只恢复本次选中的表；回滚不再触发提交前故障。
4. 若选择了 `icons`，原子替换图标目录为快照图标。
5. 用快照数据库与快照图标执行完整性校验：

   - SQLite `integrity_check` 与 `foreign_key_check`。
   - 所选表指纹与快照一致。
   - 未选表指纹与恢复前快照一致。
   - 书签图标引用完整。
   - 图标目录指纹与快照一致。

6. 回滚成功：任务 `failed`，`rollback_status=success`，`rollback_error=已回滚到恢复前快照`。
7. 回滚失败：任务 `rollback_failed`，`rollback_status=failed`，保留快照、`restore-work` 与错误证据。

## 3. 失败矩阵

| 失败点 | 是否回滚 | 终态 | 快照 | 证据 |
| --- | --- | --- | --- | --- |
| 启动前确认/SHA/scope 不合法 | 否 | 无任务 | 无 | HTTP 400 |
| 预览失败/不兼容 | 否 | 无任务 | 无 | 预览响应 |
| 快照生成失败 | 否 | `failed` | `failed` 元数据 | `TestRestoreSnapshotFailurePreventsWrites` |
| 快照后二次校验失败 | 是 | `failed`（回滚成功） | `ready` | 故障注入 `before_restore`、`verify` |
| 解压/依赖校验失败 | 是 | `failed`（回滚成功） | `ready` | `finishAfterFailure` |
| 数据库事务失败 | 是 | `failed`（回滚成功） | `ready` | `TestRestoreDatabaseAndIconFailuresRollBack/database`、真实触发器 e2e |
| 图标写入失败 | 是 | `failed`（回滚成功） | `ready` | `TestRestoreDatabaseAndIconFailuresRollBack/icons` |
| 恢复后验证失败 | 是 | `failed`（回滚成功） | `ready` | `TestRestoreDatabaseAndIconFailuresRollBack/verify` |
| 回滚本身失败 | 否（进入严重状态） | `rollback_failed` | `ready`，保留 | `TestRestoreRollbackFailureKeepsSnapshotAndWork` |
| 原始备份 SHA 改变 | 是 | `failed`（回滚成功） | `ready` | `verifyOriginalBackup` |

## 4. 回滚状态持久化

| 字段 | 值 |
| --- | --- |
| `state` | `failed` 或 `rollback_failed` |
| `rollback_status` | `success` 或 `failed` |
| `rollback_error` | 成功为“已回滚到恢复前快照”；失败为具体原因 |
| `error` | 原始失败原因 |
| `snapshot.id/state/sha256` | 恢复前快照元数据 |
| `finished_at` | 终态时间 |

`rollback_failed` 不会写成普通 `failed`；前端分别显示“恢复失败，已自动回滚”和“回滚失败”。

## 5. 回滚数据对比

本地真实触发器失败任务 `restore-20261129T015228Z-9d76f4a7`：

| 数据 | 恢复前快照 | 回滚后 | 结果 |
| --- | --- | --- | --- |
| 书签名 | `P632 Rollback Anchor` | `P632 Rollback Anchor` | 一致 |
| 桌面布局 | `large @0` | `large @0` | 一致 |
| 移动布局 | `small @0` | `small @0` | 一致 |
| router 配置 | `p632-selective.local` | `p632-selective.local` | 未选择，保持一致 |
| 故障触发器 | `p632_real_write_failure` | `p632_real_write_failure` | 快照保留 |
| 原始归档 SHA-256 | `6043ede…cb09` | `6043ede…cb09` | 不变 |
| 任务状态 | — | `failed / rollback success` | 符合 |

证据：[`evidence/local-e2e/after-rollback.json`](evidence/local-e2e/after-rollback.json)、[`before.json`](evidence/local-e2e/before.json)、[`task-rollback.json`](evidence/local-e2e/task-rollback.json)。

## 6. 人工抢救保留

回滚失败时：

- 不删除 `restore-snapshots/<taskID>/`。
- 不删除 `restore-work/<taskID>/`。
- 不删除可能用于人工核对的恢复前快照。
- 错误原因写入任务表，并在前端显示。
- 日志只记录任务 ID、阶段与错误文本，不记录密码、会话 token、WebDAV 密钥。
