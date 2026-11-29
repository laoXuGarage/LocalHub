package backup

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// ErrRestoreTaskNotFound 表示恢复任务不存在，或访客不可见。
var ErrRestoreTaskNotFound = errors.New("restore task not found")

// RestoreTaskState 是持久化的恢复任务状态。
// 前端刷新、重新登录或容器重启后都以该状态为准，而不是页面内存。
type RestoreTaskState string

const (
	RestoreTaskIdle         RestoreTaskState = "idle"
	RestoreTaskValidating   RestoreTaskState = "validating"
	RestoreTaskSnapshotting RestoreTaskState = "snapshotting"
	RestoreTaskReady        RestoreTaskState = "ready"
	RestoreTaskRestoring    RestoreTaskState = "restoring"
	RestoreTaskVerifying    RestoreTaskState = "verifying"
	RestoreTaskRollingBack  RestoreTaskState = "rolling_back"
	RestoreTaskSucceeded    RestoreTaskState = "succeeded"
	RestoreTaskFailed       RestoreTaskState = "failed"
	RestoreTaskRollbackFail RestoreTaskState = "rollback_failed"
)

// RestoreRollbackStatus 记录失败后的回滚结果，和任务主状态分开。
type RestoreRollbackStatus string

const (
	RollbackNotNeeded RestoreRollbackStatus = ""
	RollbackNoop      RestoreRollbackStatus = "not_needed"
	RollbackOK        RestoreRollbackStatus = "success"
	RollbackFailed    RestoreRollbackStatus = "failed"
)

// RestoreTaskSnapshot 是可返回给管理员的快照元数据，不包含内部路径。
type RestoreTaskSnapshot struct {
	ID         string `json:"id"`
	TaskID     string `json:"task_id"`
	State      string `json:"state"`
	CreatedAt  string `json:"created_at"`
	VerifiedAt string `json:"verified_at,omitempty"`
	SizeBytes  int64  `json:"size_bytes"`
	SHA256     string `json:"sha256,omitempty"`
	FileCount  int    `json:"file_count"`
	Error      string `json:"error,omitempty"`
}

// RestoreTask 是一次真实恢复的持久化记录。
// Requested 是管理员主动选择；Selected 是包含必要依赖后实际纳入的内容。
type RestoreTask struct {
	ID             string                `json:"id"`
	BackupRunID    string                `json:"backup_run_id"`
	Scope          RestoreScope          `json:"scope"`
	State          RestoreTaskState      `json:"state"`
	Requested      []string              `json:"requested"`
	Selected       []string              `json:"selected"`
	CurrentStep    string                `json:"current_step"`
	Error          string                `json:"error,omitempty"`
	RollbackStatus RestoreRollbackStatus `json:"rollback_status,omitempty"`
	RollbackError  string                `json:"rollback_error,omitempty"`
	SnapshotID     string                `json:"snapshot_id,omitempty"`
	StartedAt      string                `json:"started_at"`
	FinishedAt     string                `json:"finished_at,omitempty"`
	CreatedAt      string                `json:"created_at"`
	Snapshot       *RestoreTaskSnapshot  `json:"snapshot,omitempty"`
}

// RestoreStartInput 是管理员确认执行恢复的请求。confirm 与 expected_sha256 缺一不可。
type RestoreStartInput struct {
	Scope          RestoreScope `json:"scope"`
	Confirm        bool         `json:"confirm"`
	ExpectedSHA256 string       `json:"expected_sha256"`
}

func (s RestoreTaskState) Terminal() bool {
	return s == RestoreTaskSucceeded || s == RestoreTaskFailed || s == RestoreTaskRollbackFail
}

func encodeRestoreList(items []string) string {
	if len(items) == 0 {
		return "[]"
	}
	b, _ := json.Marshal(items)
	return string(b)
}

func decodeRestoreList(raw string) []string {
	var out []string
	if err := json.Unmarshal([]byte(raw), &out); err != nil || out == nil {
		return []string{}
	}
	return out
}

