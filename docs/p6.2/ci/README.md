# P6.2 CI 证据

## 正式 CI

P6.2 正式容器验收已完成，六个 Job 全部成功：

- CI 运行：`46164743595`  
  https://github.com/laoXuHome/LocalHub/actions/runs/46164743595
- P6.2 Job：`P6.2 AMD64 WebDAV 异地备份验收`，Job ID `141040817619`，结果成功，耗时 1m11s  
  https://github.com/laoXuHome/LocalHub/actions/runs/46164743595/job/141040817619
- Artifact：`p62-verification-3201e82248dbc09b48a911a315a9f7874cf31234`，ID `15270719494`，大小 `20,877 bytes`  
  https://github.com/laoXuHome/LocalHub/actions/runs/46164743595/artifacts/15270719494
- 提交 SHA：`3201e82248dbc09b48a911a315a9f7874cf31234`

Job 使用 linux/amd64 镜像和 Compose，先完成健康检查，再启动仓库内 Python WebDAV 测试端点，执行：

- 默认关闭、密码脱敏、云元数据地址保存拦截
- 连接测试成功/错误密码
- 本地成功后自动上传，远程大小与 SHA-256 校验
- 本地失败阻断上传
- WebDAV 停止后本地 success、远程 failed、主服务 200
- 单版本重试、并发 202/409、成功后重复重试 409
- `docker compose restart` 后配置、run 与远程状态持久化

Artifact 中的 `verify.log` 显示全部 `PASS`；`p62-restart.json` 显示重启后 3 条 run、2 个远程文件及配置仍在。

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

正式容器验收以 GitHub Actions `p62` Job 与上述 Artifact 为准。

## P6.2-R1 整改 CI

- 整改提交：`0c3edd06958ae1303dfb57ee41bb22e85c5927c1`
- CI 运行：`46166765122`  
  https://github.com/laoXuHome/LocalHub/actions/runs/46166765122
- P6.2 Job：`141047107688`，结果成功  
  https://github.com/laoXuHome/LocalHub/actions/runs/46166765122/job/141047107688
- Artifact：`p62-verification-0c3edd06958ae1303dfb57ee41bb22e85c5927c1`，ID `15272391491`，大小 `20,941 bytes`  
  https://github.com/laoXuHome/LocalHub/actions/runs/46166765122/artifacts/15272391491
- 六个 Job 全部成功；Go Job 中三类云元数据地址保存/拨号拦截与 RFC1918/loopback 放行测试均 PASS；P6.2 容器验收全部 PASS。
