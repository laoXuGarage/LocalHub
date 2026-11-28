package backup

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/laoXuHome/LocalHub/internal/datadir"
	"github.com/laoXuHome/LocalHub/internal/db"
)

var (
	timePattern = regexp.MustCompile(`^([01]\d|2[0-3]):([0-5]\d)$`)
)

// Store 管理 backup_settings 与 backup_runs。备份文件只通过元数据表被发现。
type Store struct {
	DB *db.DB
}

func ts(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

func parseTS(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}
	}
	return t
}

// Init 完成首次设置落库：备份目录默认为 <dataDir>/backups，最近自动计划基准为当前时间。
// 已存在的设置不会被覆盖，容器重启后计划与历史保持原样。
func (s *Store) Init(ctx context.Context, dataDir string, now time.Time) (Settings, error) {
	cur, err := s.Get(ctx)
	if err != nil {
		return Settings{}, err
	}
	changed := false
	if strings.TrimSpace(cur.BackupDir) == "" {
		cur.BackupDir = filepath.Join(dataDir, "backups")
		changed = true
	}
	if cur.LastAutoAt == "" {
		cur.LastAutoAt = ts(now)
		changed = true
	}
	if changed {
		if _, err := s.DB.SQL.ExecContext(ctx, `
			UPDATE backup_settings SET backup_dir = ?, last_auto_at = ?, updated_at = ? WHERE id = 1`,
			cur.BackupDir, cur.LastAutoAt, ts(now)); err != nil {
			return Settings{}, fmt.Errorf("初始化备份设置失败：%w", err)
		}
		cur.UpdatedAt = ts(now)
	}
	return cur, nil
}

// Get 读取唯一一行设置。迁移已保证行存在。
func (s *Store) Get(ctx context.Context) (Settings, error) {
	var out Settings
	var mode string
	err := s.DB.SQL.QueryRowContext(ctx, `
		SELECT backup_dir, retention, schedule_mode, schedule_time, schedule_weekday,
		       interval_minutes, last_auto_at, updated_at
		FROM backup_settings WHERE id = 1`).Scan(
		&out.BackupDir, &out.Retention, &mode, &out.ScheduleTime,
		&out.ScheduleWeekday, &out.IntervalMinutes, &out.LastAutoAt, &out.UpdatedAt)
	if err != nil {
		return Settings{}, fmt.Errorf("读取备份设置失败：%w", err)
	}
	out.ScheduleMode = ScheduleMode(mode)
	return out, nil
}

// SaveSettings 校验并持久化完整设置；备份目录必须位于允许数据根内。
func (s *Store) SaveSettings(ctx context.Context, in SettingsInput, allowedRoot string, now time.Time) (Settings, error) {
	mode := ScheduleMode(strings.TrimSpace(string(in.ScheduleMode)))
	if mode != ModeDaily && mode != ModeWeekly && mode != ModeInterval && mode != ModeManual {
		return Settings{}, fmt.Errorf("%w：不支持的自动计划", ErrInvalidSettings)
	}
	if in.Retention < 1 || in.Retention > 365 {
		return Settings{}, fmt.Errorf("%w：保留数量必须在 1-365 之间", ErrInvalidSettings)
	}
	timeStr := strings.TrimSpace(in.ScheduleTime)
	if !timePattern.MatchString(timeStr) {
		return Settings{}, fmt.Errorf("%w：计划时间必须是 HH:MM", ErrInvalidSettings)
	}
	if in.ScheduleWeekday < 1 || in.ScheduleWeekday > 7 {
		return Settings{}, fmt.Errorf("%w：每周计划必须选择周一至周日", ErrInvalidSettings)
	}
	if in.IntervalMinutes < 1 || in.IntervalMinutes > 10080 {
		return Settings{}, fmt.Errorf("%w：自定义间隔必须在 1-10080 分钟之间", ErrInvalidSettings)
	}
	realDir, err := ensureBackupDir(allowedRoot, in.BackupDir)
	if err != nil {
		return Settings{}, fmt.Errorf("%w：%v", ErrInvalidSettings, err)
	}
	if _, err := s.DB.SQL.ExecContext(ctx, `
		UPDATE backup_settings SET backup_dir = ?, retention = ?, schedule_mode = ?,
			schedule_time = ?, schedule_weekday = ?, interval_minutes = ?, updated_at = ?
		WHERE id = 1`,
		realDir, in.Retention, string(mode), timeStr, in.ScheduleWeekday, in.IntervalMinutes, ts(now)); err != nil {
		return Settings{}, fmt.Errorf("保存备份设置失败：%w", err)
	}
	return s.Get(ctx)
}

