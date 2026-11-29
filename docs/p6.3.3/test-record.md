# P6.3.3 测试记录

## 1. 本地代码质量

| 项目 | 命令 | 结果 |
| --- | --- | --- |
| Go 全量测试 | `go test ./... -count=1` | 全包通过；`internal/approle` 28.524s、`internal/backup` 7.175s |
| 前端全量测试 | `cd web && npm test` | 8 文件 / 95 tests 全 PASS；`backup.test.ts` 17 tests |
| TypeScript 类型检查 | `cd web && npm run build` | `tsc --noEmit` 通过 |
| 前端生产构建 | 同上 | 构建成功，产物 `index-CcrUZDT7.css` / `index-DclZ-VFG.js` |

## 2. P6.3.3 新增前端测试

`web/src/backup.test.ts` 增加 `P6.3.3 restore management presentation`：

1. 九种运行/终态均有说明，关键状态包含“尚未写入”“快照未完成”“可能已经修改”“表指纹”“人工抢救”等。
2. `failed + not_needed`、`failed + success`、`rollback_failed` 标题和说明严格区分。
3. 执行中（`verifying`）显示“任务执行中”，不得显示成功。

同时更新 `ready` → “可恢复”、`failed` → “检查失败”的既有断言。

## 3. 本地真实 API 验收

环境：`/tmp/localhub-p633`，数据 `/tmp/p633-data`，`127.0.0.1:18094`，真实 SQLite 与归档，不使用 mock。

`scripts/p633-ci.py` 最终运行结果：

```text
login PASS
empty-icons PASS 20261129T033031Z-cc1b22fa
icon-upload PASS
backup PASS 20261129T040224Z-1267a0f1 c0d67b3771c8a4d2
preview-all PASS icons 1 config 3
restore PASS all restore-20261129T040224Z-1de92a97
restore PASS bookmarks_layouts restore-20261129T040225Z-9d2bff67
restore PASS icons restore-20261129T040225Z-44e77b17
restore PASS config restore-20261129T040225Z-8b7e20db
restore-list PASS 20
refresh-query PASS
archive-unchanged PASS c0d67b3771c8a4d2
guest-denied PASS
P633 PASS
```

证据：

- `docs/p6.3.3/evidence/p633-e2e.log`
- `docs/p6.3.3/evidence/p633-summary.json`
- `docs/p6.3.3/evidence/preview-empty-icons.json`
- `docs/p6.3.3/evidence/preview-all.json`
- `docs/p6.3.3/evidence/preview-bookmarks_layouts.json`
- `docs/p6.3.3/evidence/task-all.json`
- `docs/p6.3.3/evidence/task-bookmarks_layouts.json`
- `docs/p6.3.3/evidence/task-icons.json`
- `docs/p6.3.3/evidence/task-config.json`
- `docs/p6.3.3/evidence/guest-denied.json`

同环境还运行 `scripts/p632-ci.py`：

- all 恢复 succeeded；
- bookmarks_layouts 恢复 succeeded；
- 真实 SQLite 触发器导致任务 failed + rollback success；
- 健康、书签读取、任务查询通过。

## 4. CI 验收

Run `46223057080`，提交 `1894d16a1166c55357af025a0be2b75132331143`，10/10 Job success。

- `Go 质量与测试`：Go 全量通过。
- `前端构建`：95 tests、TypeScript、构建通过。
- `多架构镜像与 T12 验证`：AMD64/ARM64 构建、T12 通过；ARM64 QEMU 记录但不阻塞。
- `P6.1`、`P6.2`、`P6.3.1`、`P6.3.1-R1`、`P6.3.2`：全部回归通过。
- `P6.3.3`：真实镜像与 Compose，`p632-ci.py` 回归后执行 `p633-ci.py`，覆盖 all / bookmarks_layouts / icons / config；重启容器后再次执行，全部 PASS。

Artifact `p633-verification-1894d16a1166c55357af025a0be2b75132331143`，ID `15294862896`。

CI 摘要与 e2e 日志复制到 `docs/p6.3.3/evidence/ci/`。

## 4. 验收项对照

