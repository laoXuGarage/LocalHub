-- 0009_backup：P6.1 本地备份基础。
-- settings 单行保存备份目录、保留数量与自动计划；runs 保存每次执行及版本信息。
-- 备份文件本身不写入数据库，只记录可核对的元数据。

CREATE TABLE IF NOT EXISTS backup_settings (
    id                  INTEGER PRIMARY KEY CHECK (id = 1),
    backup_dir          TEXT NOT NULL DEFAULT '',
    retention           INTEGER NOT NULL DEFAULT 7 CHECK (retention BETWEEN 1 AND 365),
    schedule_mode       TEXT NOT NULL DEFAULT 'daily'
                            CHECK (schedule_mode IN ('daily', 'weekly', 'interval', 'manual')),
    schedule_time       TEXT NOT NULL DEFAULT '03:00',
    schedule_weekday    INTEGER NOT NULL DEFAULT 7 CHECK (schedule_weekday BETWEEN 1 AND 7),
    interval_minutes    INTEGER NOT NULL DEFAULT 1440 CHECK (interval_minutes BETWEEN 1 AND 10080),
    last_auto_at        TEXT NOT NULL DEFAULT '',
    updated_at          TEXT NOT NULL
);

INSERT OR IGNORE INTO backup_settings
    (id, backup_dir, retention, schedule_mode, schedule_time, schedule_weekday, interval_minutes, last_auto_at, updated_at)
VALUES
    (1, '', 7, 'daily', '03:00', 7, 1440, '', strftime('%Y-%m-%dT%H:%M:%SZ', 'now'));

CREATE TABLE IF NOT EXISTS backup_runs (
    id              TEXT PRIMARY KEY,
    status          TEXT NOT NULL CHECK (status IN ('running', 'success', 'failed')),
    trigger         TEXT NOT NULL CHECK (trigger IN ('manual', 'daily', 'weekly', 'interval')),
    started_at      TEXT NOT NULL,
    finished_at     TEXT NOT NULL DEFAULT '',
    file_name       TEXT NOT NULL DEFAULT '',
    size_bytes      INTEGER NOT NULL DEFAULT 0,
    sha256          TEXT NOT NULL DEFAULT '',
    schema_version  INTEGER NOT NULL DEFAULT 0,
    app_version     TEXT NOT NULL DEFAULT '',
    error           TEXT NOT NULL DEFAULT '',
    created_at      TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_backup_runs_status_finished
    ON backup_runs (status, finished_at DESC);
CREATE INDEX IF NOT EXISTS idx_backup_runs_started
    ON backup_runs (started_at DESC);
