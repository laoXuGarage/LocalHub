# P6.3.1-R1 CI 记录

状态：已完成，8 个 Job 全部成功。

## 1. 运行信息

- 代码提交：`5fd55e732e24a793c08c8db108167bd77a59e6da`
- GitHub Actions Run：`46208597553`
- URL：https://github.com/laoXuHome/LocalHub/actions/runs/46208597553
- 总状态：`completed / success`

## 2. Job

| Job | ID | 状态 |
| --- | --- | --- |
| Go 质量与测试 | 141176925357 | success |
| 前端构建 | 141176925584 | success |
| P5.4 AMD64 集成验收 | 141177118885 | success |
| P6.3.1 恢复预览验收 | 141177118935 | success |
| P6.3.1-R1 恢复范围修正验收 | 141177118941 | success |
| 多架构镜像与 T12 验证 | 141177118981 | success |
| P6.1 AMD64 本地备份验收 | 141177491927 | success |
| P6.2 AMD64 WebDAV 异地备份验收 | 141178153622 | success |

## 3. R1 Artifact

- 名称：`p631r1-verification-5fd55e732e24a793c08c8db108167bd77a59e6da`
- ID：`15288980579`
- 大小：1,478,158 bytes
- 内容：R1 恢复测试日志、HTTP 预览测试日志、摘要、7 张截图、4 份 API JSON、checks 文件。

R1 Job 摘要中的测试结果：

- 15 个恢复测试全部 `PASS`。
- 2 个 HTTP 恢复预览测试全部 `PASS`：
  - `TestRestorePreviewAdminOnlyAndContract`
  - `TestRestorePreviewCorruptionDoesNotBreakOtherAPIs`

## 4. 工作流结构

`.github/workflows/ci.yml` 新增 `p631r1` Job，依赖 `go`、`web`：

- `go test ./internal/backup -run 'TestRestore' -v -count=1`
- `go test ./internal/approle -run 'TestRestorePreview' -v -count=1`
- 上传 `p631r1-verification-${github.sha}`

原有 `p631` Job 保留，继续上传 P6.3.1 旧验收证据，避免破坏历史批次。

## 5. 关联 Artifact

- Go/前端主验证：`verification-5fd55e732e24a793c08c8db108167bd77a59e6da`，ID `15287859545`，35,222 bytes。
- P5.4：`p54-verification-...`，ID `15288053941`，25,055 bytes。
- P6.3.1：`p631-verification-...`，ID `15288509002`，676,618 bytes。
- P6.1：`p61-verification-...`，ID `15288444946`，10,479 bytes。
- P6.2：`p62-verification-...`，ID `15288469898`，20,877 bytes。
- R1：`p631r1-verification-...`，ID `15288980579`，1,478,158 bytes。

## 6. 本地预跑

- `gofmt -l .`：无输出
- `go vet ./...`：通过
- `go test ./...`：全部包通过
- `go test ./internal/backup -run TestRestore -v -count=1`：15 个测试通过
- `go test ./internal/approle -run TestRestorePreview -v -count=1`：2 个测试通过
- `npm --prefix web test`：89 个测试通过
- `npm --prefix web run build`：通过
