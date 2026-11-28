-- 0010_webdav：P6.2 可选 WebDAV 异地备份。
-- 配置与本地备份设置分离，密码只保存 AES-GCM 密文；远程状态独立于本地 run 状态。
-- 远程状态字段不覆盖 status，远程失败不会把本地成功版本改成 failed。

CREATE TABLE IF NOT EXISTS backup_webdav_settings (
    id                  INTEGER PRIMARY KEY CHECK (id = 1),
    enabled             INTEGER NOT NULL DEFAULT 0 CHECK (enabled IN (0, 1)),
    url                 TEXT NOT NULL DEFAULT '',
    username            TEXT NOT NULL DEFAULT '',
    password_cipher     TEXT NOT NULL DEFAULT '',
    remote_dir          TEXT NOT NULL DEFAULT '/localhub-backups',
    last_test_at        TEXT NOT NULL DEFAULT '',
    last_test_ok        INTEGER NOT NULL DEFAULT 0 CHECK (last_test_ok IN (0, 1)),
    last_test_error     TEXT NOT NULL DEFAULT '',
    updated_at          TEXT NOT NULL
);

INSERT OR IGNORE INTO backup_webdav_settings
    (id, enabled, url, username, password_cipher, remote_dir, last_test_at, last_test_ok, last_test_error, updated_at)
VALUES
    (1, 0, '', '', '', '/localhub-backups', '', 0, '', strftime('%Y-%m-%dT%H:%M:%SZ', 'now'));

ALTER TABLE backup_runs ADD COLUMN remote_status TEXT NOT NULL DEFAULT '';
ALTER TABLE backup_runs ADD COLUMN remote_path TEXT NOT NULL DEFAULT '';
ALTER TABLE backup_runs ADD COLUMN remote_started_at TEXT NOT NULL DEFAULT '';
ALTER TABLE backup_runs ADD COLUMN remote_finished_at TEXT NOT NULL DEFAULT '';
ALTER TABLE backup_runs ADD COLUMN remote_size_bytes INTEGER NOT NULL DEFAULT 0;
ALTER TABLE backup_runs ADD COLUMN remote_sha256 TEXT NOT NULL DEFAULT '';
ALTER TABLE backup_runs ADD COLUMN remote_error TEXT NOT NULL DEFAULT '';
ALTER TABLE backup_runs ADD COLUMN remote_attempt_at TEXT NOT NULL DEFAULT '';
ALTER TABLE backup_runs ADD COLUMN remote_attempts INTEGER NOT NULL DEFAULT 0;

CREATE INDEX IF NOT EXISTS idx_backup_runs_remote_status
    ON backup_runs (remote_status, remote_attempt_at DESC);
