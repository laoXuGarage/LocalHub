# P6.3.3 CI 说明

## 1. 新增 Job

`p633` — “P6.3.3 恢复管理界面整合验收”。

依赖：`go`、`web`、`p632`。

步骤：

1. `go test ./internal/backup -run TestRestore`
2. `go test ./internal/approle -run 'TestRestore|TestP632R1'`
3. 构建 `linux/amd64` 镜像；
4. Compose 启动，端口 `18094`，数据 `.p633-compose`；
5. `/health` 200；
6. `scripts/p632-ci.py` 回归 P6.3.2 全量/选择性/失败回滚；
7. `scripts/p633-ci.py` 验收四 scope、零图标、任务列表、刷新查询、归档 SHA、访客 401；
8. `docker compose restart` 后再次执行 `p633-ci.py`，验证任务状态重新查询；
9. 生成 `summary.txt`，复制 `docs/p6.3.3/screenshots` 与 `evidence`；
10. `docker compose down`；
11. 上传 Artifact `p633-verification-<sha>`。

## 2. 其他 Job

| Job | 与本批关系 |
| --- | --- |
| `go` | Go 全量测试 |
| `web` | 前端 95 tests、TypeScript、生产构建 |
| `p54` | Docker 回归，确保未影响既有模块 |
| `p61` | 本地备份回归 |
| `p62` | WebDAV 回归 |
| `p631` / `p631r1` | P6.3.1 恢复预览回归 |
| `p632` | P6.3.2 恢复执行与回滚回归，p633 的前置 |
| `image` | AMD64/ARM64 构建、T12、Compose |
| `p633` | 本批界面整合与真实 API 验收 |

## 3. ARM64

`image` Job 继续构建 `linux/arm64` 并记录镜像信息。`arm64 运行验证（QEMU）` 标记 `continue-on-error: true`，QEMU 结果保留在日志与 Artifact 中，但不作为 P6.3.3 阻塞项。

## 4. 本次 CI 结果

> 正式 Run 已完成：10/10 Job success。Run 对应提交 `5fa3a1d8d52ad93636ff80e44419fa15ac0cd6aa`（代码 `255e567` + 文档）。

- Run：`46222176296`
- Run URL：https://github.com/laoXuHome/LocalHub/actions/runs/46222176296
- Head SHA：`5fa3a1d8d52ad93636ff80e44419fa15ac0cd6aa`
- 结论：`success`（10/10 Job）
- P6.3.3 Job：`P6.3.3 恢复管理界面整合验收`，ID `141220714285`，https://github.com/laoXuHome/LocalHub/actions/runs/46222176296/job/141220714285，03:58:03Z–03:59:33Z
- P6.3.3 Artifact：`p633-verification-5fa3a1d8d52ad93636ff80e44419fa15ac0cd6aa`，ID `15294871030`，大小 `3,209,385` bytes

## 5. 全部 Jobs

| Job | 结论 | 时间（UTC） |
| --- | --- | --- |
| Go 质量与测试 | success | 03:50:49–03:51:35 |
| 前端构建 | success | 03:50:48–03:51:05 |
| P5.4 AMD64 集成验收 | success | 03:51:38–03:52:51 |
| P6.3.1-R1 恢复范围修正验收 | success | 03:51:38–03:52:03 |
| 多架构镜像与 T12 验证 | success | 03:51:38–03:53:49 |
| P6.3.1 恢复预览验收 | success | 03:51:37–03:51:58 |
| P6.1 AMD64 本地备份验收 | success | 03:52:53–03:54:56 |
| P6.2 AMD64 WebDAV 异地备份验收 | success | 03:54:59–03:56:17 |
| P6.3.2 恢复执行与失败回滚验收 | success | 03:56:20–03:58:00 |
| P6.3.3 恢复管理界面整合验收 | success | 03:58:03–03:59:33 |

P6.3.3 Job 内：

- 备份 `20261129T035922Z-ea4ab35f`，归档 SHA `8bba48bcabc78c7d…`；
- all / icons / config 三次真实恢复均 PASS；
- 任务列表 6 条后 PASS；
- 重启后再次备份 `20261129T035923Z-f581f41b`，all/icons/config 再次 PASS，任务列表 9 条；
- 归档 SHA 不变、访客 401 PASS。

## 6. 本地等价命令

```bash
cd web && npm test && npm run build
go test ./... -count=1
P633_BASE=http://127.0.0.1:18094 \
P633_DATA_DIR=/tmp/p633-data \
P633_ARTIFACT_DIR=/tmp/p633-artifacts \
LOCALHUB_ADMIN_PASSWORD='P633-Admin-Password-2026' \
python3 scripts/p633-ci.py
```

CI 中使用 `P633-Smoke-Passw0rd!2026` 与 `.p633-compose`，不复用本地临时密码。
