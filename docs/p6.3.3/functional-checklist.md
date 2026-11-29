# P6.3.3 功能清单

## A. 恢复入口与版本选择

- [x] 备份管理界面提供“恢复”入口。
- [x] 只展示 `status=success` 的本地备份版本可恢复。
- [x] 每个成功版本显示版本 ID、备份时间、文件大小、成功状态、schema 版本。
- [x] 失败版本不显示恢复按钮。
- [x] 选择版本后进入恢复校验。

## B. 恢复校验与内容预览

- [x] 调用 P6.3.1 既有 `restore-preview` 接口。
- [x] 校验状态覆盖检查中、可恢复、版本不兼容、备份损坏、检查失败。
- [x] 展示备份实际内容及数量。
- [x] 支持 all / bookmarks_layouts / icons / config 四种范围。
- [x] “主动选择”与“实际纳入”分开显示，系统自动加入的 `database` 依赖明确。
- [x] 数量为零的范围标“不可用”并禁用 radio。
- [x] 预览期间不写入业务数据。

## C. 确认与执行

- [x] 二次确认展示备份版本、scope、实际纳入内容。
- [x] 必须勾选确认项才能执行。
- [x] 恢复前快照由后端既有机制自动创建，前端不绕过。
- [x] 提交中按钮禁用，避免重复提交。
- [x] 处理后端任务响应与 409 冲突。

## D. 状态与异常

- [x] 展示 validating / snapshotting / ready / restoring / verifying / rolling_back / succeeded / failed / rollback_failed。
- [x] `failed + not_needed` 显示“未写入业务数据”。
- [x] `failed + success` 显示“恢复失败，已自动回滚”。
- [x] `rollback_failed` 红色 `role=alert`，显示“保留快照与工作区，禁止删除/覆盖现场”。
- [x] 执行中显示 spinner 和“关闭/刷新不中断”。
- [x] 页面刷新后从持久化接口重建任务状态。
- [x] 最近任务列表可切换历史任务；执行中禁止切换。

## E. 权限与交互

- [x] 仅管理员可进入恢复流程。
- [x] 访客只显示“仅管理员可查看”，无恢复入口。
- [x] 后端 `requireAdmin` 仍生效，访客直接调用返回 401。
- [x] 桌面端和移动端均可操作。
- [x] AUTO / LIGHT / DARK 三主题正常。
- [x] 延续 LocalHub 现有视觉规范。
- [x] 校验失败、scope 不可用、执行冲突均有明确反馈。

## F. 非功能

- [x] Go 全量测试。
- [x] 前端全量测试。
- [x] TypeScript 类型检查。
- [x] 前端生产构建。
- [x] AMD64 镜像构建与 Compose 健康检查（CI `p633`）。
- [x] T12（CI `image` Job）。
- [x] P6.1 / P6.2 / P6.3.1 / P6.3.2 必要回归。
- [x] ARM64 构建记录；QEMU 运行非阻塞。
