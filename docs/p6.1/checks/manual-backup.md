# 手动备份测试记录

## 环境

- 二进制：本地构建的真实 LocalHub 应用（非模拟 API）
- 数据目录：`/tmp/p61-ci-data`
- 备份目录：`/tmp/p61-ci-data/backups`
- 服务端口：`11203`
- 管理员会话：真实登录 Cookie
- 数据准备：通过管理员 API 创建书签“P6.1 备份业务书签”，并上传 1 个真实 PNG 图标
- 原始记录：`docs/p6.1/local/p61-manual.json`、`docs/p6.1/local/verify.txt`

## 操作

```http
POST /api/admin/backup/run
```

响应：HTTP 202，返回 running 记录。

随后轮询：

```http
GET /api/admin/backup/runs
```

等待状态由 `running` → `success`。

## 结果

| 项目 | 值 |
|---|---|
| 版本 ID | `20261128T141941Z-f345e7ad` |
| 文件名 | `localhub-backup-20261128T141941Z-f345e7ad.tar.gz` |
| 大小 | 4241 bytes |
| 归档 SHA-256 | `86faf1242de8d399c1b3d5f24f4ea151fc671291e53ad188679afbdf90b8a559` |
| schema | 9 |
| 图标数量 | 1 |
| 数据库完整性 | `PRAGMA integrity_check=ok` |
| 归档完整性 | gzip/tar、逐项 SHA 通过 |
| `sessions` | 0 |
| `login_attempts` | 0 |
| `admin_users` | 1 |
| 书签 | ≥1 |

## 归档条目

```text
manifest.json
database/localhub.db
icons/<file>
```

代表归档的实际 `tar -tzvf` 与 manifest 见：

- `docs/p6.1/local/archive-listing.txt`
- `docs/p6.1/local/manifest.json`

## 结论

管理员可以通过真实 API 手动创建完整本地备份；版本记录包含可识别的时间、版本、大小、SHA 与状态；数据库为一致性快照，图标被归档，敏感会话数据被排除。

## CI AMD64 复验

同一 API 在 CI 的 AMD64 Compose 容器中再次通过：

| 项目 | CI 值 |
|---|---|
| 版本 ID | `20261128T143536Z-7e15f85e` |
| 大小 | 4255 bytes |
| 归档 SHA-256 | `970959ec7882555eef6a6c358c54bbe037b8931f68b074ee25bdb3c675dc17cc` |
| schema | 9 |
| 图标 | 1 |
| 数据库/归档完整性 | `ok` / `ok` |
| `sessions` / `login_attempts` | 0 / 0 |

见 `docs/p6.1/ci/p61-manual.json`。

## 并发

在备份仍执行时再次调用同一 API：

```json
{
  "first": "20261128T141943Z-b536b37d",
  "second_status": 409,
  "second": {
    "error": "backup_busy",
    "message": "已有备份正在执行，请稍后再试"
  }
}
```

见 `docs/p6.1/local/p61-concurrency.json`。第二个请求没有创建第二个执行任务。

## 失败目录

备份目录被临时设为不可写后，手动触发会创建 failed 记录；已有成功版本不受影响。详见 [failure-isolation](failure-isolation.md)。
