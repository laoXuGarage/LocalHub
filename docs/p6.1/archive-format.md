# 本地备份文件结构说明

## 1. 文件位置与命名

- 目录：`backup_settings.backup_dir`，默认 `<DataDir>/backups`。
- 最终文件名：`localhub-backup-<version_id>.tar.gz`
- 版本 ID：`YYYYMMDDTHHMMSSZ-8位十六进制`，时间部分为 UTC。
- 例如：`localhub-backup-20261128T141941Z-f345e7ad.tar.gz`
- 中间文件：`.localhub-backup-<version_id>.partial`
- 快照临时文件：`.snapshot-<version_id>.db`（打包前生成，打包后删除）

## 2. 归档条目

固定结构：

```text
localhub-backup-<id>.tar.gz
├── manifest.json
├── database/localhub.db
└── icons/<icon-file>
```

- `manifest.json` 必须第一个写入。
- 数据库固定为 `database/localhub.db`。
- 图标文件保持原相对路径，前缀 `icons/`。
- 不包含 `sessions`、`login_attempts` 表数据。
- 不包含备份目录自身、日志、临时文件或符号链接。

## 3. `manifest.json`

字段：

| 字段 | 说明 |
|---|---|
| `format` | 固定 `localhub-backup-v1` |
| `version_id` | 与文件名/记录一致的版本 ID |
| `file_name` | 最终归档文件名 |
| `created_at` | UTC RFC3339 |
| `trigger` | manual/daily/weekly/interval |
| `app_version` | 构建版本 |
| `commit` | 构建提交 |
| `schema_version` | 数据库迁移最大版本 |
| `database` | `{path,size,sha256}` |
| `icons` | 每个图标的 `{path,size,sha256}` 数组 |
| `excluded_tables` | 固定 `["sessions","login_attempts"]` |
| `note` | 敏感数据排除说明 |
| `total_bytes` | 数据库 + 图标字节总数 |

本地代表样本（来自 `docs/p6.1/local/manifest.json`）：

```json
{
  "format": "localhub-backup-v1",
  "version_id": "20261128T142226Z-44bbed13",
  "file_name": "localhub-backup-20261128T142226Z-44bbed13.tar.gz",
  "created_at": "2026-11-28T14:22:26Z",
  "trigger": "manual",
  "app_version": "dev",
  "commit": "unknown",
  "schema_version": 9,
  "database": {
    "path": "database/localhub.db",
    "size": 131072,
    "sha256": "f0988aaf..."
  },
  "icons": [
    {
      "path": "icons/1-c8de38e5a05555ce.png",
      "size": 69,
      "sha256": "c8de38e5..."
    }
  ],
  "excluded_tables": ["sessions", "login_attempts"],
  "note": "管理员密码仅以 bcrypt 哈希保存；sessions 与 login_attempts 已从数据库快照删除。",
  "total_bytes": 131141
}
```

实际哈希见 `docs/p6.1/local/manifest.json`，文档中省略了中间位。

## 4. 数据库快照

打包前：

1. 在备份目录生成 `.snapshot-<id>.db`。
2. 对在线数据库执行 `VACUUM INTO '<snapshot>'`，读取已提交的一致状态，不直接复制 WAL 文件。
3. 打开快照，执行：
   - `PRAGMA secure_delete=ON`
   - `DELETE FROM sessions`
   - `DELETE FROM login_attempts`
   - `VACUUM`
4. 执行 `PRAGMA integrity_check`，必须返回 `ok`。
5. 读取 `schema_migrations` 最大版本。
6. 计算快照 SHA-256 与大小。

## 5. 完整性校验

打包完成后、重命名之前：

- 用 `gzip.NewReader` 与 `tar.NewReader` 重新打开 `.partial`，验证 gzip CRC 与 tar 结构。
- 拒绝绝对路径、`..` 路径、非普通文件。
- 读取 `manifest.json`，核对 `format` 与 `version_id`。
- 对每个条目核对长度与 SHA-256。
- 确认清单声明的数据库和每个图标都实际存在。
- 只有全部通过才 `rename` 为最终 `.tar.gz`，并写入 `success`。
- 校验失败：删除 partial，`backup_runs` 记 `failed`，不产生成功版本。

## 6. 恢复所需内容

本批不实现恢复，但归档已包含恢复业务数据所需内容：

- SQLite 全库（账户哈希、书签、布局、网络设置、Docker 关联、备份设置等）。
- 图标文件。
- 版本与构建信息，供未来兼容性判断。
- 明确排除会话与登录尝试，避免恢复后保留过期会话。

## 7. 文件权限与原子性

- 临时归档与最终归档模式 `0600`。
- 数据库快照与临时库为临时文件，打包结束删除。
- 最终文件通过同目录 `rename` 发布，避免跨文件系统不原子。
- 备份文件不写数据库；数据库仅保存元数据。