| 验收项 | 结果 | 证据 |
| --- | --- | --- |
| 全量恢复 | 通过 | `task-all.json`；`desktop-light-success.png` |
| 书签与布局选择性恢复 | 通过 | `task-bookmarks_layouts.json`；p633 e2e `restore PASS bookmarks_layouts` |
| 图标选择性恢复 | 通过 | `task-icons.json`；`desktop-light-empty-icons.png` 证明零图标不可选 |
| 配置选择性恢复 | 通过 | `task-config.json`；任务列表 |
| 空内容范围不可选择 | 通过 | `preview-empty-icons.json`；`desktop-light-empty-icons.png` |
| 校验失败/备份损坏禁止执行 | 通过 | P6.3.1 测试：`TestRestorePreviewRejectsSHAFileCorruptionAndMissing`、`...TruncatedTar`、`...SQLiteIntegrityFailure`、`...SchemaIncompatible`、`...RunNotFoundAndFailed` |
| 执行中重复提交被阻止 | 通过 | Go `TestRestoreSecondRequestAndBackupAreRejectedWhileRunning`；前端 `isRestoreTaskTerminal` 与 `restoreActive` 禁用；执行期任务切换禁用 |
| 成功后展示结果 | 通过 | `desktop-light-success.png`；`task-all.json` |
| 失败且回滚成功展示 | 通过 | `desktop-light-failed-rollback-success.png`；p632 `task-rollback.json` |
| `rollback_failed` 展示 | 通过（组件故障夹具） | `restoreTaskResultTitle/Description` 测试；Go `TestRestoreRollbackFailureKeepsSnapshotAndWork`；`desktop-dark-rollback-failed-fixture.png`、`mobile-dark-rollback-failed-fixture.png` |
| 刷新后任务可查询 | 通过 | `refresh-query PASS`；CI 容器重启后 `p633-ci.py` 重跑 |
| 访客无恢复权限 | 通过 | `desktop-dark-guest.png`、`mobile-dark-guest.png`；未登录 API 401 |
| 原有备份/WebDAV/书签/Docker 不受影响 | 通过 | CI `p54`、`p61`、`p62`、`p631`、`p631r1`、`p632` 回归；本批后端无改动 |
| 桌面/移动 + 三主题 | 通过 | 下列截图 |
| 布局溢出/状态误显示/重复入口 | 通过 | 截图人工检查；恢复内容列增加 `min-width:0` 修复窄宽挤压 |

## 5. 截图清单

| 文件 | 内容 |
| --- | --- |
| `desktop-light-versions.png` | 桌面浅色：成功版本、版本 ID、恢复入口、任务列表 |
| `desktop-light-preview.png` | 桌面浅色：校验状态、内容数量、四 scope |
| `desktop-light-confirm.png` | 桌面浅色：二次确认 |
| `desktop-light-success.png` | 桌面浅色：恢复成功详情 |
| `desktop-light-failed-rollback-success.png` | 桌面浅色：失败且已自动回滚 |
| `desktop-light-empty-icons.png` | 桌面浅色：零图标范围不可用 |
| `desktop-dark-versions.png` | 桌面深色：版本列表 |
| `desktop-dark-preview.png` | 桌面深色：恢复校验 |
| `desktop-dark-guest.png` | 桌面深色：访客仅管理员可查看 |
| `desktop-dark-rollback-failed-fixture.png` | 桌面深色：`rollback_failed` 组件故障夹具 |
| `desktop-auto-preview.png` | 桌面 AUTO：恢复校验 |
| `mobile-auto-versions.png` | 移动 AUTO：版本与任务 |
| `mobile-auto-preview.png` | 移动 AUTO：校验 |
| `mobile-light-versions.png` | 移动浅色：版本与任务 |
| `mobile-light-preview.png` | 移动浅色：校验 |
| `mobile-light-confirm.png` | 移动浅色：二次确认纵向按钮 |
| `mobile-dark-versions.png` | 移动深色：版本与任务 |
| `mobile-dark-preview.png` | 移动深色：校验 |
| `mobile-dark-guest.png` | 移动深色：访客 |
| `mobile-dark-rollback-failed-fixture.png` | 移动深色：`rollback_failed` 严重说明 |

截图环境：桌面 1920×993 视口（截图 1800×931），移动 390×844 视口。服务为本地真实 `18094`；`*-fixture.png` 使用真实 `BackupSheet` 组件 + 故障注入 API 数据，仅用于无法在本地稳定制造的后端 `rollback_failed` 视觉证据，不代表生产后端状态。

## 6. 未执行/限制

- 浏览器内没有重新执行一次“提交恢复”后等待完成（恢复任务过快，真实 API 已完成同类执行）；二次确认和按钮状态通过真实页面截图 + API 日志共同证明。
- ARM64 QEMU 运行在 CI 中标记为非阻塞；只记录 ARM64 构建结果，不阻塞本批验收。
- CI Run / Jobs / Artifacts 结果见 `docs/p6.3.3/ci.md`，最终以 GitHub Actions 回填为准。
