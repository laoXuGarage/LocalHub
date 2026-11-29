# P6.3.2 CI 记录

功能代码提交：`5e5ebc30cf4948c533f67eb3df883ea336e6619e`
R1 最终代码 HEAD：`22c630b3732dfe912201e8781be2f249946abda1`
P6.3.2 文档/CI 触发提交：`cfd98196786a71e9d84a1de169b5018395a6b854`
工作流：`.github/workflows/ci.yml`
新增 Job：`p632`

## 1. 远端运行结果

| 项 | 值 |
| --- | --- |
| Run ID | `46213546478` |
| Run URL | https://github.com/laoXuHome/LocalHub/actions/runs/46213546478 |
| 触发 | `push`，head `cfd98196786a71e9d84a1de169b5018395a6b854` |
| 状态 | `completed` |
| 结论 | `success` |
| 总 Job | 9，全部成功 |
| P6.3.2 Artifact | `p632-verification-cfd98196786a71e9d84a1de169b5018395a6b854` |
| Artifact ID | `15290952932` |
| Artifact 大小 | `1,364,867` bytes |
| Artifact 下载 | https://api.github.com/repos/laoXuHome/LocalHub/actions/artifacts/15290952932/zip |

## 2. Jobs

| Job | ID | 结论 | 链接 |
| --- | --- | --- | --- |
| Go 质量与测试 | `141192377837` | success | https://github.com/laoXuHome/LocalHub/actions/runs/46213546478/job/141192377837 |
| 前端构建 | `141192378002` | success | https://github.com/laoXuHome/LocalHub/actions/runs/46213546478/job/141192378002 |
| P5.4 AMD64 集成验收 | `141192530629` | success | https://github.com/laoXuHome/LocalHub/actions/runs/46213546478/job/141192530629 |
| 多架构镜像与 T12 验证 | `141192530657` | success | https://github.com/laoXuHome/LocalHub/actions/runs/46213546478/job/141192530657 |
| P6.3.1 恢复预览验收 | `141192530677` | success | https://github.com/laoXuHome/LocalHub/actions/runs/46213546478/job/141192530677 |
| P6.3.1-R1 恢复范围修正验收 | `141192530694` | success | https://github.com/laoXuHome/LocalHub/actions/runs/46213546478/job/141192530694 |
| P6.1 AMD64 本地备份验收 | `141192817412` | success | https://github.com/laoXuHome/LocalHub/actions/runs/46213546478/job/141192817412 |
| P6.2 AMD64 WebDAV 异地备份验收 | `141193321206` | success | https://github.com/laoXuHome/LocalHub/actions/runs/46213546478/job/141193321206 |
| P6.3.2 恢复执行与失败回滚验收 | `141193662895` | success | https://github.com/laoXuHome/LocalHub/actions/runs/46213546478/job/141193662895 |

`p632` 的可见步骤（含 setup/post）全部成功，关键步骤为：

- 恢复后端与 HTTP 测试。
- 构建 linux/amd64 镜像。
- Compose 启动与 `/health`。
- 真实恢复、选择性恢复与数据库失败回滚。
- 容器重启后查询任务状态。
- 生成摘要与上传 Artifact。

## 3. 容器内真实端到端

| 场景 | 结果 |
| --- | --- |
| 登录并创建真实备份 | PASS，run `20261129T020421Z-8babdcf3` |
| `all` 恢复 | PASS，任务 `restore-20261129T020421Z-a967e183` |
| `bookmarks_layouts` 选择性恢复 | PASS，任务 `restore-20261129T020422Z-7c7d4e41` |
| 真实 SQLite 触发器写入失败并自动回滚 | PASS，任务 `restore-20261129T020422Z-950bc33d` |
| 失败后 `/health`、书签读取、任务状态 | PASS |
| 容器重启后查询 | PASS，3 个终态任务可查 |

CI 回滚任务：

```text
state=failed
rollback_status=success
error=数据库恢复失败：复制 bookmarks 表失败：constraint failed: p632 real restore write failure (1811)
snapshot.state=ready
snapshot.size_bytes=176128
```

CI 日志：

```text
restore all PASS restore-20261129T020421Z-a967e183
restore bookmarks_layouts PASS restore-20261129T020422Z-7c7d4e41
restore failure + rollback PASS restore-20261129T020422Z-950bc33d
health/read/state persistence PASS
restart task state persistence PASS 3
```

Artifact 内含 `e2e.log`、`restart.log`、`summary.txt`、`task-*.json`、`after-*.json`、`compose-*`、`docs/p6.3.2/evidence` 与六张截图。

## 4. 门禁结论

