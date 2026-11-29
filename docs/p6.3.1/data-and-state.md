# P6.3.1 数据结构与状态说明

> **R1 修正**：本文件保留 P6.3.1 首次交付行为；可用性与 scope 依赖已由 P6.3.1-R1 修正，验收以 [`../p6.3.1-r1-report.md`](../p6.3.1-r1-report.md) 为准。

## 1. 恢复源

恢复源直接复用 P6.1 `backup_runs` 记录，不新增数据表，不新增保存恢复选择的持久化表。

允许进入预览的版本必须同时满足：

1. `status = success`。
2. `file_name` 等于按 `id` 计算出的规范文件名。
3. 文件位于配置的本地备份目录内。
4. 文件实际存在、非空且大小不超过 8 GiB。
5. 文件大小等于记录 `size_bytes`。
6. 文件整体 SHA-256 等于记录 `sha256`。

失败记录、文件缺失、文件名异常、路径逃逸版本均拒绝进入检查流程。

## 2. 接口

`POST /api/admin/backup/runs/{id}/restore-preview`

请求体可省略，默认为：

```json
{"scope":"all"}
```

`scope` 枚举：

| 值 | 含义 |
| --- | --- |
| `all` | 全部可用内容 |
| `bookmarks_layouts` | 书签与桌面/移动布局 |
| `icons` | 仅图标文件 |
| `config` | 仅必要业务配置 |

成功响应统一为 HTTP 200，`state` 可能是 `ready`、`incompatible`、`corrupted` 或 `failed`。HTTP 非 200 仅用于版本不存在、失败版本、非法 scope、并发冲突及内部异常。

| HTTP | `error` | 含义 |
| --- | --- | --- |
| 401 | `unauthorized` | 非管理员或未登录 |
| 404 | `backup_run_not_found` | 备份版本不存在 |
| 409 | `backup_not_restorable` | 备份状态不是 success 或不可恢复 |
| 409 | `restore_busy` | 已有恢复预览正在检查 |
| 400 | `invalid_restore_scope` | scope 不在枚举内 |
| 500 | `internal_error` | 预览过程内部异常 |

## 3. 响应结构

核心字段：

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `state` | string | 恢复预览状态 |
| `scope` | string | 本次选择 |
| `run_id` | string | 备份版本 ID |
| `file_name` | string | 归档文件名 |
| `backup_time` | string | 备份时间，UTC |
| `size_bytes` | integer | 归档字节数 |
| `sha256` | string | 记录中的归档哈希 |
| `sha256_ok` | boolean | 整体哈希是否一致 |
| `archive_ok` | boolean | TAR/GZIP 结构与清单是否通过 |
| `database_ok` | boolean | SQLite 完整性是否通过 |
| `format` | string | 备份格式，应为 `localhub-backup-v1` |
| `schema_version` | integer | 归档清单 schema |
| `current_schema_version` | integer | 当前程序 schema |
| `compatibility` | string | `compatible/upgradeable/incompatible/corrupted` |
| `bookmark_count` | integer | 备份内书签数 |
| `icon_count` | integer | 备份内图标数 |
| `layouts` | object | `desktop/mobile/total` |
| `content` | array | 可恢复内容 |
| `selected` | array | 当前 scope 实际选中的内容 key |
| `excluded` | array | 明确不包含的敏感内容 |
| `checks` | array | 逐项检查结果 |
| `message` | string | 面向管理员的结论 |
| `inspected_at` | string | 检查完成时间，UTC |

`content` 项：

| 字段 | 说明 |
| --- | --- |
| `key` | `database/bookmarks/layouts/icons/config` |
| `label` | 中文名称 |
| `available` | 归档中是否有可用内容 |
| `count` | 数量 |
| `detail` | 说明 |
| `requires` | 依赖项；当前书签、布局、配置依赖 `database` |
| `independent` | 是否可独立恢复 |

## 4. 内容依赖

| 内容 | 独立恢复 | 依赖 |
| --- | --- | --- |
| SQLite 数据库 | 是 | 无 |
| 书签数据 | 否 | SQLite 数据库 |
| 桌面与移动布局 | 否 | SQLite 数据库 |
| 图标文件 | 是 | 无 |
| 必要业务配置 | 否 | SQLite 数据库 |

本批不拆分 SQLite 表，也不提供“只恢复书签但不恢复数据库”的虚假选项。

## 5. 状态机

```text
idle（前端未选择备份）
  ↓ 选择成功版本并点击恢复预览
inspecting（请求进行中）
  ├─ 检查通过 → ready
  ├─ 格式/schema 不兼容 → incompatible
  ├─ 文件/结构/SQLite/路径失败 → corrupted
  └─ 临时目录或内部异常 → failed
```

状态语义：

| 状态 | 含义 | 可否进入后续恢复确认 |
| --- | --- | --- |
| `idle` | 尚未选择备份 | 否 |
| `inspecting` | 正在检查 | 否 |
| `ready` | 检查通过 | 是，但本批不执行 |
| `incompatible` | 格式或 schema 不兼容 | 否 |
| `corrupted` | 文件损坏或完整性失败 | 否 |
| `failed` | 检查过程异常，不等同于备份损坏 | 否 |

`failed` 与 `corrupted` 严格区分。临时目录创建失败、内部读取异常不会误报为备份损坏。

## 6. 兼容性判定

| 条件 | 结果 |
| --- | --- |
| 格式不是 `localhub-backup-v1` | `incompatible` |
| 清单 schema `< 9` | `incompatible` |
| 清单 schema `> 当前 schema` | `incompatible` |
| 清单 schema `>=9` 且 `< 当前 schema` | `upgradeable` |
| 清单 schema 等于当前 schema | `compatible` |
| 数据库 `schema_migrations` 与清单不一致 | `corrupted` |

`upgradeable` 仅表示未来可按明确升级规则处理，本批仍只生成预览，不执行恢复。

## 7. 并发与临时文件

- `Manager` 持有 `restoreMu sync.Mutex`，使用 `TryLock`。
- 同一实例已有恢复预览时返回 `ErrRestoreBusy`，HTTP 409。
- 临时目录前缀 `localhub-restore-preview-*`，每次预览独立创建并在结束后删除。
- 归档内数据库只复制到临时目录，命名为 `snapshot.db`。
- 正式数据库、图标目录、配置文件不参与写入。
