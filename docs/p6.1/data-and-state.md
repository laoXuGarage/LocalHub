# P6.1 数据结构与状态说明

## 1. 配置来源

本批不写死 NAS 宿主机路径。备份目录来自：

```text
backup_settings.backup_dir
```

其默认值在首次初始化时由 Go 端写为：

```text
<LOCALHUB_DATA_DIR>/backups
```

容器内 `LOCALHUB_DATA_DIR=/data` 由 `docker-compose.yml` 固定；宿主机实际目录由 `${LOCALHUB_DATA_DIR:-./localhub-data}:/data` 决定。因此同一份代码可部署到不同宿主机目录。

## 2. `backup_settings`

单行配置表，主键固定为 `id=1`。

| 字段 | 类型 | 默认 | 说明 |
|---|---|---|---|
| `id` | INTEGER | 1 | 唯一行 |
| `backup_dir` | TEXT | `''`（初始化后 `<DataDir>/backups`） | 绝对路径；必须在允许数据根内 |
| `retention` | INTEGER | 7 | 1–365 |
| `schedule_mode` | TEXT | `daily` | `daily`/`weekly`/`interval`/`manual` |
| `schedule_time` | TEXT | `03:00` | `HH:MM`，按 `Asia/Shanghai` |
| `schedule_weekday` | INTEGER | 7 | 1=周一…7=周日 |
| `interval_minutes` | INTEGER | 1440 | 1–10080 分钟 |
| `last_auto_at` | TEXT | 首次初始化时间 | UTC RFC3339Nano；记录最近自动尝试 |
| `updated_at` | TEXT | 迁移时间 | UTC RFC3339Nano |

约束：

- `retention BETWEEN 1 AND 365`。
- `schedule_mode` 四值约束。
- `schedule_weekday BETWEEN 1 AND 7`。
- `interval_minutes BETWEEN 1 AND 10080`。

## 3. `backup_runs`

每次执行一行，既是执行记录也是版本元数据。

| 字段 | 类型 | 默认 | 说明 |
|---|---|---|---|
| `id` | TEXT | 无 | 版本 ID：`YYYYMMDDTHHMMSSZ-8hex`（UTC） |
| `status` | TEXT | 无 | `running`/`success`/`failed` |
| `trigger` | TEXT | 无 | `manual`/`daily`/`weekly`/`interval` |
| `started_at` | TEXT | 无 | UTC RFC3339Nano |
| `finished_at` | TEXT | `''` | UTC RFC3339Nano |
| `file_name` | TEXT | `''` | `localhub-backup-<id>.tar.gz` |
| `size_bytes` | INTEGER | 0 | 归档文件字节数 |
| `sha256` | TEXT | `''` | 归档文件整体 SHA-256 |
| `schema_version` | INTEGER | 0 | 快照 `schema_migrations` 最大版本 |
| `app_version` | TEXT | `''` | 构建版本 |
| `error` | TEXT | `''` | 失败原因，最多 300 个字符 |
| `created_at` | TEXT | 无 | 与开始时间相同 |

索引：

- `idx_backup_runs_status_finished(status, finished_at DESC)`：保留清理按 status + 完成时间。
- `idx_backup_runs_started(started_at DESC)`：历史列表。

## 4. 状态机

```text
[POST /run 或自动触发]
        |
        v
     running
      /     \
     v       v
  success   failed
```

- 新建时只允许 `running`。
- `FinishSuccess` 只更新仍为 `running` 的记录；若记录已被重启恢复为 failed，不覆盖。
- `FinishFailed` 也只更新 `running`。
- 服务启动时 `RecoverInterrupted` 将遗留 `running` 全部标记为 `failed`，错误为“服务重启，备份任务中断”。
- 失败版本保留在历史中，可查询；不参与成功版本计数和保留名额。

## 5. 保留策略

`cleanupRetention`：

1. 读取当前 `retention`（小于 1 时回退 7）。
2. 只查询 `status='success'` 的记录，按 `finished_at DESC, started_at DESC` 排序。
3. 保留前 `retention` 个。
4. 对更早的成功版本：先验证文件名为 `localhub-backup-*.tar.gz` 且不含路径分隔符，再删除文件；文件删除成功后才删除记录。
5. 失败版本不在查询结果中，因此不占名额。
6. 最新成功版本位于前 `retention` 内，正常路径下不会被删除。
7. 单次删除文件失败不会导致删除记录或影响其他版本；错误只记 warning。

排序使用 RFC3339Nano，避免同一秒内多个备份排序不稳定。

## 6. 计划语义

固定时区：`Asia/Shanghai`。

- `daily`：每天 `schedule_time`；当当前时间已过当日时间槽，且 `last_auto_at` 早于该槽时触发。
- `weekly`：每周 `schedule_weekday` 的 `schedule_time`；同理按最近时间槽判断。
- `interval`：`now - last_auto_at >= interval_minutes` 时触发。
- `manual`：只允许手动，不自动触发。

首次初始化写入 `last_auto_at=now`，避免首次启动在非计划时间立即补跑。自动备份启动时由 `MarkAutoStarted` 同步写入 `last_auto_at`，防止容器重启后同一时间槽重复触发。

`next_run_at` 由 `NextRun` 计算，用于界面展示；`manual` 不返回。

## 7. API 状态码

| 场景 | HTTP | 错误码 |
|---|---|---|
| 手动备份受理 | 202 | 无 |
| 已有备份执行中 | 409 | `backup_busy` |
| 设置非法（目录越界/参数非法） | 400 | `invalid_backup_settings` |
| 备份管理器不可用 | 503 | `backup_unavailable` |
| 访客访问管理员备份接口 | 401 | 现有鉴权响应 |

## 8. 重启恢复

启动时：

1. 读取或初始化 `backup_settings`。
2. 将 `running` 记录改为 `failed`，避免遗留任务冒充成功。
3. 清理配置目录下的 `.localhub-backup-*.partial` 遗留临时文件。
4. 不删除任何已成功的归档与记录。
5. 计划字段与历史继续从数据库读取，不因重启重置。

## 9. 与产品目录的关系

- 备份目录默认与 `DataDir` 同级下的 `backups`，不会写到容器内其他路径。
- 备份文件本身不进入 `icons/` 或数据库；数据库只保存元数据。
- 备份目录可以配置为 `DataDir` 内的其他子目录，但不能超出 `AllowedRoot`。
