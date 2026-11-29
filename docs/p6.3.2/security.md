# P6.3.2 安全检查

## 1. 鉴权与权限

- 启动恢复、任务列表、任务详情均挂在 `/api/admin/` 管理员路由。
- `TestRestoreExecutionAdminOnlyAndPersistedStatus` 验证访客 `401`、未确认 `400`、错误 SHA `400`、非法 scope `400`。
- 前端备份面板只对管理员开放；访客只能看到错误/登录提示，无法读取恢复快照、文件内容或内部错误。
- 恢复任务由当前管理员会话发起；执行和查询都经过后端鉴权，不能靠前端隐藏绕开。

## 2. 敏感数据

恢复前快照与恢复流程明确排除：

| 敏感项 | 处理 |
| --- | --- |
| 管理员明文密码 | 不保存明文；数据库只有 bcrypt 哈希，快照保留哈希但不覆盖当前凭据 |
| 历史登录会话 | 快照生成后删除 `sessions` |
| 登录尝试 | 快照生成后删除 `login_attempts` |
| 会话秘密 | 服务端秘密不进入归档/快照 |
| WebDAV 明文密码 | 只保存加密配置，归档不含明文 |
| WebDAV 加密密钥 | 位于数据目录，不进入归档/快照 |
| 恢复日志/错误 | 只写任务 ID、scope、阶段、错误文本，不写密码、token、密钥 |

`TestRestoreAllSuccessSnapshotAndCredentialIsolation` 断言：

- `admin_users.password_hash` 恢复前后相同。
- `sessions.token_hash` 恢复前后相同。
- 快照数据库 `sessions`、`login_attempts` 计数为 0。
- 快照字节中不含测试明文管理员密码。
- 快照状态 `ready`。

## 3. 归档安全

沿用 P6.3.1 的检查，不绕过：

- 归档最大 `8 << 30` 字节；展开后最大 `16 << 30` 字节；最多 `200000` 条目。
- SHA-256、TAR/GZIP 结构、条目哈希、清单一致性。
- 禁止路径穿越、符号链接、硬链接、重复条目、非法文件类型。
- 必需文件（manifest、database）齐全。
- SQLite `PRAGMA integrity_check`。
- 最低 schema `9`，不兼容/损坏拒绝执行。

归档只解压到 `restore-work/<taskID>`，不直接解压到正式数据目录。

## 4. 写入安全

- 数据库恢复在单事务内执行，失败自动 `Rollback`。
- 只复制 `bookmarks`、`bookmark_layouts`、`network_targets`，不整库替换。
- `admin_users`、`sessions`、`login_attempts`、备份与恢复元数据表永不复制。
- 图标先暂存旧目录，再原子 rename；失败尝试还原并进入回滚。
- 恢复后校验表指纹、未选表指纹、引用关系、图标指纹、原始备份 SHA。
- 原始备份只读，恢复前后 SHA-256 不变。

## 5. 并发与状态

- `restoreMu` 防止预览/恢复并发；`dataMu` 防止备份与恢复并发。
- 恢复期间第二次恢复或手动备份返回冲突。
- 任务状态持久化到 SQLite，不依赖前端内存。
- 执行期间重复提交按钮禁用；后端仍以互斥锁和任务状态双重拒绝。
- 当前代码已经具备启动时中断恢复收尾机制：服务启动时后台扫描所有非终态恢复任务。
- `validating / snapshotting / ready` 直接 `failed + not_needed`，并明确记录尚未写入。
- `restoring / verifying / rolling_back` 必须校验恢复前快照，按原始 `selected` 选择性回滚；快照不可用或回滚失败进入 `rollback_failed + rollback_status=failed`，保留现场等待人工抢救。
- 启动收尾完成前 `restoreMu + dataMu` 一直持有，新的备份、恢复、预览返回 409；收尾不安全时永久保持写锁。
- 健康检查、书签读取、备份概览、恢复任务查询等只读接口不受影响。

## 6. 快照保留

- 快照目录 `restore-snapshots/` 与普通备份 `backups/` 分离。
- 普通保留策略只删除 `backups/localhub-backup-*.tar.gz` 与对应 run 记录。
- 恢复成功、失败回滚后均保留快照。
- 回滚失败保留快照与工作区，供人工抢救。
- 启动时发现快照缺失、损坏、SHA 不匹配或无法读取，不伪造回滚成功，任务进入 `rollback_failed`。
- `TestRestoreSnapshotSurvivesBackupRetention` 验证保留策略清理旧备份后快照仍存在。

## 7. 范围声明

未实现：

- WebDAV 远程归档直接下载恢复。
- 自动定期恢复。
- 多用户、公开注册。
- 修改 Docker 只读权限边界。
- 删除原始备份或恢复前快照。

未修改 P6.1 本地备份策略与 P6.2 WebDAV 上传、重试、远程状态逻辑。
