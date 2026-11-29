# P6.3.1-R1 安全检查

## 1. 权限边界

- 恢复预览接口仍要求管理员会话：`POST /api/admin/backup/runs/{id}/restore-preview`。
- 前端“备份”面板仅管理员可查看；访客看到登录提示。
- R1 未新增匿名接口、未放宽 scope 参数校验、未新增恢复执行入口。

## 2. 只读保证

R1 只改预览返回的可用性与选择语义，没有新增写路径：

- 不写当前 SQLite 数据库。
- 不覆盖图标目录、配置文件或备份目录。
- 不创建快照，不执行回滚。
- 不实现 WebDAV 远程直恢复。
- 预览解包只进入临时目录，结束后清理。

## 3. 归档与输入安全

保留 P6.3.1 的校验与限制：

- 归档最大 `8 << 30` 字节，展开后最大 `16 << 30` 字节，最大 `200000` 个条目。
- 最低 schema `9`；R1 样本为 schema `v10`，兼容性 `compatible`。
- SHA-256、TAR/GZIP 结构、条目哈希、路径穿越、符号链接、重复条目、非法文件类型、必需文件、SQLite `PRAGMA integrity_check` 均保留。
- scope 只接受 `all | bookmarks_layouts | icons | config`；非法值仍拒绝。

## 4. 敏感信息排除

预览继续声明归档不包含：

- 管理员明文密码（只保存 bcrypt 哈希）。
- 登录会话（生成快照时删除 `sessions` 与 `login_attempts`）。
- 服务端会话秘密。
- WebDAV 明文密码（只保存加密配置）。
- WebDAV 加密密钥（位于数据目录，不进入归档）。

这些排除项不因 R1 的 `requested`/`selected` 字段变化而变化。

## 5. 数据不变验证

对预览前后数据目录内所有普通文件（排除 SQLite 运行时 `-wal`/`-shm`）记录路径、大小和 SHA-256：

- 预览前：[`checks/data-before-preview.txt`](checks/data-before-preview.txt)
- 预览后：[`checks/data-after-preview.txt`](checks/data-after-preview.txt)
- `diff` 为空。

## 6. 范围声明

R1 未修改 P6.1 备份创建、保留策略、P6.2 WebDAV 上传/重试/加密，也未进入 P6.3.2。没有实际恢复、快照、回滚或 WebDAV 直恢复能力。
