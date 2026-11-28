# 自动计划及重启持久化记录

## 1. 默认计划

迁移默认：

```text
schedule_mode = daily
schedule_time = 03:00
schedule_weekday = 7
interval_minutes = 1440
timezone = Asia/Shanghai
```

真实 API `GET /api/admin/backup/overview` 返回：

```text
next_run_at = 2026-11-29T03:00:00+08:00
timezone = Asia/Shanghai
```

见 `docs/p6.1/local/p61-defaults.json`。

## 2. 单元测试

`go test ./internal/backup -count=1 -v` 中的 `TestScheduleDailyWeeklyIntervalInShanghai` 覆盖：

- 每日 03:00；
- 每周指定星期；
- 自定义间隔；
- Asia/Shanghai 边界；
- `last_auto_at` 时间槽抑制。

`go test ./...` 全量通过。

## 3. 真实自动触发

本地把设置改为：

```json
{
  "schedule_mode": "interval",
  "interval_minutes": 1
}
```

调度器每 30 秒检查一次。实际自动记录：

```json
{
  "id": "20261128T142039Z-be163ff5",
  "trigger": "interval",
  "status": "success"
}
```

日志同时出现：

```text
自动备份已触发 id=20261128T142039Z-be163ff5 trigger=interval
开始本地备份 ...
本地备份完成 ...
```

见 `docs/p6.1/local/p61-auto.json` 与 `docs/p6.1/local/app-log.txt`。

本次验证的是真实 Scheduler 的 interval 触发；daily 03:00 的默认配置与 next_run 由 API 和 Go 测试验证，CI 不等待真实 03:00 时钟。

## 4. 持久化

本地先运行一次 interval 自动备份，记录 `last_auto_at` 与设置，然后终止进程并用同一数据目录重新启动。

重启后 `after-restart` 验证：

| 项目 | 结果 |
|---|---|
| 计划模式 | `interval` 保留 |
| 间隔 | 1 分钟保留 |
| 保留数量 | 7 保留 |
| `last_auto_at` | `2026-11-28T14:20:39.785957206Z` 不变 |
| 历史总数 | 8 |
| 成功记录 | 7 |

见 `docs/p6.1/local/p61-restart.json` 与 `docs/p6.1/local/restart.txt`。

## 5. 真实容器重启

CI P6.1 Job 在 AMD64 Compose 容器中执行 `docker compose restart`，随后运行 `after-restart`：

| 项目 | CI 结果 |
|---|---|
| 重启后 `/health` | 200 |
| 重启后进程 | `uid=1001`、`is_root=false`、`tz=Asia/Shanghai`、schema 9 |
| 计划模式 | `interval` 保留 |
| 间隔 | 1 分钟保留 |
| 保留数量 | 7 保留 |
| `last_auto_at` | `2026-11-28T14:36:35.152497082Z` 不变 |
| 历史 | 8 条，成功 7 |
| 自动 interval 记录 | `20261128T143635Z-065ab33d` success |

见 `docs/p6.1/ci/p61-auto.json`、`docs/p6.1/ci/p61-restart.json`、`docs/p6.1/ci/health-restart.json`、`docs/p6.1/ci/verify.txt`。

CI 运行：[46155170433](https://github.com/laoXuHome/LocalHub/actions/runs/46155170433)，P6.1 Job [141010772148](https://github.com/laoXuHome/LocalHub/actions/runs/46155170433/job/141010772148)，success。

## 6. 重启恢复

启动时将遗留 `running` 标记为 failed，并清理 `.localhub-backup-*.partial`。这保证重启时不会把中断任务当作成功版本；不会删除已有成功归档。
