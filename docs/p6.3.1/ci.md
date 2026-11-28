# P6.3.1 CI 与交付记录

代码提交：待提交后回填。
分支：`main`
远端仓库：`https://github.com/laoXuHome/LocalHub`

## 1. CI 运行

待 P6.3.1 代码推送后回填运行链接、运行 ID、结论和 Job。

## 2. Job 结果

| Job | 内容 | 结果 |
| --- | --- | --- |
| Go 质量与测试 | `gofmt`、`go vet`、`go test ./...`、静态编译 | 待回填 |
| 前端构建 | Vitest、TypeScript、Vite | 待回填 |
| P5.4 AMD64 集成验收 | AMD64 镜像、Compose、真实 Docker 回归 | 待回填 |
| P6.1 AMD64 本地备份验收 | 本地备份、容器卷、回归 | 待回填 |
| P6.2 AMD64 WebDAV 异地备份验收 | WebDAV 上传、重试、远程状态 | 待回填 |
| P6.3.1 恢复预览验收 | 恢复后端测试、API 契约、截图证据 | 待回填 |
| image | AMD64 镜像发布 | 待回填 |

## 3. Artifact

待回填 `p631-verification-<sha>` Artifact ID、大小和内容。

## 4. 本地预检

正式 CI 前的本地质量门已完成：

- `go test ./internal/backup -run TestRestore`：13 个 PASS。
- `go test ./internal/approle -run TestRestorePreview`：2 个 PASS。
- `go test ./...`：通过。
- `go vet ./...`：通过。
- `npm --prefix web test`：87 个测试通过。
- `npm --prefix web run build`：通过。
- AMD64 镜像、Compose 健康检查与 P5.4/P6.1/P6.2 回归以 CI 结果为准。
