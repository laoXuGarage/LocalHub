# P6.2 密码脱敏与安全检查记录

## 1. 密码存储与接口

- 数据库只保存 `password_cipher`（AES-256-GCM）。
- API `WebDAVSettings` 只有 `password_set bool`；`GET/PUT/POST test` 响应均无 `password` 或密文。
- 空密码提交保留原密文；`clear_password=true` 才清除。
- 日志只在失败原因中记录 HTTP 状态或“WebDAV 请求失败”，不记录 `Authorization` 或密码。
- `scripts/p62-webdav.py` 只打印方法、路径与状态，不记录 Authorization。

实测：

```text
GET /api/admin/backup/webdav → 无 password 字段
PUT /api/admin/backup/webdav → 无 password 字段
POST /api/admin/backup/webdav/test（错误密码）→ 消息“认证或权限不足（HTTP 401）”，响应不含密码
远程失败 → remote_error 为 dial tcp ... connection refused，不含密码
```

## 2. 密钥

- `<DataDir>/.localhub-webdav.key` 32 bytes，0600；首次随机生成。
- 密钥不进入归档 manifest，避免“密文 + 密钥”同包。
- 初始化失败只把 WebDAV 标为 unavailable，不阻断本地备份。

## 3. 地址校验与 SSRF 边界

| 地址/特征 | 结果 |
|---|---|
| `http://127.0.0.1:18095` | 允许（loopback，测试/局域网场景） |
| RFC1918 `192.168.x.x` / `10.x.x.x` | 允许（局域网 NAS） |
| `http://169.254.169.254/latest` | 拒绝（IPv4 云元数据/链路本地），保存返回 400 |
| `http://100.100.100.200/latest` | 拒绝（阿里云元数据），保存返回 400 |
| `http://[fd00:ec2::254]/latest` | 拒绝（AWS IPv6 元数据），保存返回 400 |
| 非 http/https | 拒绝 |
| URL 内嵌用户名/密码 | 拒绝 |
| query/fragment | 拒绝 |
| 路径含 `..` | 拒绝 |
| 未指定/组播/保留地址 | 拒绝 |
| 重定向 | 禁止 |
| 代理 | 禁用 |

保存配置时 `Save` 调用 `checkHost`；每次请求前解析并逐 IP 检查，`safeDial` 在拨号前再次校验，且 `DialContext` 只连接已校验 IP，避免 DNS rebinding。新增 `TestWebDAVCloudMetadataBlockedAtDial` 验证三类地址在拨号阶段被拒绝；`TestWebDAVAllowsRFC1918AndLoopback` 验证 RFC1918/loopback 仍被允许。

## 4. 权限

- 4 个 WebDAV/重试接口全部经 `s.requireAdmin`；访客 401。
- 配置只有管理员可读；访客不能读取 URL、用户名、远程目录或密码状态。

## 5. 失败隔离

WebDAV 不可用时：

- 本地备份仍可创建并 success；
- 首页、书签、登录、Docker、本地备份接口正常；
- 远程失败只写远程列，不修改本地 `status`、不删除本地归档。
