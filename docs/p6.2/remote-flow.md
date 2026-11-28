# P6.2 远程上传流程

## 1. 固定执行顺序

每一次本地备份（手动或自动）都走同一条路径：

```text
开始本地备份
  → VACUUM INTO 一致性快照
  → 写 .partial 归档
  → tar/数据库完整性校验
  → rename 为最终归档
  → 写 backup_runs.status=success
  → 应用七版本保留（只统计 success）
  → WebDAV 未启用：remote_status=not_configured，结束
  → WebDAV 已启用：remote_status=pending
  → 获取远程上传占用（remoteMu）
  → 再次校验本地文件存在、大小、归档完整性、SHA-256
  → remote_status=uploading，remote_attempts+1
  → PUT / GET 校验远程大小与 SHA-256
  → remote_status=success / failed
  → 释放远程占用
结束
```

关键点：

- 本地创建、完整性验证、`status=success` 都在远程上传之前完成。
- 本地失败直接结束，不产生 WebDAV 网络请求。
- 未启用只写 `not_configured`，不产生网络请求。
- 远程失败只写远程列，不修改 `backup_runs.status`，不删除/改写本地归档。

## 2. 远程客户端行为

`internal/backup/webdav_client.go` 使用标准库 HTTP，不引入第三方 WebDAV SDK：

1. `parseWebDAVURL`：只允许 http/https；拒绝内嵌用户名/密码、query、fragment、`..`。
2. `validatedIPs`：解析域名并逐个 IP 检查；阻断未指定、链路本地、云元数据（169.254/16、100.100.100.200、fd00:ec2::254）、组播、保留地址；允许 RFC1918 私网与 loopback，以支持局域网 NAS。
3. `safeDial`：只连接已校验的 IP，避免 DNS rebinding；禁用代理与重定向。
4. 连接测试：逐级 `MKCOL` 远程目录（405 视为已存在），再 `PROPFIND` 确认可访问。
5. 上传：先 `GET` 同名远端文件；若大小与 SHA-256 已一致，直接成功，不重复 `PUT`。
6. `PUT` 后 `GET` 重新计算 SHA-256；大小与哈希都一致才返回成功。

远程路径为“服务器地址路径 + `remote_dir` + 本地归档文件名”。同一版本重试使用同一路径，幂等覆盖，不生成第二个文件名。

## 3. 失败与重试

- 自动失败：`remote_status=failed`，保留 `remote_error` 与 `remote_attempts=1`。
- 管理员调用 `POST /api/admin/backup/runs/{id}/remote-retry`：
  - 只允许本地 `status=success` 且远程非 `success`/非 `uploading` 的版本；
  - 重新校验已有本地文件与归档完整性，**不创建新的本地备份**；
  - `TryLock` 占用 `remoteMu`；占用中返回 409 `remote_busy`；
  - 已成功返回 409 `remote_already_success`；
  - 本地文件缺失返回 404 `backup_file_missing`；
  - 完整性失败返回 409 `backup_integrity_failed`；
  - 接受时返回 202/pending，后台复用原文件上传。
- 重试成功后 `remote_attempts` 至少为 2，本地 runs 数不变。
- 服务重启时 `RecoverRemoteInterrupted` 将遗留 `uploading` 版本标为 failed，错误为“服务重启，远程上传中断”，不触碰本地 success。

## 4. 并发边界

- 本地备份执行由 `Manager.running` 互斥；同一时刻只允许一个本地备份。
- 远程上传有独立的 `remoteMu`，限制手动重试与后台上传重叠。
- 自动上传在本地备份执行路径内完成；它会延长该次“备份任务”的占用时间，但本地状态在远程开始前已经是 success。这一取舍写入已知限制。

## 5. 可观测性

- 每个版本独立显示远程 badge：未配置/等待上传/上传中/上传成功/上传失败。
- 本地成功 + 远程失败时固定文案：“本地备份成功，异地备份失败”。
- 远程历史显示远程路径、失败原因、尝试次数。
- 失败版本提供“重试上传”入口；本批不建独立通知中心，使用页面状态与 Toast。