// MarkAutoStarted 记录自动计划本次尝试，防止容器重启后同一时间槽重复触发。
func (s *Store) MarkAutoStarted(ctx context.Context, at time.Time) error {
	if _, err := s.DB.SQL.ExecContext(ctx,
		`UPDATE backup_settings SET last_auto_at = ?, updated_at = ? WHERE id = 1`, ts(at), ts(at)); err != nil {
		return fmt.Errorf("记录自动备份时间失败：%w", err)
	}
	return nil
}

// CreateRun 建立执行中的版本记录。只有记录成功后才启动文件写入。
func (s *Store) CreateRun(ctx context.Context, r Run) error {
	if _, err := s.DB.SQL.ExecContext(ctx, `
		INSERT INTO backup_runs (id, status, trigger, started_at, created_at)
		VALUES (?,?,?,?,?)`, r.ID, string(r.Status), string(r.Trigger), r.StartedAt, r.StartedAt); err != nil {
		return fmt.Errorf("创建备份记录失败：%w", err)
	}
	return nil
}

// FinishSuccess 将版本标记为成功。若此时更新失败，调用方会删除已写好的归档，避免无记录文件。
func (s *Store) FinishSuccess(ctx context.Context, id string, size int64, sha string, schemaVersion int, appVersion string, finished time.Time) error {
	res, err := s.DB.SQL.ExecContext(ctx, `
		UPDATE backup_runs SET status = 'success', finished_at = ?, file_name = ?,
			size_bytes = ?, sha256 = ?, schema_version = ?, app_version = ?
		WHERE id = ? AND status = 'running'`,
		ts(finished), backupFileName(id), size, sha, schemaVersion, appVersion, id)
	if err != nil {
		return fmt.Errorf("更新备份成功状态失败：%w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("备份记录 %s 不在执行中", id)
	}
	return nil
}

// FinishFailed 记录失败原因。失败版本不参与成功版本保留名额。
func (s *Store) FinishFailed(ctx context.Context, id, reason string, finished time.Time) error {
	reason = strings.TrimSpace(reason)
	if len([]rune(reason)) > 300 {
		reason = string([]rune(reason)[:300])
	}
	if _, err := s.DB.SQL.ExecContext(ctx, `
		UPDATE backup_runs SET status = 'failed', finished_at = ?, error = ?
		WHERE id = ? AND status = 'running'`, ts(finished), reason, id); err != nil {
		return fmt.Errorf("更新备份失败状态失败：%w", err)
	}
	return nil
}

// RecoverInterrupted 将重启前未完成的 running 记录标为失败，不让它冒充成功版本。
func (s *Store) RecoverInterrupted(ctx context.Context, now time.Time) (int, error) {
	res, err := s.DB.SQL.ExecContext(ctx, `
		UPDATE backup_runs SET status = 'failed', finished_at = ?, error = ?
		WHERE status = 'running'`, ts(now), "服务重启，备份任务中断")
	if err != nil {
		return 0, fmt.Errorf("恢复中断备份失败：%w", err)
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

// GetRun 按版本 ID 读取记录。
func (s *Store) GetRun(ctx context.Context, id string) (*Run, error) {
	r, err := scanRun(s.DB.SQL.QueryRowContext(ctx, `
		SELECT id, status, trigger, started_at, finished_at, file_name, size_bytes,
		       sha256, schema_version, app_version, error,
		       remote_status, remote_path, remote_started_at, remote_finished_at,
		       remote_size_bytes, remote_sha256, remote_error, remote_attempt_at, remote_attempts
		FROM backup_runs WHERE id = ?`, id))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		return nil, err
	}
	return r, nil
}

func scanRun(sc interface{ Scan(...any) error }) (*Run, error) {
	var r Run
	var status, trigger string
	err := sc.Scan(&r.ID, &status, &trigger, &r.StartedAt, &r.FinishedAt, &r.FileName,
		&r.SizeBytes, &r.SHA256, &r.SchemaVersion, &r.AppVersion, &r.Error,
		&r.RemoteStatus, &r.RemotePath, &r.RemoteStartedAt, &r.RemoteFinishedAt,
		&r.RemoteSizeBytes, &r.RemoteSHA256, &r.RemoteError, &r.RemoteAttemptAt, &r.RemoteAttempts)
	if err != nil {
		return nil, err
	}
	r.Status = Status(status)
	r.Trigger = Trigger(trigger)
	return &r, nil
}

// LastRun 返回最近一次执行，含失败与执行中。
func (s *Store) LastRun(ctx context.Context) (*Run, error) {
	r, err := scanRun(s.DB.SQL.QueryRowContext(ctx, `
		SELECT id, status, trigger, started_at, finished_at, file_name, size_bytes,
		       sha256, schema_version, app_version, error,
		       remote_status, remote_path, remote_started_at, remote_finished_at,
		       remote_size_bytes, remote_sha256, remote_error, remote_attempt_at, remote_attempts
		FROM backup_runs ORDER BY started_at DESC, created_at DESC LIMIT 1`))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("读取最近备份失败：%w", err)
	}
	return r, nil
}

// ListRuns 返回历史版本，新的在前。limit 由 API 控制。
func (s *Store) ListRuns(ctx context.Context, limit int) ([]Run, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	rows, err := s.DB.SQL.QueryContext(ctx, `
		SELECT id, status, trigger, started_at, finished_at, file_name, size_bytes,
		       sha256, schema_version, app_version, error,
		       remote_status, remote_path, remote_started_at, remote_finished_at,
		       remote_size_bytes, remote_sha256, remote_error, remote_attempt_at, remote_attempts
		FROM backup_runs ORDER BY started_at DESC, created_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("读取备份历史失败：%w", err)
	}
	defer rows.Close()
	out := make([]Run, 0)
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return nil, fmt.Errorf("读取备份历史失败：%w", err)
		}
		out = append(out, *r)
	}
	return out, rows.Err()
}

// SuccessRuns 返回成功版本，按完成时间从新到旧。用于保留策略，失败版本不在其中。
func (s *Store) SuccessRuns(ctx context.Context, limit int) ([]Run, error) {
	if limit <= 0 || limit > 1000 {
		limit = 1000
	}
	rows, err := s.DB.SQL.QueryContext(ctx, `
		SELECT id, status, trigger, started_at, finished_at, file_name, size_bytes,
		       sha256, schema_version, app_version, error,
		       remote_status, remote_path, remote_started_at, remote_finished_at,
		       remote_size_bytes, remote_sha256, remote_error, remote_attempt_at, remote_attempts
		FROM backup_runs WHERE status = 'success'
		ORDER BY finished_at DESC, started_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("读取成功备份版本失败：%w", err)
	}
	defer rows.Close()
	out := make([]Run, 0)
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return nil, fmt.Errorf("读取成功备份版本失败：%w", err)
		}
		out = append(out, *r)
	}
	return out, rows.Err()
}

