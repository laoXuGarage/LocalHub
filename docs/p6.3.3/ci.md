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

> 提交后回填。以下字段在正式 Run 完成后更新。

- Run：`<CI_RUN_ID>`
- Run URL：`<CI_RUN_URL>`
- Head SHA：`<CI_SHA>`
- 结论：`<CI_CONCLUSION>`
- Jobs：`<CI_JOBS>`
- P6.3.3 Artifact：`<P633_ARTIFACT_NAME>`，ID `<P633_ARTIFACT_ID>`，大小 `<P633_ARTIFACT_SIZE>`

## 5. 本地等价命令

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
