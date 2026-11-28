# 备份完整性验证记录

## 1. 打包前数据库校验

`archive.go` 在数据库快照上执行：

```sql
PRAGMA integrity_check;
```

本地结果：`ok`。

快照由在线数据库 `VACUUM INTO` 生成，不直接复制活跃的 `localhub.db`、`-wal`、`-shm`。

## 2. 打包后归档校验

`verifyBackupArchive` 重新打开 `.partial`：

- gzip 可读，CRC 在完整读取时校验；
- tar 每个条目可读；
- 拒绝绝对路径、`..` 路径、非普通文件；
- 清单 `format=localhub-backup-v1`；
- `version_id` 与当前执行一致；
- 每个条目的实际长度与 SHA-256 等于清单；
- 清单中的数据库和图标条目都存在；
- 清单外条目被拒绝。

本地 `p61-manual.json`：

```json
{
  "db_integrity": "ok",
  "tar_integrity": "ok",
  "schema_version": 9,
  "icons": 1
}
```

## 3. 归档整体哈希

执行成功时重新计算最终归档文件整体 SHA-256：

```text
86faf1242de8d399c1b3d5f24f4ea151fc671291e53ad188679afbdf90b8a559
```

该值与 `backup_runs.sha256`、API 返回一致；文件大小 4241 bytes 与 `size_bytes` 一致。

## 4. 敏感数据排除检查

### 会话

归档数据库快照查询：

```text
sessions = 0
login_attempts = 0
```

库内仍保留业务表：`admin_users`、`bookmarks`、布局、网络、Docker 关联、备份设置等。

### 管理员密码

`admin_users.password_hash` 以 `$2` 开头，为 bcrypt 哈希；归档中不存在明文管理员密码。

### 会话秘密

`sessions` 表已从快照删除；Cookie/会话 token 不在归档中。`login_attempts` 也被删除，避免保留登录尝试记录。

### 日志

本地 `app-log.txt` 中的备份日志只包含：

- 版本 ID；
- trigger；
- 大小；
- 图标数；
- 错误原因（如目录不可写）。

不包含请求体、密码或 Cookie。备份 API 的错误消息只包含目录探测文件名和权限错误，不含凭据。

## 5. 归档条目

`docs/p6.1/local/archive-listing.txt`：

```text
manifest.json
database/localhub.db
icons/1-c8de38e5a05555ce.png
```

没有 `sessions` 或 `login_attempts` 表文件，也没有备份目录自身、日志或 partial 文件。

## 6. 结论

- 数据库快照一致。
- 归档结构、大小、SHA-256 与清单一致。
- 敏感会话与登录尝试已排除。
- 管理员密码以 bcrypt 哈希存在，不包含明文。
- 完整性校验失败时不会产生成功版本。

## 7. CI AMD64 复验

同一校验脚本在 CI 的真实 AMD64 容器中通过：

```json
{
  "id": "20261128T143536Z-7e15f85e",
  "size_bytes": 4255,
  "sha256": "970959ec7882555eef6a6c358c54bbe037b8931f68b074ee25bdb3c675dc17cc",
  "schema_version": 9,
  "icons": 1,
  "sessions_excluded": true,
  "login_attempts_excluded": true,
  "db_integrity": "ok",
  "tar_integrity": "ok"
}
```

见 `docs/p6.1/ci/p61-manual.json`。
