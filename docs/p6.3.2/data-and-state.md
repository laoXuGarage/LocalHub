# P6.3.2 数据结构与状态：恢复执行

## 1. 数据库迁移

`internal/db/migrations/0011_restore_execution.sql`，schema `10 → 11`。

### restore_snapshots

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `id` | TEXT PK | `snapshot-<taskID>` |
| `task_id` | TEXT UNIQUE | 所属恢复任务 |
| `state` | TEXT | `creating / ready / failed` |
| `created_at` | TEXT | 创建时间 UTC |
| `verified_at` | TEXT | 校验通过时间 |
| `size_bytes` | INTEGER | 数据库 + 图标 + 清单字节 |
| `sha256` | TEXT | manifest 的 SHA-256 |
| `file_count` | INTEGER | 数据库 1 + 图标数 |
| `error` | TEXT | 快照失败原因 |

### restore_tasks

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `id` | TEXT PK | `restore-<timestamp>-<hex>` |
| `backup_run_id` | TEXT | 本地备份版本 ID |
| `scope` | TEXT | `all / bookmarks_layouts / icons / config` |
| `state` | TEXT | 10 个恢复状态之一 |
| `requested` | TEXT JSON | 管理员主动选择内容 |
| `selected` | TEXT JSON | 实际纳入内容（含依赖） |
| `current_step` | TEXT | `validation / snapshot / database / icons / verify / rollback / done` |
| `error` | TEXT | 失败原因，最长 500 字符 |
| `rollback_status` | TEXT | `'' / not_needed / success / failed` |
| `rollback_error` | TEXT | 回滚失败原因，最长 500 字符 |
| `snapshot_id` | TEXT | 恢复前快照 ID |
| `started_at` | TEXT | 开始时间 |
| `finished_at` | TEXT | 终态时间 |
| `created_at` | TEXT | 创建时间 |

## 2. 状态机

```text
idle
 └─ validating
      ├─ snapshotting
      │    ├─ ready
      │    │    ├─ restoring
      │    │    │    ├─ verifying
      │    │    │    │    ├─ succeeded
      │    │    │    │    └─ rolling_back → failed | rollback_failed
      │    │    │    └─ rolling_back → failed | rollback_failed
      │    │    └─ failed（校验/快照失败，无需回滚）
      │    └─ failed（快照失败）
      └─ failed
```

终态仅为 `succeeded / failed / rollback_failed`。`UpdateRestoreTaskProgress` 拒绝对终态更新，避免迟到状态覆盖结果。

## 3. 恢复状态语义

| 状态 | 语义 |
| --- | --- |
| `idle` | 任务已登记，尚未开始（预留） |
| `validating` | 校验归档、scope、SHA 与任务参数 |
| `snapshotting` | 正在生成恢复前快照 |
| `ready` | 快照已生成并通过完整性检查，准备写入 |
| `restoring` | 解压、复制表、替换图标 |
| `verifying` | 恢复后数据库/文件/引用完整性检查 |
| `rolling_back` | 已发生失败，正在按快照回滚 |
| `succeeded` | 写入与验证全部通过 |
| `failed` | 恢复失败；回滚成功或无需回滚 |
| `rollback_failed` | 恢复失败且回滚也失败，必须人工介入 |

## 4. 快照目录与清单

```text
<dataDir>/restore-snapshots/<taskID>/
├── manifest.json
├── localhub.db
└── icons/
    └── <icon file>
```

`manifest.json`：

```json
{
  "format": "localhub-restore-snapshot-v1",
  "task_id": "restore-...",
  "created_at": "2026-11-29T...Z",
  "database": {"path": "localhub.db", "size": 143360, "sha256": "..."},
  "icons": [{"path": "icons/1-test.png", "size": 8, "sha256": "..."}],
  "total_bytes": 176128,
  "file_count": 1
}
```

快照 `sha256` 是 manifest 字节的 SHA-256；大小与文件数来自 manifest + 实际数据库/图标。快照写入 `.tmp-<taskID>`，校验后原子 rename，最终目录再次校验。

## 5. 恢复工作区

| 路径 | 用途 | 清理 |
| --- | --- | --- |
| `<dataDir>/restore-work/<taskID>/` | 解压归档、临时数据库与图标 | 正常任务成功或回滚成功后清理；回滚失败保留；启动收尾不主动删除 |
| `<dataDir>/restore-work/<taskID>-rollback-icons/` | 回滚图标临时副本 | 回滚结束清理 |
| `<dataDir>/icons/.icons-restore-old-<taskID>-<nanos>` | 旧图标暂存，原子替换 | 替换成功后清理 |

## 6. 内容范围与表映射

| scope | requested | selected | 数据表/文件 |
| --- | --- | --- | --- |
| `all` | 实际可用内容 | requested + database | 全部可用 |
| `bookmarks_layouts` | 可用书签/布局 | database + 可用书签/布局 | `bookmarks`、`bookmark_layouts` |
| `icons` | 可用图标 | icons | `icons/` |
| `config` | 可用配置 | database + config | `network_targets` |

`selectedRestoreTables` 只返回 `bookmarks`、`bookmark_layouts`、`network_targets`，因此不会整库复制。

保留不变的表：

```text
admin_users, sessions, login_attempts,
backup_settings, backup_runs, backup_webdav_settings,
network_probe_results, schema_migrations,
restore_tasks, restore_snapshots
```

## 7. API 状态与持久化

- `POST /api/admin/backup/runs/{id}/restore`：`202` + 任务；未确认/错误 SHA/非法 scope/冲突分别为 `400/400/400/409`。
- `GET /api/admin/backup/restores`：最近任务，含 `snapshot` 元数据。
- `GET /api/admin/backup/restores/{id}`：任务详情。

所有状态来自 SQLite，不保存在前端内存。页面刷新、重新登录、进程重启后，按任务 ID 仍可查询终态。

## 8. 数据不变边界

- 原始备份归档只读，恢复前后 SHA-256 不变。
- 未选中的表按恢复前快照逐表指纹校验，必须完全一致。
- 未选中的图标文件按恢复前快照指纹校验，必须完全一致。
- 管理员密码哈希、会话 token 哈希不恢复、不覆盖。
- 快照不包含 `sessions`、`login_attempts`、明文密码或会话秘密。

## 9. 启动时中断恢复

服务启动时扫描 `state NOT IN ('succeeded','failed','rollback_failed')` 的任务：

| 中断状态 | 判定 | 结果 |
| --- | --- | --- |
| `idle / validating` | 尚未写入 | `failed + not_needed` |
| `snapshotting` | 快照未确认完成 | `failed + not_needed`；快照标 `failed` |
| `ready` | 快照已就绪、未写入 | `failed + not_needed`；快照保持 `ready` |
| `restoring / verifying / rolling_back` | 可能已写数据库或图标 | 校验快照并选择性回滚；成功 `failed + success`，失败 `rollback_failed + failed` |
| 快照缺失/损坏/SHA 不匹配/不可读 | 无法确认现场 | `rollback_failed + failed`，保留现场 |
| 未知非终态 | 按可能已写处理 | 校验快照并回滚；无法确认则 `rollback_failed` |

启动收尾使用 `restoreMu + dataMu` 双重锁：完成前拒绝新的备份、恢复和预览；不安全收尾时永久保持写锁。完整矩阵与人工抢救策略见 [`interrupted-recovery.md`](interrupted-recovery.md)。
