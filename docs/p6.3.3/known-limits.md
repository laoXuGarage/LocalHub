# P6.3.3 已知限制与未完成事项

## 已完成

- 恢复入口、版本选择、版本 ID、只读校验、内容数量、四 scope、依赖分离。
- 二次确认、执行提交、重复提交禁用、执行期全入口互斥。
- 九种任务状态说明、成功/失败回滚/未写入/rollback_failed 区分。
- 持久化任务列表、任务切换、刷新查询。
- 管理员/访客权限、桌面/移动、AUTO/LIGHT/DARK。
- 前端 95 tests、TypeScript、生产构建、Go 全量、真实 API 四 scope、P6.3.2 回归。
- P6.3.3 专用 CI Job 与 Artifact 配置。

## 已知限制

1. **`rollback_failed` 截图来自组件故障夹具**
   本地测试环境没有制造出真实的后端回滚失败。为避免伪造后端任务，`desktop-dark-rollback-failed-fixture.png` 与 `mobile-dark-rollback-failed-fixture.png` 使用真实 `BackupSheet` 组件 + 故障注入 API 数据渲染。真实后端 `rollback_failed` 的持久化与现场保留由 Go 测试 `TestRestoreRollbackFailureKeepsSnapshotAndWork` 覆盖。

2. **执行中截图未单独提供**
   本地恢复通常在几十毫秒完成，浏览器难以稳定截取 `restoring`。执行期互斥由以下方式覆盖：
   - Go：`TestRestoreSecondRequestAndBackupAreRejectedWhileRunning`；
   - 前端：`isRestoreTaskTerminal` 测试与 `restoreActive` 禁用逻辑；
   - API：恢复成功后任务字段与前端刷新一致。

3. **截图与最终 API 证据不是同一次恢复任务**
   截图拍摄于本地 03:31–11:55 的界面验证；最终 `p633-ci.py` 于 12:02 运行。两者使用同一构建和同一套 UI，任务 ID 不完全相同。验收以截图证明布局/状态，以 `evidence/*.json` 证明接口结果。

4. **ARM64 不阻塞**
   CI 继续构建 ARM64 并记录镜像，但 QEMU 运行步骤 `continue-on-error`，不等待其通过，不作为本批验收阻塞项。

5. **CI 记录提交使用 `[skip ci]`**
   正式验收 Run `46223057080` 对应提交 `1894d16`（界面 + 四范围验收脚本）。随后仅追加 CI 结果记录与证据摘要的提交标记 `[skip ci]`，不再触发完整流水线；功能代码以 `255e567` 界面提交加 `1894d16` 验收脚本为准。

## 未进入范围

- 未新增 WebDAV 远程恢复或远程备份下载恢复。
- 未新增 scope，未修改数据库恢复策略。
- 未修改账户、书签、Docker、LAN/WAN。
- 未进入 P6.3.4、P7 或通知/系统设置。
- 未引入审批、角色或企业级复杂流程。

## 停止

P6.3.3 完成后停止施工，等待项目负责人检查代码提交、报告、测试证据、CI Jobs 与 Artifacts 后验收。
