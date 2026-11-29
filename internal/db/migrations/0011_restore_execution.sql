-- 0011_restore_execution：P6.3.2 本地恢复执行与失败回滚。
-- 任务状态持久化，容器重启后仍可查询；快照独立于普通备份保留策略。
-- 只记录恢复元数据，不保存任何密码、会话秘密或归档内容。

CREATE TABLE IF NOT EXISTS restore_snapshots (
    id           TEXT PRIMARY KEY,
    task_id      TEXT NOT NULL UNIQUE,
    state        TEXT NOT NULL CHECK (state IN ('creating', 'ready', 'failed')),
    created_at   TEXT NOT NULL,
    verified_at  TEXT NOT NULL DEFAULT '',
    size_bytes   INTEGER NOT NULL DEFAULT 0,
    sha256       TEXT NOT NULL DEFAULT '',
    file_count   INTEGER NOT NULL DEFAULT 0,
    error        TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_restore_snapshots_task
    ON restore_snapshots (task_id);

CREATE TABLE IF NOT EXISTS restore_tasks (
    id              TEXT PRIMARY KEY,
    backup_run_id   TEXT NOT NULL,
    scope           TEXT NOT NULL
                        CHECK (scope IN ('all', 'bookmarks_layouts', 'icons', 'config')),
    state           TEXT NOT NULL
                        CHECK (state IN ('idle', 'validating', 'snapshotting', 'ready',
                                         'restoring', 'verifying', 'rolling_back',
                                         'succeeded', 'failed', 'rollback_failed')),
    requested       TEXT NOT NULL DEFAULT '[]',
    selected        TEXT NOT NULL DEFAULT '[]',
    current_step    TEXT NOT NULL DEFAULT '',
    error           TEXT NOT NULL DEFAULT '',
    rollback_status TEXT NOT NULL DEFAULT ''
                        CHECK (rollback_status IN ('', 'not_needed', 'success', 'failed')),
    rollback_error  TEXT NOT NULL DEFAULT '',
    snapshot_id     TEXT NOT NULL DEFAULT '',
    started_at      TEXT NOT NULL,
    finished_at     TEXT NOT NULL DEFAULT '',
    created_at      TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_restore_tasks_state_created
    ON restore_tasks (state, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_restore_tasks_created
    ON restore_tasks (created_at DESC);
