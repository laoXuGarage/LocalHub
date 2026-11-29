# P6.3.2 CI 记录

功能代码提交：`5e5ebc30cf4948c533f67eb3df883ea336e6619e`
工作流：`.github/workflows/ci.yml`
新增 Job：`p632`

## 1. Job 设计

`p632` 依赖：

```text
go, web, p54, p61, p62, p631, p631r1
```

步骤：

1. 拉取代码与 Go/Node 环境。
2. 恢复 `internal/backup`、`internal/approle` 恢复测试日志。
3. 运行 `gofmt`、`go vet`、`go test ./...`。
4. 构建 AMD64 Buildx 镜像并加载。
5. 用 Compose 启动真实容器，端口 `18093`，数据目录 `.p632-compose`。
6. 等待 `/health` 通过。
7. 执行 `scripts/p632-ci.py`：

   - 登录，准备书签与桌面/移动布局，创建真实备份。
   - `all` 恢复并校验数据与归档 SHA。
   - `bookmarks_layouts` 选择性恢复并校验未选配置不变。
   - 在容器数据库创建真实 SQLite 触发器，制造数据库写入失败，校验自动回滚与证据。
   - 校验 `/health`、`/api/bookmarks`、恢复任务列表。

8. `docker compose restart` 后执行 `scripts/p632-ci.py restart-check`。
9. 输出摘要并上传 `p632-verification-<sha>`。
10. 无论成功失败清理 Compose。

## 2. 本地预检

| 检查 | 结果 |
| --- | --- |
| `python3 -m py_compile scripts/p632-ci.py` | 通过 |
| PyYAML 解析 `ci.yml` | 通过，共 9 个 Job |
| `p632` 步骤数 | 11 |
| `p632.needs` | 7 个前置 Job |

## 3. 远端运行结果

待推送后触发，完成后补 Run ID、Jobs、Artifact ID、大小与结论。

| 项 | 值 |
| --- | --- |
| Run ID | 待补 |
| Run URL | 待补 |
| 状态 | 待补 |
| Artifact | 待补 |
| Artifact ID | 待补 |
| Artifact 大小 | 待补 |

## 4. 门禁

必须通过：

- Go 全量测试、`gofmt`、`go vet`。
- 前端测试、TypeScript、生产构建。
- AMD64 镜像构建。
- Compose 健康检查。
- P5.4、P6.1、P6.2、P6.3.1、P6.3.1-R1 回归。
- 真实全部恢复、选择性恢复、失败回滚、重启查询。

ARM64 QEMU 不作为验收阻塞项。