- Go 全量测试、`gofmt`、`go vet`：通过。
- 前端测试、TypeScript、生产构建：通过。
- AMD64 镜像构建：通过。
- Compose 健康检查：通过。
- P5.4、P6.1、P6.2、P6.3.1、P6.3.1-R1 回归：全部成功。
- 真实全部恢复、选择性恢复、失败回滚、重启查询：通过。
- ARM64 QEMU 未作为阻塞项，`多架构镜像与 T12 验证` 成功。

## 5. P6.3.2-R1 最终 Run

R1 最终代码 HEAD：`22c630b3732dfe912201e8781be2f249946abda1`
功能提交：`7c8adc60bea2b6ed0621b8613814f848c74a6b31`
工作流：`.github/workflows/ci.yml`，`p632` Job 增加独立 R1 真实中断步骤。

| 项 | 值 |
| --- | --- |
| Run ID | `46217077251` |
| Run URL | https://github.com/laoXuHome/LocalHub/actions/runs/46217077251 |
| 触发 | `push`，head `22c630b3732dfe912201e8781be2f249946abda1` |
| 状态 | `completed` |
| 结论 | `success` |
| 总 Job | 9，全部成功 |
| P6.3.2 Artifact | `p632-verification-22c630b3732dfe912201e8781be2f249946abda1` |
| Artifact ID | `15292985912` |
| Artifact 大小 | `1,367,783` bytes |
| Artifact 下载 | https://api.github.com/repos/laoXuHome/LocalHub/actions/artifacts/15292985912/zip |

| Job | ID | 结论 |
| --- | --- | --- |
| 前端构建 | `141203495158` | success |
| Go 质量与测试 | `141203495315` | success |
| P5.4 AMD64 集成验收 | `141203652329` | success |
| 多架构镜像与 T12 验证 | `141203652309` | success |
| P6.3.1 恢复预览验收 | `141203652320` | success |
| P6.3.1-R1 恢复范围修正验收 | `141203652308` | success |
| P6.1 AMD64 本地备份验收 | `141203957761` | success |
| P6.2 AMD64 WebDAV 异地备份验收 | `141204435365` | success |
| P6.3.2 恢复执行与失败回滚验收 | `141204724646` | success |

`p632` 关键步骤全部成功：

- `恢复后端与 HTTP 测试`：`TestRestore*` 与 `TestP632R1*` 全部 PASS。
- `P6.3.2-R1 真实进程中断与启动收尾测试`：8 个真实中断阶段、3 个快照不可用场景、启动门闩与手动门闩全部 PASS。
- AMD64 镜像构建、Compose 启动与 `/health`。
- 真实全部恢复、选择性恢复、数据库失败回滚。
- 容器重启后查询 3 个终态任务。
- 生成摘要并上传 Artifact。

CI 内真实 e2e：

| 场景 | 结果 |
| --- | --- |
| 登录并创建真实备份 | PASS，run `20261129T024931Z-3e10abad` |
| `all` 恢复 | PASS，任务 `restore-20261129T024932Z-83673db6` |
| `bookmarks_layouts` 选择性恢复 | PASS，任务 `restore-20261129T024932Z-3703c212` |
| 真实 SQLite 触发器失败并自动回滚 | PASS，任务 `restore-20261129T024932Z-ffeacb2a` |
| 失败后健康检查、书签读取、状态持久化 | PASS |
| 容器重启后查询 | PASS，3 个终态任务可查 |

CI 日志摘要：

```text
go test ./internal/backup -run 'TestP632R1' PASS
--- PASS: TestP632R1RealProcessInterrupts
--- PASS: TestP632R1InvalidSnapshotBecomesRollbackFailed
--- PASS: TestP632R1UnsafeStartupKeepsGateAndReads
--- PASS: TestP632R1RecoveryGateRejectsWrites
--- PASS: TestP632R1StartupRecoveryHealthAndBookmarks
e2e: backup/restore all/selective/failure rollback PASS
restart: 3 tasks PASS
```

Artifact 关键文件已归档到 [`evidence/r1-ci/`](evidence/r1-ci/)：`summary.txt`、`restore-recovery-tests.log`、`e2e.log`、`restart.log`、`task-*.json`。

## 6. 首次 R1 Run 的测试竞争与修正

首次 Run `46216470546`（head `7c8adc6`）的 `p632` Job `141202979165` 在 `恢复后端与 HTTP 测试` 步骤失败：

```text
restore_test.go:107: zero content preview =  restore preview already running
--- FAIL: TestRestorePreviewZeroContentAvailabilityAndScopes
```

原因不是恢复逻辑，而是测试 `waitRun` 只看数据库终态记录，未等备份执行器释放 `restoreMu`；终态写入先于锁释放，CI 上出现毫秒级竞争，下一次预览拿到 `ErrRestoreBusy`。修正为终态后轮询 `restoreMu.TryLock`，确认释放再返回（提交 `22c630b`，仅测试文件）。

该失败 Run 保留为真实记录；最终 Run `46217077251` 全部 9 个 Job 成功。