// DeleteRun 删除版本记录；文件由 Manager 在同一清理流程中删除。
func (s *Store) DeleteRun(ctx context.Context, id string) error {
	if _, err := s.DB.SQL.ExecContext(ctx, `DELETE FROM backup_runs WHERE id = ? AND status = 'success'`, id); err != nil {
		return fmt.Errorf("删除旧备份记录失败：%w", err)
	}
	return nil
}

// RecoverRemoteInterrupted 将重启前停在 uploading 的远程状态标为失败，不触碰本地 success。
func (s *Store) RecoverRemoteInterrupted(ctx context.Context, now time.Time) (int, error) {
	res, err := s.DB.SQL.ExecContext(ctx, `
		UPDATE backup_runs SET remote_status = 'failed', remote_finished_at = ?, remote_error = ?
		WHERE remote_status = 'uploading'`, ts(now), "服务重启，远程上传中断")
	if err != nil {
		return 0, fmt.Errorf("恢复中断远程上传失败：%w", err)
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

// SetRemoteNotConfigured 在本地成功后、WebDAV 未启用时记录“未配置”，不发起网络请求。
func (s *Store) SetRemoteNotConfigured(ctx context.Context, id string, now time.Time) error {
	if _, err := s.DB.SQL.ExecContext(ctx, `
		UPDATE backup_runs SET remote_status = 'not_configured', remote_path = '',
			remote_started_at = '', remote_finished_at = '', remote_size_bytes = 0,
			remote_sha256 = '', remote_error = '', remote_attempt_at = ?, remote_attempts = 0
		WHERE id = ? AND status = 'success'`, ts(now), id); err != nil {
		return fmt.Errorf("记录远程未配置状态失败：%w", err)
	}
	return nil
}

// PrepareRemote 在本地 success 后记录等待上传及目标路径。
func (s *Store) PrepareRemote(ctx context.Context, id, remotePath string, now time.Time) error {
	res, err := s.DB.SQL.ExecContext(ctx, `
		UPDATE backup_runs SET remote_status = 'pending', remote_path = ?,
			remote_started_at = '', remote_finished_at = '', remote_size_bytes = 0,
			remote_sha256 = '', remote_error = '', remote_attempt_at = ?
		WHERE id = ? AND status = 'success' AND remote_status IN ('', 'not_configured', 'failed', 'pending')`,
		remotePath, ts(now), id)
	if err != nil {
		return fmt.Errorf("记录等待远程上传失败：%w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("备份记录 %s 不可进入等待上传状态", id)
	}
	return nil
}

// MarkRemoteUploading 原子占用该版本的上传状态；重复请求会得到 ErrRemoteBusy。
func (s *Store) MarkRemoteUploading(ctx context.Context, id, remotePath string, now time.Time) (Run, error) {
	res, err := s.DB.SQL.ExecContext(ctx, `
		UPDATE backup_runs SET remote_status = 'uploading', remote_path = ?,
			remote_started_at = ?, remote_finished_at = '', remote_error = '',
			remote_attempt_at = ?, remote_attempts = remote_attempts + 1
		WHERE id = ? AND status = 'success' AND remote_status IN ('pending', 'failed')`,
		remotePath, ts(now), ts(now), id)
	if err != nil {
		return Run{}, fmt.Errorf("记录远程上传开始失败：%w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Run{}, ErrRemoteBusy
	}
	run, err := s.GetRun(ctx, id)
	if err != nil {
		return Run{}, err
	}
	return *run, nil
}

// FinishRemoteSuccess 只更新远程字段；本地 status 保持不变。
func (s *Store) FinishRemoteSuccess(ctx context.Context, id, remotePath string, size int64, sha string, now time.Time) error {
	res, err := s.DB.SQL.ExecContext(ctx, `
		UPDATE backup_runs SET remote_status = 'success', remote_path = ?,
			remote_finished_at = ?, remote_size_bytes = ?, remote_sha256 = ?, remote_error = ''
		WHERE id = ? AND status = 'success' AND remote_status = 'uploading'`,
		remotePath, ts(now), size, sha, id)
	if err != nil {
		return fmt.Errorf("记录远程上传成功失败：%w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("备份记录 %s 不在上传中", id)
	}
	return nil
}

// FinishRemoteFailed 只更新远程字段；本地 success 与本地文件不会被修改。
func (s *Store) FinishRemoteFailed(ctx context.Context, id, remotePath, reason string, now time.Time) error {
	reason = strings.TrimSpace(reason)
	if len([]rune(reason)) > 300 {
		reason = string([]rune(reason)[:300])
	}
	res, err := s.DB.SQL.ExecContext(ctx, `
		UPDATE backup_runs SET remote_status = 'failed', remote_path = ?,
			remote_finished_at = ?, remote_error = ?
		WHERE id = ? AND status = 'success' AND remote_status IN ('pending', 'uploading')`,
		remotePath, ts(now), reason, id)
	if err != nil {
		return fmt.Errorf("记录远程上传失败失败：%w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("备份记录 %s 不可记录远程失败", id)
	}
	return nil
}

// Counts 统计成功与失败版本数；running 不计入任何成功保留名额。
func (s *Store) Counts(ctx context.Context) (success, failed int, err error) {
	rows, err := s.DB.SQL.QueryContext(ctx, `SELECT status, COUNT(*) FROM backup_runs GROUP BY status`)
	if err != nil {
		return 0, 0, fmt.Errorf("统计备份状态失败：%w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var status string
		var n int
		if err := rows.Scan(&status, &n); err != nil {
			return 0, 0, err
		}
		switch Status(status) {
		case StatusSuccess:
			success = n
		case StatusFailed:
			failed = n
		}
	}
	return success, failed, rows.Err()
}

func backupFileName(id string) string {
	return "localhub-backup-" + id + ".tar.gz"
}

// ensureBackupDir 把用户配置的目录解析为真实路径并验证在允许根内。
// 不写死 NAS 宿主机路径，入参来自设置；默认值由调用方从容器数据目录生成。
func ensureBackupDir(allowedRoot, requested string) (string, error) {
	req := strings.TrimSpace(requested)
	if req == "" {
		return "", fmt.Errorf("备份目录不能为空")
	}
	if !filepath.IsAbs(req) {
		return "", fmt.Errorf("备份目录必须是绝对路径")
	}
	if strings.ContainsRune(req, 0) {
		return "", fmt.Errorf("备份目录包含非法字符")
	}
	clean := filepath.Clean(req)
	root := filepath.Clean(allowedRoot)
	if !filepath.IsAbs(root) {
		return "", fmt.Errorf("允许数据根必须是绝对路径")
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", fmt.Errorf("解析允许数据根失败：%w", err)
	}
	real, err := resolveExistingAncestor(clean)
	if err != nil {
		return "", err
	}
	if err := datadir.Within(real, realRoot); err != nil {
		return "", fmt.Errorf("%v", err)
	}
	if st, err := os.Stat(real); err == nil && !st.IsDir() {
		return "", fmt.Errorf("备份目录不是文件夹")
	}
	if err := os.MkdirAll(real, 0o750); err != nil {
		return "", fmt.Errorf("创建备份目录失败：%w", err)
	}
	real, err = filepath.EvalSymlinks(real)
	if err != nil {
		return "", fmt.Errorf("解析备份目录失败：%w", err)
	}
	if err := datadir.Within(real, realRoot); err != nil {
		return "", fmt.Errorf("%v", err)
	}
	if _, err := datadir.CheckWrite(real); err != nil {
		return "", fmt.Errorf("备份目录不可写：%w", err)
	}
	return real, nil
}

// resolveExistingAncestor 先解析最近存在父目录，再拼回剩余路径，避免 MkdirAll 跟随符号链接逃逸。
func resolveExistingAncestor(path string) (string, error) {
	probe := path
	var missing []string
	for {
		if _, err := os.Lstat(probe); err == nil {
			break
		} else if !os.IsNotExist(err) {
			return "", fmt.Errorf("检查备份目录失败：%w", err)
		}
		parent := filepath.Dir(probe)
		if parent == probe {
			return "", fmt.Errorf("备份目录没有可解析的父目录")
		}
		missing = append(missing, filepath.Base(probe))
		probe = parent
	}
	real, err := filepath.EvalSymlinks(probe)
	if err != nil {
		return "", fmt.Errorf("解析备份目录父级失败：%w", err)
	}
	for i := len(missing) - 1; i >= 0; i-- {
		real = filepath.Join(real, missing[i])
	}
	return filepath.Clean(real), nil
}

// DirectoryStatus 检查当前设置目录；不会因为目录不可写而影响主服务启动。
func InspectDirectory(settings Settings, allowedRoot string) DirectoryStatus {
	out := DirectoryStatus{Path: settings.BackupDir}
	if settings.BackupDir == "" {
		out.Error = "尚未配置备份目录"
		return out
	}
	if st, err := os.Stat(settings.BackupDir); err == nil {
		out.Exists = st.IsDir()
	} else if !os.IsNotExist(err) {
		out.Error = err.Error()
		return out
	}
	if _, err := ensureBackupDir(allowedRoot, settings.BackupDir); err != nil {
		out.Error = err.Error()
		return out
	}
	out.Exists = true
	out.Writable = true
	return out
}
