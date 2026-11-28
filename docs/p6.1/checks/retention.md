# 七版本保留及清理测试记录

## 设置

- `retention=7`
- 通过真实 API 连续成功创建 9 个手动版本（含最初样本）
- 每创建一个版本等待终态，再创建下一个

## 结果

```json
{
  "retention": 7,
  "created": 9,
  "success_records": 7,
  "archive_files": 7,
  "oldest_removed": "localhub-backup-20261128T141942Z-da4d6475.tar.gz",
  "latest_preserved": true
}
```

见 `docs/p6.1/local/p61-retention.json`。

核对：

- `backup_runs` 中 `status='success'` 的记录为 7。
- 备份目录中的 `localhub-backup-*.tar.gz` 文件为 7。
- 最早成功版本的归档文件已不存在。
- 最新成功版本的文件存在。
- 清理同时删除对应的成功记录，避免历史出现指向不存在文件的成功记录。
- 失败记录不在成功版本查询范围，不占 7 个名额。

## 失败版本不占名额

在 7 个成功版本之后制造一次目录不可写失败：

- 新增 1 条 failed 记录；
- `success_count` 仍为 7；
- 7 个成功归档仍存在；
- 最新成功版本未被清理。

见 [failure-isolation](failure-isolation.md)。

## 清理安全性

- 删除前验证文件名必须为 `localhub-backup-*.tar.gz`，且 `filepath.Base(name)==name`，拒绝路径。
- 文件删除失败时不删除记录，不继续误删其他版本。
- 最新成功版本位于保留窗口前 7 位，不会被“清理更早”循环触及。
- 时间字段使用 RFC3339Nano 排序，避免同秒多版本导致错误选择。

## 单次失败不影响已有版本

失败测试前后成功版本均为 7，最新文件存在；没有发生“因一次失败删除历史有效备份”的行为。

## 并发测试大文件版本清理

为构造执行中窗口，曾临时放入 48 MiB 的测试图标文件。该测试版本完成后，又创建 7 个正常版本将其挤出保留窗口；最终本地目录为 7 个约 5.4 KiB 的正常归档，测试大文件归档已被清理。

## CI AMD64 复验

在真实 Compose 容器中同样连续创建 9 个成功版本：

```json
{
  "retention": 7,
  "created": 9,
  "success_records": 7,
  "archive_files": 7,
  "oldest_removed": "localhub-backup-20261128T143536Z-fd0e2e62.tar.gz",
  "latest_preserved": true
}
```

见 `docs/p6.1/ci/p61-retention.json`。CI Job：[141010772148](https://github.com/laoXuHome/LocalHub/actions/runs/46155170433/job/141010772148)，success。