// CreateRestoreTask 先落库恢复任务，再开始快照和写入。
// 任务记录失败时调用方必须放弃执行，不能出现无记录的数据变更。
func (s *Store) CreateRestoreTask(ctx context.Context, t RestoreTask) error {
	_, err := s.DB.SQL.ExecContext(ctx, `
		INSERT INTO restore_tasks
			(id, backup_run_id, scope, state, requested, selected, current_step,
			 error, rollback_status, rollback_error, snapshot_id, started_at, finished_at, created_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		t.ID, t.BackupRunID, string(t.Scope), string(t.State),
		encodeRestoreList(t.Requested), encodeRestoreList(t.Selected),
		t.CurrentStep, t.Error, string(t.RollbackStatus), t.RollbackError,
		t.SnapshotID, t.StartedAt, t.FinishedAt, t.CreatedAt)
	if err != nil {
		return fmt.Errorf("创建恢复任务失败：%w", err)
	}
	return nil
}

// UpdateRestoreTaskProgress 只更新状态和当前步骤，不覆盖终态结果。
func (s *Store) UpdateRestoreTaskProgress(ctx context.Context, id string, state RestoreTaskState, step string) error {
	step = strings.TrimSpace(step)
	res, err := s.DB.SQL.ExecContext(ctx, `
		UPDATE restore_tasks SET state = ?, current_step = ?
		WHERE id = ? AND state NOT IN ('succeeded', 'failed', 'rollback_failed')`,
		string(state), step, id)
	if err != nil {
		return fmt.Errorf("更新恢复任务进度失败：%w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("恢复任务 %s 已结束或不存在", id)
	}
	return nil
}

// FinishRestoreTask 写入终态、失败原因与回滚结果。
func (s *Store) FinishRestoreTask(ctx context.Context, id string, state RestoreTaskState, reason string, rollback RestoreRollbackStatus, rollbackReason string, finished time.Time) error {
	reason = limitReason(reason, 500)
	rollbackReason = limitReason(rollbackReason, 500)
	if _, err := s.DB.SQL.ExecContext(ctx, `
		UPDATE restore_tasks SET state = ?, error = ?, rollback_status = ?,
			rollback_error = ?, finished_at = ?, current_step = 'done'
		WHERE id = ?`,
		string(state), reason, string(rollback), rollbackReason, ts(finished), id); err != nil {
		return fmt.Errorf("记录恢复任务终态失败：%w", err)
	}
	return nil
}

func limitReason(s string, max int) string {
	s = strings.TrimSpace(s)
	if len([]rune(s)) > max {
		return string([]rune(s)[:max])
	}
	return s
}

func scanRestoreTask(sc interface{ Scan(...any) error }) (*RestoreTask, error) {
	var t RestoreTask
	var scope, state, requested, selected, rollback string
	err := sc.Scan(&t.ID, &t.BackupRunID, &scope, &state, &requested, &selected,
		&t.CurrentStep, &t.Error, &rollback, &t.RollbackError, &t.SnapshotID,
		&t.StartedAt, &t.FinishedAt, &t.CreatedAt)
	if err != nil {
		return nil, err
	}
	t.Scope = RestoreScope(scope)
	t.State = RestoreTaskState(state)
	t.Requested = decodeRestoreList(requested)
	t.Selected = decodeRestoreList(selected)
	t.RollbackStatus = RestoreRollbackStatus(rollback)
	return &t, nil
}

const restoreTaskSelect = `
	SELECT id, backup_run_id, scope, state, requested, selected, current_step,
	       error, rollback_status, rollback_error, snapshot_id, started_at, finished_at, created_at
	FROM restore_tasks`

// GetRestoreTask 读取任务及快照元数据。访客没有调用入口。
func (s *Store) GetRestoreTask(ctx context.Context, id string) (*RestoreTask, error) {
	t, err := scanRestoreTask(s.DB.SQL.QueryRowContext(ctx, restoreTaskSelect+` WHERE id = ?`, id))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrRestoreTaskNotFound
		}
		return nil, fmt.Errorf("读取恢复任务失败：%w", err)
	}
	snap, err := s.GetRestoreSnapshot(ctx, t.SnapshotID)
	if err != nil {
		return nil, err
	}
	t.Snapshot = snap
	return t, nil
}

// ListRestoreTasks 返回最近任务，新的在前；limit 由 API 控制。
func (s *Store) ListRestoreTasks(ctx context.Context, limit int) ([]RestoreTask, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows, err := s.DB.SQL.QueryContext(ctx, restoreTaskSelect+` ORDER BY created_at DESC, id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("读取恢复任务列表失败：%w", err)
	}
	out := make([]RestoreTask, 0, limit)
	for rows.Next() {
		t, err := scanRestoreTask(rows)
		if err != nil {
			rows.Close()
			return nil, fmt.Errorf("读取恢复任务列表失败：%w", err)
		}
		out = append(out, *t)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, fmt.Errorf("读取恢复任务列表失败：%w", err)
	}
	// SQLite 连接池只有 1 条连接；必须先关闭任务 rows，再逐条读取快照，
	// 否则嵌套查询会等待同一条被占用的连接。
	for i := range out {
		snap, err := s.GetRestoreSnapshot(ctx, out[i].SnapshotID)
		if err != nil {
			return nil, err
		}
		out[i].Snapshot = snap
	}
	return out, nil
}

