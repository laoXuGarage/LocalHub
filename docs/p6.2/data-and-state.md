# P6.2 WebDAV 配置及状态数据结构说明

## 1. 数据库迁移

文件：`internal/db/migrations/0010_webdav.sql`，schema 从 9 升到 10。

### 1.1 `backup_webdav_settings`

单行配置，固定 `id=1`：

| 列 | 类型 | 说明 |
|---|---|---|
| `id` | INTEGER PK | 固定 1 |
| `enabled` | INTEGER NOT NULL DEFAULT 0 | 默认关闭；1 才启用自动上传 |
| `url` | TEXT NOT NULL DEFAULT '' | WebDAV 基地址，保存时规范化为 http/https 且无 query/fragment/内嵌凭据 |
| `username` | TEXT NOT NULL DEFAULT '' | Basic Auth 用户名 |
| `password_cipher` | TEXT NOT NULL DEFAULT '' | AES-256-GCM 密文；接口不返回明文 |
| `remote_dir` | TEXT NOT NULL DEFAULT '/localhub-backups' | 远程目录，规范化后以 `/` 开头、无 `..` |
| `last_test_at` | TEXT NOT NULL DEFAULT '' | 最近连接测试时间 |
| `last_test_ok` | INTEGER NOT NULL DEFAULT 0 | 最近测试结果 |
| `last_test_error` | TEXT NOT NULL DEFAULT '' | 最近测试消息；不包含密码 |
| `updated_at` | TEXT NOT NULL | 更新时间 |

### 1.2 `backup_runs` 远程扩展列

本地 P6.1 的 `status` 仍只表示本地备份；远程列不覆盖它：

| 列 | 说明 |
|---|---|
| `remote_status` | `''`（未上传/本地失败）、`not_configured`、`pending`、`uploading`、`success`、`failed` |
| `remote_path` | 目标远程文件 URL |
| `remote_started_at` | 远程尝试开始时间 |
| `remote_finished_at` | 远程结束时间 |
| `remote_size_bytes` | 远端文件大小（成功后） |
| `remote_sha256` | 远端文件 SHA-256（成功后） |
| `remote_error` | 失败原因，禁止包含认证信息 |
| `remote_attempt_at` | 最近一次尝试时间 |
| `remote_attempts` | 尝试次数；自动首次为 1，手动重试后递增 |

索引：`idx_backup_runs_remote_status`，用于按远程状态查询。

## 2. Go 类型

`internal/backup/types.go`：

```go
type RemoteStatus string
const (
    RemoteNotConfigured RemoteStatus = "not_configured"
    RemotePending       RemoteStatus = "pending"
    RemoteUploading     RemoteStatus = "uploading"
    RemoteSuccess       RemoteStatus = "success"
    RemoteFailed        RemoteStatus = "failed"
)
```

`WebDAVSettings` 对外只含 `password_set bool`，没有 `password` 或密文；`WebDAVSettingsInput` 有 `password` 和 `clear_password`。`password` 为空表示保留已存密文；`clear_password=true` 才清除。

`Run` 增加 `RemoteStatus`、`RemotePath`、`RemoteStartedAt`、`RemoteFinishedAt`、`RemoteSizeBytes`、`RemoteSHA256`、`RemoteError`、`RemoteAttemptAt`、`RemoteAttempts`，JSON 标签分别为 `remote_*`。

`Overview.webdav` 返回公开配置状态；`Runs` 返回每个版本的远程列。

## 3. 密钥与密码

- 密钥文件：`<DataDir>/.localhub-webdav.key`，32 字节，首次启动随机生成，权限 0600。
- 算法：AES-256-GCM，AAD 为 `localhub-webdav-v1`。
- 密文只在数据库 `password_cipher` 中；API、日志、错误、归档 manifest 不包含密码或密文。
- 密钥文件**不写入备份归档**，避免密文与密钥同包；P6.2 不做恢复，未来恢复场景需要重新配置 WebDAV 密码。
- 若密钥/配置初始化失败，Manager 只把 WebDAV 标为 unavailable，本地备份继续可用。

## 4. 对外配置 JSON

`GET /api/admin/backup/webdav` 示例（无密码字段）：

```json
{
  "enabled": true,
  "url": "http://127.0.0.1:18095/",
  "username": "nas",
  "remote_dir": "/remote",
  "password_set": true,
  "state": "connected",
  "last_test_at": "2026-11-28T15:08:19.72801052Z",
  "last_test_ok": true,
  "last_test_error": "连接成功，远程目录可访问",
  "updated_at": "2026-11-28T15:08:19.72801052Z"
}
```

`state` 取值：`disabled`、`incomplete`、`untested`、`connected`、`failed`、`unavailable`。默认关闭时为 `disabled`。

## 5. 状态语义

- `not_configured`：WebDAV 未启用；本地成功版本不发起网络请求。
- `pending`：已确定要上传，等待进入上传。
- `uploading`：已占用该版本并开始上传；重启恢复时遗留状态会被标为 failed。
- `success`：远端文件大小和 SHA-256 与本地一致。
- `failed`：远程失败；本地 `status` 仍为 success，本地文件不删除、不修改。
- 本地备份失败的版本，远程列为空，前端显示“未上传”；五个显式远程状态只用于本地成功版本。

## 6. 约束

远程状态与本地状态是两条独立轴：

```text
本地 status = success
├── remote not_configured
├── remote pending / uploading
├── remote success
└── remote failed
```

任何远程状态都不能把本地 `status` 改为 failed，也不能删除或覆盖本地有效归档。
