# Backup 管理界面与截图记录

## 界面能力

`BackupSheet` 提供：

- 当前本地备份目录与可写状态；
- 成功版本数、失败记录数；
- 最近一次备份时间与结果；
- 下一次计划时间与 `Asia/Shanghai`；
- 手动“立即备份”；
- 刷新；
- 自动计划表单：目录、计划模式、时间、星期、间隔；
- 保留成功版本数量，默认 7；
- 历史版本列表：大小或失败状态、触发方式、时间、schema、错误文本；
- 执行中提示：`正在执行本地备份`、版本 ID、说明；
- 成功/失败提示；
- 仅管理员提示。

轮询每 5 秒；用户修改表单后，不会因为轮询覆盖正在编辑的值。

## 截图清单

| 文件 | 视口 | 主题 | 状态 |
|---|---|---|---|
| `docs/p6.1/browser/desktop-light-backup.png` | 1280×960 | LIGHT | 默认每日 03:00，1 个成功版本 |
| `docs/p6.1/browser/desktop-dark-backup.png` | 1280×960 | DARK | 桌面深色 |
| `docs/p6.1/browser/desktop-auto-backup.png` | 1280×960 | AUTO（本机解析为 light） | 桌面 AUTO |
| `docs/p6.1/browser/mobile-auto-backup.png` | 390×844 | AUTO | 移动端底部抽屉 |
| `docs/p6.1/browser/mobile-light-backup.png` | 390×844 | LIGHT | 移动端浅色 |
| `docs/p6.1/browser/mobile-dark-backup.png` | 390×844 | DARK | 移动端深色 |
| `docs/p6.1/browser/desktop-light-backup-failed.png` | 1280×960 | LIGHT | 7 成功 + 1 失败，失败行显示错误 |
| `docs/p6.1/browser/desktop-light-backup-running.png` | 1280×960 | LIGHT | 正在执行，版本 ID 与 spinner |

## 布局说明

- 桌面：双列，左计划、右历史；顶部状态卡横跨。
- 移动端：单列，面板从底部进入，底部导航第六项为“备份”。
- 520 px 以下表单进一步收为单列。
- 深色与浅色使用现有 CSS 变量；备份状态新增 `--ok`、`--danger` 语义色。

## 证据边界

这些截图来自真实 LocalHub 二进制与真实 API 的本地实例，用于证明 UI 渲染、主题与响应式布局。备份执行、归档、保留、失败隔离的真实性由 API/文件/数据库记录证明，不以截图为唯一依据。

## 截图预览

![桌面浅色](../browser/desktop-light-backup.png)

![桌面深色](../browser/desktop-dark-backup.png)

![桌面 AUTO](../browser/desktop-auto-backup.png)

![移动 AUTO](../browser/mobile-auto-backup.png)

![移动浅色](../browser/mobile-light-backup.png)

![移动深色](../browser/mobile-dark-backup.png)

![失败](../browser/desktop-light-backup-failed.png)

![执行中](../browser/desktop-light-backup-running.png)
