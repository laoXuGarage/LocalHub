# P6.2 本地真实 HTTP 验收记录

环境：

- LocalHub：`/tmp/p62-ui-localhub`，端口 `11204`，数据 `/tmp/p62-ci-data`，schema 10，管理员 `admin`。
- 测试 WebDAV：`scripts/p62-webdav.py`，端口 `18095`，根 `/tmp/p62-webdav`，用户 `nas`。
- 这不是 Docker 容器证据；容器证据见 `docs/p6.2/ci/`。

## 1. 默认关闭

默认状态在另一个全新 schema-10 实例（端口 `11206`、数据 `/tmp/p62-fresh-data`）采集，避免污染已配置的 `11204` 实例。`GET /api/admin/backup/webdav`：

```json
{
  "enabled": false,
  "url": "",
  "username": "",
  "remote_dir": "/localhub-backups",
  "password_set": false,
  "state": "disabled",
  "last_test_ok": false,
  "updated_at": "2026-11-28T15:19:08Z"
}
```

默认关闭 PASS。保存配置后 `enabled=true`、`password_set=true`，响应始终没有 `password` 字段。

## 2. 连接测试

- 正确密码：HTTP 200，`ok=true`，`state=connected`，消息“连接成功，远程目录可访问”。
- 错误密码：HTTP 200，`ok=false`，`state=failed`，HTTP 401 错误；响应不含密码。

原始记录：`local/connection-tests.json`。

## 3. 自动上传成功

版本 `20261128T150823Z-089c793b`：

- 本地 `status=success`，4,198 bytes，SHA-256 `b0688288b2755fa9b3efd42cc34746e7714866435890c363e5ebb1db787294aa`。
- 远程 `remote_status=success`，`remote_size_bytes=4198`，`remote_sha256` 与本地一致。
- 远程路径 `http://127.0.0.1:18095/remote/localhub-backup-20261128T150823Z-089c793b.tar.gz`。
- 远端文件 SHA-256 与本地归档一致。

第二个成功版本 `20261128T150835Z-067d8a17`，4,655 bytes，SHA `1933cb25fa25fd3331646111988ddfbf3806652ce00658af9930d4e5ec9b3513`，同样远程 success。

## 4. 本地失败阻断上传

版本 `20261128T150828Z-c1ea23dd`：

- 将 `/tmp/p62-ci-data/backups` 权限改为 `0550` 后触发手动备份。
- 本地 `status=failed`，错误“备份目录不可写：创建探测文件失败：open ... permission denied”。
- 远程状态为空，远程文件数量维持 1，未产生 WebDAV 请求。

## 5. 远程失败隔离

停止测试 WebDAV 后，版本 `20261128T150903Z-5e6f9fef`：

- 本地 4,853 bytes，SHA `96b5ca72ec0a56b7cd26f347395a30e1cd28d4f88576fad7970526565c83085a`，`status=success`。
- 远程 `failed`，错误为 `WebDAV 请求失败：Mkcol "...": dial tcp 127.0.0.1:18095: connect: connection refused`。
- 本地归档存在且哈希不变；远程错误不含密码。
- 首页、书签、登录、Docker 状态接口仍可访问。

## 6. 单版本重试

恢复 WebDAV 后：

```text
POST /api/admin/backup/runs/20261128T150903Z-5e6f9fef/remote-retry
→ 202 Accepted / pending
```

随后同版本 `remote_status=success`、`remote_attempts=2`；本地历史仍为 4 条，未新增本地版本。

重试使用原本地文件；远端文件仍未同名覆盖，未出现第二个文件。

## 7. 本地汇总

`local/runs.json`：4 条版本 = 3 个 success + 1 个 failed；其中 3 个 success 均远程 success，失败版本无远程状态。

远端目录 `local/upload-files.json`：3 个归档与本地 3 个成功归档一一对应，大小/SHA 相同。
