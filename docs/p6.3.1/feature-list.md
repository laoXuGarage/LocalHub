# P6.3.1 功能清单：恢复校验与预览

> **R1 修正**：本文件保留 P6.3.1 首次交付行为；可用性与 scope 依赖已由 P6.3.1-R1 修正，验收以 [`../p6.3.1-r1-report.md`](../p6.3.1-r1-report.md) 为准。

批次：P6.3.1
版本记录：P6.3.1
实现日期：2026-11-29
范围：只读恢复前置能力；不执行恢复、不写入业务数据。

| 编号 | 功能 | 状态 | 实现位置 | 验收方式 |
| --- | --- | --- | --- | --- |
| F-01 | 只允许选择 `success` 且文件存在的本地备份版本 | 已完成 | `internal/backup/restore.go` | `TestRestorePreviewRunNotFoundAndFailed` |
| F-02 | 拒绝不存在、失败记录及文件名/路径异常版本 | 已完成 | `internal/backup/restore.go` | 版本不存在 404、失败版本 409 API 测试 |
| F-03 | 校验文件存在、非空、大小上限及记录大小一致 | 已完成 | `internal/backup/restore.go` | `TestRestorePreviewRejectsSHAFileCorruptionAndMissing` |
| F-04 | 校验归档整体 SHA-256 与备份记录一致 | 已完成 | `internal/backup/restore.go` | 同上；不匹配返回 `corrupted` |
| F-05 | 校验 TAR/GZIP 结构、条目顺序与清单 | 已完成 | `internal/backup/restore.go` | `TestRestorePreviewRejectsTruncatedTar` |
| F-06 | 拒绝路径穿越、符号链接、绝对路径、反斜杠、NUL、重复路径 | 已完成 | `internal/backup/restore.go` | `TestRestorePreviewRejectsPathTraversalAndSymlink`、重复条目测试 |
| F-07 | 拒绝清单外文件、非法图标扩展名与隐藏文件名 | 已完成 | `internal/backup/restore.go` | 路径/图标测试 |
| F-08 | 限制解压总量和条目数量 | 已完成 | `internal/backup/restore.go` | 常量 `maxRestoreExpanded`、`maxRestoreEntries` |
| F-09 | SQLite 在临时副本上只读打开并执行 `PRAGMA integrity_check` | 已完成 | `internal/backup/restore.go` | `TestRestorePreviewRejectsSQLiteIntegrityFailure` |
| F-10 | 校验数据库 `schema_migrations` 与备份清单一致 | 已完成 | `internal/backup/restore.go` | 数据库 schema 不一致测试 |
| F-11 | 识别格式版本与 schema 兼容性：兼容/可升级/不兼容/损坏 | 已完成 | `internal/backup/restore.go` | `TestRestorePreviewRejectsSchemaIncompatible`、`TestRestorePreviewMarksOlderSchemaUpgradeable` |
| F-12 | 识别书签、布局、图标、网络探测目标等可恢复内容 | 已完成 | `internal/backup/restore.go` | `TestRestorePreviewReadyAndContentScopes` |
| F-13 | 明确列出不包含的密码、会话、会话秘密及 WebDAV 密钥材料 | 已完成 | `internal/backup/restore.go`、`web/src/components/BackupSheet.tsx` | 预览 JSON `excluded`、前端“不包含”列表 |
| F-14 | 支持 `all`、`bookmarks_layouts`、`icons`、`config` 四种预览选择 | 已完成 | `internal/backup/restore.go`、`web/src/components/BackupSheet.tsx` | 后端 scope 测试、前端切换测试 |
| F-15 | 不可独立恢复内容明确标注依赖 SQLite 数据库 | 已完成 | `internal/backup/restore.go`、`web/src/components/BackupSheet.tsx` | 预览 JSON `requires`、界面依赖文案 |
| F-16 | 建立 `idle/inspecting/ready/incompatible/corrupted/failed` 状态 | 已完成 | `internal/backup/restore.go`、`web/src/backup.ts` | 状态文案测试、API 契约测试 |
| F-17 | 区分检查失败与备份损坏，未知内部错误记为 `failed` | 已完成 | `internal/backup/restore.go` | `TestRestorePreviewConcurrencyAndInternalFailureState` |
| F-18 | 恢复预览接口仅管理员可用，后端强制鉴权 | 已完成 | `internal/approle/backup_http.go`、`internal/approle/approle.go` | `TestRestorePreviewAdminOnlyAndContract` |
| F-19 | 同一实例恢复预览并发控制 | 已完成 | `internal/backup/manager.go`、`internal/backup/restore.go` | 并发测试、`restore_busy` 409 |
| F-20 | 检查失败不影响首页、书签、Docker、备份、WebDAV 接口 | 已完成 | 独立临时目录与只读检查 | `TestRestorePreviewCorruptionDoesNotBreakOtherAPIs` |
| F-21 | 前端展示版本、时间、大小、SHA、结构、数据库、schema、兼容性、数量与检查结果 | 已完成 | `web/src/components/BackupSheet.tsx` | 桌面/移动截图、前端构建 |
| F-22 | 前端只生成预览，不提供“执行恢复”入口 | 已完成 | `web/src/components/BackupSheet.tsx` | 界面文案与代码审查 |

## 本批未实现（范围约束）

| 项目 | 状态 | 说明 |
| --- | --- | --- |
| 实际恢复执行 | 未实现 | 明确禁止 |
| SQLite/图标/配置覆盖 | 未实现 | 明确禁止 |
| 恢复前快照与失败回滚 | 未实现 | 明确禁止 |
| WebDAV 远程文件直接恢复 | 未实现 | 明确禁止 |
| P6.3.2 及后续批次 | 未进入 | 等待项目负责人验收 |
