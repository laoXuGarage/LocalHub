# P6.3.1-R1 CI 记录

状态：R1 代码与文档提交后由 GitHub Actions 运行；本文件先记录工作流结构，推送后回填 run/job/artifact。

## 1. 工作流变更

`.github/workflows/ci.yml` 新增 `p631r1` Job：

- 名称：`P6.3.1-R1 恢复范围修正验收`
- 依赖：`go`、`web`
- 执行：
  - `go test ./internal/backup -run 'TestRestore' -v -count=1`
  - `go test ./internal/approle -run 'TestRestorePreview' -v -count=1`
- 产物：`p631r1-verification-${github.sha}`，包含测试日志、摘要、R1 截图、API JSON 和 checks 文件。
- 原有 `p631` Job 保留，继续上传 P6.3.1 旧验收截图，避免破坏历史批次。

## 2. 本地预跑

- `gofmt -l .`：无输出
- `go vet ./...`：通过
- `go test ./...`：全部包通过
- `go test ./internal/backup -run TestRestore -v -count=1`：15 个测试通过
- `npm --prefix web test`：89 个测试通过
- `npm --prefix web run build`：通过

## 3. 远端运行记录

待回填：

- R1 功能代码提交 SHA
- GitHub Actions Run ID / URL
- 8 个 Job 状态
- `p631r1` Job ID
- `p631r1-verification-*` Artifact ID、大小

回填后会追加到本文件，并通过 docs-only 提交更新，使用 `[skip ci]`。