// ActiveRestoreTasks 用于重启恢复：只要不是成功或明确失败，都需要安全收尾。
func (s *Store) ActiveRestoreTasks(ctx context.Context) ([]RestoreTask, error) {
	rows, err := s.DB.SQL.QueryContext(ctx, restoreTaskSelect+`
		WHERE state NOT IN ('succeeded', 'failed', 'rollback_failed')
		ORDER BY created_at ASC`)
	if err != nil {
		return nil, fmt.Errorf("读取未完成恢复任务失败：%w", err)
	}
	defer rows.Close()
	out := make([]RestoreTask, 0)
	for rows.Next() {
		t, err := scanRestoreTask(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *t)
	}
	return out, rows.Err()
}

// CreateRestoreSnapshot 先登记 creating，再由文件层写快照；失败也保留失败记录。
func (s *Store) CreateRestoreSnapshot(ctx context.Context, snap RestoreTaskSnapshot) error {
	_, err := s.DB.SQL.ExecContext(ctx, `
		INSERT INTO restore_snapshots
			(id, task_id, state, created_at, verified_at, size_bytes, sha256, file_count, error)
		VALUES (?,?,?,?,?,?,?,?,?)`,
		snap.ID, snap.TaskID, snap.State, snap.CreatedAt, snap.VerifiedAt,
		snap.SizeBytes, snap.SHA256, snap.FileCount, snap.Error)
	if err != nil {
		return fmt.Errorf("登记恢复前快照失败：%w", err)
	}
	return nil
}

// FinishRestoreSnapshot 标记快照通过完整性检查。
func (s *Store) FinishRestoreSnapshot(ctx context.Context, id string, size int64, sha string, files int, verified time.Time) error {
	res, err := s.DB.SQL.ExecContext(ctx, `
		UPDATE restore_snapshots SET state = 'ready', verified_at = ?, size_bytes = ?,
			sha256 = ?, file_count = ?, error = ''
		WHERE id = ? AND state = 'creating'`, ts(verified), size, sha, files, id)
	if err != nil {
		return fmt.Errorf("记录恢复前快照成功状态失败：%w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("恢复前快照 %s 不在创建中", id)
	}
	return nil
}

// FailRestoreSnapshot 保留失败记录，禁止继续恢复。
func (s *Store) FailRestoreSnapshot(ctx context.Context, id, reason string) error {
	if _, err := s.DB.SQL.ExecContext(ctx, `
		UPDATE restore_snapshots SET state = 'failed', error = ?
		WHERE id = ?`, limitReason(reason, 500), id); err != nil {
		return fmt.Errorf("记录恢复前快照失败状态失败：%w", err)
	}
	return nil
}

// GetRestoreSnapshot 返回快照元数据；空 ID 返回 nil。
func (s *Store) GetRestoreSnapshot(ctx context.Context, id string) (*RestoreTaskSnapshot, error) {
	if strings.TrimSpace(id) == "" {
		return nil, nil
	}
	var snap RestoreTaskSnapshot
	err := s.DB.SQL.QueryRowContext(ctx, `
		SELECT id, task_id, state, created_at, verified_at, size_bytes, sha256, file_count, error
		FROM restore_snapshots WHERE id = ?`, id).Scan(
		&snap.ID, &snap.TaskID, &snap.State, &snap.CreatedAt, &snap.VerifiedAt,
		&snap.SizeBytes, &snap.SHA256, &snap.FileCount, &snap.Error)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("读取恢复前快照失败：%w", err)
	}
	return &snap, nil
}
