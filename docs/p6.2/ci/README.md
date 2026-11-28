# P6.2 CI 证据

## 正式 CI

正式容器证据待 GitHub Actions `p62` Job 完成后回填：

- CI 运行链接
- p62 Job 链接/结果
- Artifact 名称、ID、大小
- 镜像构建与 Compose 健康检查日志
- 容器重启持久化证据

## 本地预演（非容器证据）

`local-dry-run/` 是在本地真实进程 + 真实测试 WebDAV 上运行 **同一份 `scripts/p62-ci.py`** 的预演，用于验证脚本逻辑，不作为 Docker/Compose 验收证据。

预演结果：

- default disabled PASS
- unsafe address PASS
- save/masking PASS
- connection success/failure PASS
- auto upload PASS
- local failure blocks upload PASS
- remote failure isolation PASS
- retry and concurrency PASS（202 + 409）
- restart persistence PASS

正式容器验收仍以 GitHub Actions `p62` Job 为准。
