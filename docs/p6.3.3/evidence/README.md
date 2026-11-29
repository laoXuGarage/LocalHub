# P6.3.3 证据目录

本目录保存本地真实服务（`127.0.0.1:18094`，数据 `/tmp/p633-data`）的 API 证据。不是 mock。

| 文件 | 内容 |
| --- | --- |
| `p633-e2e.log` | `scripts/p633-ci.py` 最终运行日志 |
| `p633-summary.json` | 备份版本、空图标版本、四 scope、任务 ID、归档 SHA |
| `preview-all.json` | 含图标备份的 all 预览，icons=1、config=3 |
| `preview-bookmarks_layouts.json` | 书签与布局预览：bookmark=1、layouts=2 |
| `preview-empty-icons.json` | 不含图标备份的 icons 预览，available=false、count=0 |
| `task-all.json` | all 恢复 succeeded，snapshot.state=ready |
| `task-bookmarks_layouts.json` | bookmarks_layouts 恢复 succeeded，恢复书签与桌面/移动布局 |
| `task-icons.json` | icons 恢复 succeeded，rollback_status=not_needed |
| `task-config.json` | config 恢复 succeeded，实际纳入 database + config |
| `guest-denied.json` | 未登录调用恢复列表/预览返回 401 |

最终运行时间：2026-11-29 12:02（Asia/Shanghai），覆盖 all / bookmarks_layouts / icons / config。

截图位于 `../screenshots/`。`*-fixture.png` 为 `rollback_failed` 组件故障夹具，详见 `../known-limits.md`。
