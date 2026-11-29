# P6.3.1-R1 功能清单：恢复预览范围与可用性修正

批次：P6.3.1-R1
实现日期：2026-11-29
范围：只修正恢复预览的内容可用性与 scope 依赖；不执行恢复。

| 编号 | 功能 | 状态 | 实现位置 | 验收方式 |
| --- | --- | --- | --- | --- |
| R1-F01 | 书签数量为 0 时 `bookmarks.available=false`、`count=0` | 已完成 | `internal/backup/restore.go` | `TestRestorePreviewZeroContentAvailabilityAndScopes` |
| R1-F02 | 布局总数为 0 时 `layouts.available=false`、`count=0` | 已完成 | `internal/backup/restore.go` | `TestRestorePreviewZeroContentAvailabilityAndScopes` |
| R1-F03 | 图标数量为 0 时 `icons.available=false`、`count=0` | 已完成 | `internal/backup/restore.go` | `TestRestorePreviewZeroContentAvailabilityAndScopes`；R1 API 样本 |
| R1-F04 | 必要配置数量为 0 时 `config.available=false`、`count=0` | 已完成 | `internal/backup/restore.go` | `TestRestorePreviewZeroContentAvailabilityAndScopes` |
| R1-F05 | 预览响应新增 `requested`，保留 `selected` | 已完成 | `internal/backup/restore.go`、`web/src/types.ts` | 全部 scope 的 R1 API 样本 |
| R1-F06 | `all` 只选择实际可用内容，空内容不纳入 | 已完成 | `internal/backup/restore.go` | `TestRestorePreviewReadyAndContentScopes`、`TestRestorePreviewZeroContentAvailabilityAndScopes` |
| R1-F07 | `bookmarks_layouts` 只主动选择实际存在的书签/布局，实际纳入自动补 `database` | 已完成 | `internal/backup/restore.go` | `TestRestorePreviewReadyAndContentScopes`、`TestRestoreContentScopeDependencies`、R1 API 样本 |
| R1-F08 | `config` 主动选择配置，实际纳入自动补 `database` | 已完成 | `internal/backup/restore.go` | `TestRestorePreviewReadyAndContentScopes`、`TestRestoreContentScopeDependencies`、R1 API 样本 |
| R1-F09 | `icons` 不携带数据库依赖 | 已完成 | `internal/backup/restore.go` | `TestRestoreContentScopeDependencies` |
| R1-F10 | 内容全为 0 的 scope 返回 `requested=[]`、`selected=[]` | 已完成 | `internal/backup/restore.go` | `TestRestorePreviewZeroContentAvailabilityAndScopes`、R1 图标样本 |
| R1-F11 | 前端按 `available` 禁用空 scope，并显示禁用原因 | 已完成 | `web/src/backup.ts`、`web/src/components/BackupSheet.tsx` | `web/src/backup.test.ts`、移动/桌面截图 |
| R1-F12 | 前端分别展示“主动选择”和“实际纳入” | 已完成 | `web/src/components/BackupSheet.tsx`、`web/src/style.css` | 桌面/移动截图 |
| R1-F13 | 自动补齐数据库时显示依赖说明 | 已完成 | `web/src/components/BackupSheet.tsx` | `desktop-light-dependency.png`、`mobile-light-dependency.png` |
| R1-F14 | 继续不提供“执行恢复”入口 | 已完成 | `web/src/components/BackupSheet.tsx` | 源码检查、截图 |
| R1-F15 | 预览不修改业务数据 | 已完成 | 只读预览路径 | `TestRestorePreviewDoesNotChangeData`、`checks/data-before-preview.txt` / `data-after-preview.txt` |

## 非目标

- 不实现实际恢复、快照、回滚或 WebDAV 直恢复。
- 不修改 P6.1 备份格式、P6.2 WebDAV 上传与重试。
- 不进入 P6.3.2。
- 不做与修正无关的重构。
