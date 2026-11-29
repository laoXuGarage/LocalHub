# P6.3.2 恢复执行流程

## 1. 完整流程

| 步骤 | 行为 | 失败处理 |
| --- | --- | --- |
| 1 | 管理员选择本地成功备份版本 | 非成功版本不可恢复 |
| 2 | 调用 P6.3.1 完整性、SHA、归档与 schema 兼容性检查 | 校验失败不创建任务、不写入 |
| 3 | 选择 `all/bookmarks_layouts/icons/config` | 非法 scope 返回 400 |
| 4 | 展示主动选择、实际纳入与依赖 | 无内容拒绝 |
| 5 | 管理员勾选确认，前端提交 `confirm=true` 与预览 SHA-256 | 缺失/不一致返回 400 |
| 6 | 创建任务并落库 | 任务落库失败不执行 |
| 7 | 创建恢复前快照并校验 | 快照失败任务 failed，禁止写入 |
| 8 | 再次校验备份归档、快照 manifest 与数据库 | 失败在写入前停止 |
| 9 | 解压到 `restore-work/<taskID>`，校验依赖与范围 | 失败回滚 |
| 10 | 事务内复制所选表；仅 all/icons 原子替换图标 | 失败回滚 |
| 11 | 数据库完整性、表指纹、引用关系、图标指纹、原始备份校验 | 失败回滚 |
| 12 | 记录 succeeded 并保留快照 | 记录失败也回滚 |

## 2. 启动前校验

`StartRestore` 要求：

- `confirm=true`，否则 `ErrRestoreConfirmation`。
- `expected_sha256` 非空且与当前预览一致，否则 `ErrRestoreConfirmation`。
- scope 属于四种合法值。
- `restoreMu.TryLock()` 与 `dataMu.TryLock()` 同时成功；否则 `ErrRestoreConflict`。
- 预览状态 `ready`。
- 至少有一个实际业务内容（`bookmarks/layouts/icons/config`）。

任何一项失败都不会创建恢复任务。

## 3. 快照阶段

1. 状态置 `snapshotting`。
2. `VACUUM INTO` 生成临时数据库快照。
3. 清理 `sessions` 与 `login_attempts`。
4. 复制 `icons/`，计算每个文件大小与 SHA-256。
5. 写 `manifest.json`。
6. 校验临时快照，原子 rename 到 `restore-snapshots/<taskID>`。
7. 再次校验最终目录，登记 `restore_snapshots` 为 `ready`。
8. 状态置 `ready`。

快照完成前，不读取或修改正式业务目录。

## 4. 解压与计划校验

- 归档只解压到 `restore-work/<taskID>`，不直接解压到正式目录。
- 逐条目校验路径、类型、重复项、条目哈希，禁止路径穿越与符号链接。
- `validateRestorePlan` 校验：

  - 备份表结构与当前表结构一致。
  - 书签引用的图标在备份中存在；仅恢复图标时，当前书签引用的图标必须在备份中存在。
  - 恢复图标但未恢复书签时，不覆盖当前书签依赖之外的业务数据。

## 5. 数据库写入

`applySelectedTablesTx`：

1. 在事务外读取当前与备份表列，列不一致拒绝。
2. 开启 SQLite 事务。
3. 对每个所选表执行 `DELETE`，再逐行 `INSERT`。
4. 可选故障注入点位于写入后、提交前。
5. 提交事务。

仅处理 `bookmarks`、`bookmark_layouts`、`network_targets`；其他业务表不进入复制循环。未选中的表不执行任何 SQL 写操作。

## 6. 图标替换

仅 `icons` 或 `all` 选择图标时执行：

1. 当前 `icons/` 先原子 rename 到 `.icons-restore-old-<taskID>-<nanos>`。
2. 临时恢复图标目录 rename 为正式 `icons/`。
3. 任一步失败尝试恢复旧目录，随后回滚。
4. 成功后删除旧目录。

## 7. 恢复后验证

- `PRAGMA integrity_check = ok`。
- `PRAGMA foreign_key_check` 无行。
- 所选表逐表指纹等于备份。
- 未选表逐表指纹等于恢复前快照。
- 当前书签引用的图标文件存在。
- 实际图标目录指纹等于期望图标集合。
- 原始备份归档仍存在、大小与 SHA-256 与备份记录一致。

## 8. 并发与中断

- 恢复与备份共用 `dataMu`，与恢复预览共用 `restoreMu`。
- 恢复期间第二次恢复/手动备份/预览均返回冲突。
- 后台任务不依赖 HTTP 连接；关闭页面或刷新不终止任务。
- 恢复任务状态写入数据库，容器重启后按任务 ID 可查询。
- 当前代码已经具备启动时中断恢复收尾机制，见下一节。

## 9. 启动时中断恢复收尾

`NewManager` 启动时先在后台持有 `restoreMu + dataMu`，再执行 `recoverInterruptedRestores`：

| 任务状态 | 启动动作 |
| --- | --- |
| `idle / validating / snapshotting / ready` | 尚未正式写入：直接 `failed + not_needed`，记录原因；`snapshotting` 的快照标 `failed`，`ready` 快照保持 `ready`。 |
| `restoring / verifying / rolling_back` | 可能已写入：加载并校验恢复前快照；按任务原始 `selected` 选择性回滚。 |
| 快照缺失/损坏/SHA 不匹配/不可读 | `rollback_failed + rollback_status=failed`，保留 `restore-snapshots`、`restore-work` 及现场文件。 |
| 回滚成功 | `failed + rollback_status=success`，保留快照。 |
| 回滚失败 | `rollback_failed + rollback_status=failed`，保留现场。 |

启动收尾完成前，新的备份、恢复和预览分别返回 `ErrBusy / ErrRestoreConflict / ErrRestoreBusy`。收尾不安全时两把锁永久保持，HTTP 健康检查与只读接口仍可用；不删除未完成任务工作区。

## 10. 本地真实执行证据

- `all`：`restore-20261129T015227Z-24afe63f`，`succeeded`。
- `bookmarks_layouts`：`restore-20261129T015228Z-c852ec6c`，`succeeded`，配置保持 `p632-selective.local`。
- 真实触发器失败：`restore-20261129T015228Z-9d76f4a7`，`failed`，回滚 `success`。

见 [`evidence/local-e2e/task-all.json`](evidence/local-e2e/task-all.json)、[`task-bookmarks-layouts.json`](evidence/local-e2e/task-bookmarks-layouts.json)、[`task-rollback.json`](evidence/local-e2e/task-rollback.json)。
