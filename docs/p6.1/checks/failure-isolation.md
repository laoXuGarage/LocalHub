# 备份失败及主服务隔离测试记录

## 构造方式

不伪造 `failed` 状态。真实地把备份目录权限改为不可写：

```bash
chmod 0500 <backup_dir>
```

LocalHub 进程以非特权 UID 运行；`ensureBackupDir` 的写入探测失败，备份记录进入 failed。

## 结果

```json
{
  "failed_id": "20261128T141943Z-db986c93",
  "error": "备份目录不可写：创建探测文件失败：open /tmp/p61-ci-data/backups/.writetest-d7fcfb2677169546: permission denied",
  "success_count": 7,
  "health": 200,
  "bookmarks": 200
}
```

见 `docs/p6.1/local/p61-failure.json`。

核对：

| 项目 | 结果 |
|---|---|
| 失败记录可查询 | 是，`status=failed`，`error` 可读 |
| 已有成功版本 | 仍为 7 |
| 成功归档文件 | 7 个，未被删除 |
| 最新成功版本 | 保留 |
| `/health` | 200 |
| `/api/bookmarks` | 200 |
| 主进程 | 未退出 |
| 后续恢复目录权限 | 可继续成功备份 |

## 代码隔离路径

- `backup.NewManager` 初始化失败只 `Log.Warn`，主服务继续。
- `execute` 捕获 panic，写入 failed 记录并删除 partial。
- 失败只更新 `backup_runs`，不向 HTTP 或主循环传播。
- 维护备份目录失败时，首页、书签、登录、Docker 只读接口不受影响。
- Backup API 在 manager 为 nil 时返回 503，而不是让整个服务不可用。

## 结论

一次备份失败不会破坏已有有效备份，不会删除成功版本，也不会导致 LocalHub 主服务退出。

## CI AMD64 复验

CI 中把 `/data/backups` 设为 `0500` 后触发真实手动备份：

```json
{
  "failed_id": "20261128T143538Z-ed60ab3b",
  "error": "备份目录不可写：创建探测文件失败：open /data/backups/.writetest-a50283fe2e0cb2f8: permission denied",
  "success_count": 7,
  "health": 200,
  "bookmarks": 200
}
```

见 `docs/p6.1/ci/p61-failure.json`；Job [141010772148](https://github.com/laoXuHome/LocalHub/actions/runs/46155170433/job/141010772148) success。
