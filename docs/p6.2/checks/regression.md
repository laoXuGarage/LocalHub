# P6.2 回归与 CI 验收口径

## 1. 本地质量门

- `gofmt -l ./cmd ./internal`：空。
- `go vet ./...`：通过。
- `go test ./... -count=1`：通过（`internal/approle` 约 17s，`internal/backup` 约 1.2s）。
- `npm --prefix web test -- --run`：8 个文件、84 项通过。
- `npm --prefix web run build`：TypeScript + Vite 构建通过。

详见 `go-tests.txt`、`web-tests.txt`、`web-build.txt`。

## 2. P1–P5 与 P6.1 回归

P6.2 的 GitHub Actions Job 依赖链：

```text
go + web
  → p54（P1–P5 AMD64 集成验收，含 P5.4 回归）
  → p61（P6.1 AMD64 本地备份验收）
  → p62（P6.2 WebDAV 异地备份验收）
```

- P1–P5：由现有 `p54` Job 的真实 Compose 验收覆盖。
- P6.1：由现有 `p61` Job 的真实备份/保留/失败隔离/重启验收覆盖。
- P6.2 不修改 P6.1 本地成功判定、归档格式或七版本保留策略。

## 3. P6.2 CI 特有验收

`p62` Job 使用 `linux/amd64` 镜像与 Compose：

1. 启动 LocalHub（端口 18093）与 socket proxy，健康检查通过。
2. 在 Compose 默认网络启动 `python:3.12-alpine` 的仓库内 WebDAV 测试端点，URL `http://p62-webdav:18095`。
3. `scripts/p62-ci.py verify`：
   - 默认关闭与密码脱敏；
   - 169.254 地址 400；
   - 连接成功/错误密码；
   - 本地 success → 自动上传 → 远程大小/SHA 校验；
   - 本地失败阻断上传；
   - 停 WebDAV：本地 success + 远程 failed + 主服务正常；
   - 恢复后单版本重试 + 两个并发重试 202/409；
   - 重试不新增本地版本、成功后重复重试 409。
4. `docker compose restart` 后 `scripts/p62-ci.py after-restart`：
   - 配置、密码标记、最近测试时间、远程状态、远程文件数保留；
   - 首页/书签/Docker 仍正常。
5. Artifact：`p62-verification-<sha>`。

## 4. 证据边界

- 本地进程 + Python WebDAV 只作为本地预验收；正式容器证据以 GitHub Actions `p62` Job 与 Artifact 为准。
- WebDAV 测试端点是真实 HTTP 协议服务，但不是第三方云厂商；不声明为多云兼容性测试。
- P6.2 不等待 ARM64 QEMU；多架构 Job 独立运行。
