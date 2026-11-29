package backup

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	restoreOperationTimeout     = 15 * time.Minute
	restoreSnapshotFormat       = "localhub-restore-snapshot-v1"
	restoreSnapshotDBName       = "localhub.db"
	restoreSnapshotManifestName = "manifest.json"
)

type restoreSnapshotManifest struct {
	Format     string        `json:"format"`
	TaskID     string        `json:"task_id"`
	CreatedAt  string        `json:"created_at"`
	Database   archiveFile   `json:"database"`
	Icons      []archiveFile `json:"icons"`
	TotalBytes int64         `json:"total_bytes"`
	FileCount  int           `json:"file_count"`
}

type restoreSnapshot struct {
	Meta      RestoreTaskSnapshot
	Dir       string
	DBPath    string
	IconsDir  string
	Manifest  restoreSnapshotManifest
	SHA256    string
	Size      int64
	FileCount int
}

type restoreArchiveData struct {
	Dir      string
	DBPath   string
	IconsDir string
	Manifest archiveManifest
}

type tableFingerprintValue struct {
	Count  int    `json:"count"`
	SHA256 string `json:"sha256"`
}

var preservedRestoreTables = []string{
	"admin_users",
	"backup_settings",
	"backup_runs",
	"backup_webdav_settings",
	"network_probe_results",
	"schema_migrations",
	"bookmarks",
	"bookmark_layouts",
	"network_targets",
}

var restoreTableOrder = map[string]string{
	"bookmarks":              "id",
	"bookmark_layouts":       "device, bookmark_id",
	"network_targets":        "target_key",
	"admin_users":            "id",
	"backup_settings":        "id",
	"backup_runs":            "id",
	"backup_webdav_settings": "id",
	"network_probe_results":  "target_key",
	"schema_migrations":      "version",
	"sessions":               "id",
	"login_attempts":         "id",
}

// StartRestore 是真正写入前的唯一入口。管理员必须明确确认并提交预览中的 SHA-256。
// 校验与快照在后台任务中完成；任务记录先落库，页面刷新后仍可查询。
func (m *Manager) StartRestore(ctx context.Context, runID string, in RestoreStartInput) (RestoreTask, error) {
	if !in.Confirm {
		return RestoreTask{}, fmt.Errorf("%w：必须由管理员明确确认", ErrRestoreConfirmation)
	}
	if !validRestoreScope(in.Scope) {
		return RestoreTask{}, fmt.Errorf("%w：%s", ErrInvalidRestoreScope, in.Scope)
	}
	if strings.TrimSpace(in.ExpectedSHA256) == "" {
		return RestoreTask{}, fmt.Errorf("%w：缺少预览 SHA-256", ErrRestoreConfirmation)
	}
	// 与备份共用 restoreMu + dataMu，禁止恢复与备份并发；第二个恢复直接拒绝。
	if !m.restoreMu.TryLock() {
		return RestoreTask{}, ErrRestoreConflict
	}
	if !m.dataMu.TryLock() {
		m.restoreMu.Unlock()
		return RestoreTask{}, ErrRestoreConflict
	}
	locked := true
	defer func() {
		if locked {
			m.dataMu.Unlock()
			m.restoreMu.Unlock()
		}
	}()

	preview, err := m.previewRestoreLocked(ctx, runID, in.Scope)
	if err != nil {
		return RestoreTask{}, err
	}
	if preview.State != RestoreReady {
		return RestoreTask{}, fmt.Errorf("%w：%s", ErrRestoreNotRestorable, preview.Message)
	}
	if !strings.EqualFold(strings.TrimSpace(in.ExpectedSHA256), preview.SHA256) {
		return RestoreTask{}, fmt.Errorf("%w：预览 SHA-256 与当前备份不一致，请重新预览", ErrRestoreConfirmation)
	}
	if !hasRestorableBusinessContent(preview.Selected) {
		return RestoreTask{}, ErrRestoreNoContent
	}

	now := time.Now()
	taskID := "restore-" + newVersionID(now)
	snapshotID := "snapshot-" + taskID
	task := RestoreTask{
		ID:          taskID,
		BackupRunID: runID,
		Scope:       in.Scope,
		State:       RestoreTaskValidating,
		Requested:   append([]string(nil), preview.Requested...),
		Selected:    append([]string(nil), preview.Selected...),
		CurrentStep: "validation",
		SnapshotID:  snapshotID,
		StartedAt:   ts(now),
		CreatedAt:   ts(now),
		Snapshot:    &RestoreTaskSnapshot{ID: snapshotID, TaskID: taskID, State: "creating", CreatedAt: ts(now)},
	}
	if err := m.Store.CreateRestoreTask(ctx, task); err != nil {
		return RestoreTask{}, err
	}
	if err := m.Store.CreateRestoreSnapshot(ctx, *task.Snapshot); err != nil {
		_ = m.Store.FinishRestoreTask(context.Background(), task.ID, RestoreTaskFailed,
			"登记恢复前快照失败："+err.Error(), RollbackNoop, "", time.Now())
		return RestoreTask{}, err
	}

	// 后台任务接管两把锁；StartRestore 不再自行释放。
	locked = false
	m.mu.Lock()
	m.restoreRunning = true
	m.mu.Unlock()
	go m.runRestore(task, preview)
	return task, nil
}

func hasRestorableBusinessContent(selected []string) bool {
	for _, key := range selected {
		switch key {
		case "bookmarks", "layouts", "icons", "config":
			return true
		}
	}
	return false
}

func (m *Manager) runRestore(task RestoreTask, preview RestorePreview) {
	var snap *restoreSnapshot
	var workDir string
	defer func() {
		m.mu.Lock()
		m.restoreRunning = false
		m.mu.Unlock()
		m.dataMu.Unlock()
		m.restoreMu.Unlock()
	}()
	defer func() {
		if r := recover(); r != nil {
			reason := fmt.Sprintf("恢复执行异常：%v", r)
			rbStatus, rbReason := m.finishAfterFailure(context.Background(), &task, snap, reason)
			m.finishRestoreTask(context.Background(), &task, RestoreTaskFailed, reason, rbStatus, rbReason, workDir)
			m.Log.Error("恢复执行异常", slog.String("id", task.ID), slog.String("error", reason))
		}
	}()

	ctx, cancel := context.WithTimeout(context.Background(), restoreOperationTimeout)
	defer cancel()

	if err := m.progressRestore(ctx, task.ID, RestoreTaskValidating, "validation"); err != nil {
		m.finishRestoreTask(ctx, &task, RestoreTaskFailed, err.Error(), RollbackNoop, "", "")
		return
	}
	if err := m.injectRestoreFault("snapshot"); err != nil {
		m.failSnapshot(ctx, task, err)
		m.finishRestoreTask(ctx, &task, RestoreTaskFailed, "创建恢复前快照失败："+err.Error(), RollbackNoop, "", "")
		return
	}
	if err := m.progressRestore(ctx, task.ID, RestoreTaskSnapshotting, "snapshot"); err != nil {
		m.finishRestoreTask(ctx, &task, RestoreTaskFailed, err.Error(), RollbackNoop, "", "")
		return
	}
	// 任务已经进入 snapshotting、快照尚未确认完成的窗口。
	if err := m.injectRestoreFault("snapshot_write"); err != nil {
		m.failSnapshot(ctx, task, err)
		m.finishRestoreTask(ctx, &task, RestoreTaskFailed, "创建恢复前快照失败："+err.Error(), RollbackNoop, "", "")
		return
	}
	created, err := m.createRestoreSnapshot(ctx, task)
	if err != nil {
		m.failSnapshot(ctx, task, err)
		m.finishRestoreTask(ctx, &task, RestoreTaskFailed, "创建恢复前快照失败："+err.Error(), RollbackNoop, "", "")
		return
	}
	snap = created
	task.Snapshot = &created.Meta
	if err := m.progressRestore(ctx, task.ID, RestoreTaskReady, "snapshot_ready"); err != nil {
		m.finishRestoreTask(ctx, &task, RestoreTaskFailed, err.Error(), RollbackNoop, "", "")
		return
	}

	// 快照完成后再次校验备份归档与快照本身，任何一步失败都在写入前停止。
	if err := m.injectRestoreFault("before_restore"); err != nil {
		m.finishRestoreTask(ctx, &task, RestoreTaskFailed, "恢复前二次校验失败："+err.Error(), RollbackNoop, "", "")
		return
	}
	if err := m.verifyRestoreSnapshot(ctx, snap); err != nil {
		m.finishRestoreTask(ctx, &task, RestoreTaskFailed, "恢复前快照完整性校验失败："+err.Error(), RollbackNoop, "", "")
		return
	}
	if err := m.validateBackupForExecution(ctx, task, preview); err != nil {
		m.finishRestoreTask(ctx, &task, RestoreTaskFailed, "恢复前备份归档校验失败："+err.Error(), RollbackNoop, "", "")
		return
	}

	if err := m.progressRestore(ctx, task.ID, RestoreTaskRestoring, "prepare"); err != nil {
		m.finishRestoreTask(ctx, &task, RestoreTaskFailed, err.Error(), RollbackNoop, "", "")
		return
	}
	work, err := m.extractRestoreArchive(ctx, task, preview)
	if err != nil {
		rbStatus, rbReason := m.finishAfterFailure(ctx, &task, snap, "解压备份归档失败："+err.Error())
		m.finishRestoreTask(ctx, &task, terminalForRollback(rbStatus), "解压备份归档失败："+err.Error(), rbStatus, rbReason, "")
		return
	}
	workDir = work.Dir
	defer func() {
		// 回滚失败时保留工作区，便于人工抢救；成功或回滚成功后可清理。
		if workDir == "" {
			return
		}
		if task.State != RestoreTaskSucceeded && task.State != RestoreTaskFailed {
			return
		}
		_ = os.RemoveAll(workDir)
	}()

	if err := m.validateRestorePlan(ctx, task, work, snap); err != nil {
		rbStatus, rbReason := m.finishAfterFailure(ctx, &task, snap, "恢复依赖或数据范围校验失败："+err.Error())
		m.finishRestoreTask(ctx, &task, terminalForRollback(rbStatus), err.Error(), rbStatus, rbReason, workDir)
		return
	}

	if err := m.progressRestore(ctx, task.ID, RestoreTaskRestoring, "database"); err != nil {
		rbStatus, rbReason := m.finishAfterFailure(ctx, &task, snap, err.Error())
		m.finishRestoreTask(ctx, &task, terminalForRollback(rbStatus), err.Error(), rbStatus, rbReason, workDir)
		return
	}
	if err := m.applySelectedTablesTx(ctx, task.Selected, work.DBPath, true); err != nil {
		rbStatus, rbReason := m.finishAfterFailure(ctx, &task, snap, "数据库恢复失败："+err.Error())
		m.finishRestoreTask(ctx, &task, terminalForRollback(rbStatus), "数据库恢复失败："+err.Error(), rbStatus, rbReason, workDir)
		return
	}
	// 事务已经提交、图标尚未替换的窗口；真实进程中断时数据库已是备份内容。
	if err := m.injectRestoreFault("db_commit"); err != nil {
		rbStatus, rbReason := m.finishAfterFailure(ctx, &task, snap, "数据库已提交但后续步骤失败："+err.Error())
		m.finishRestoreTask(ctx, &task, terminalForRollback(rbStatus), "数据库已提交但后续步骤失败："+err.Error(), rbStatus, rbReason, workDir)
		return
	}
	if err := m.injectRestoreFault("db_write"); err != nil {
		rbStatus, rbReason := m.finishAfterFailure(ctx, &task, snap, "数据库恢复写入失败："+err.Error())
		m.finishRestoreTask(ctx, &task, terminalForRollback(rbStatus), "数据库恢复写入失败："+err.Error(), rbStatus, rbReason, workDir)
		return
	}

	if hasKey(task.Selected, "icons") {
		if err := m.progressRestore(ctx, task.ID, RestoreTaskRestoring, "icons"); err != nil {
			rbStatus, rbReason := m.finishAfterFailure(ctx, &task, snap, err.Error())
			m.finishRestoreTask(ctx, &task, terminalForRollback(rbStatus), err.Error(), rbStatus, rbReason, workDir)
			return
		}
		if err := m.injectRestoreFault("icons_write"); err != nil {
			rbStatus, rbReason := m.finishAfterFailure(ctx, &task, snap, "图标恢复失败："+err.Error())
			m.finishRestoreTask(ctx, &task, terminalForRollback(rbStatus), "图标恢复失败："+err.Error(), rbStatus, rbReason, workDir)
			return
		}
		if err := m.replaceIcons(task.ID, work.IconsDir); err != nil {
			rbStatus, rbReason := m.finishAfterFailure(ctx, &task, snap, "图标恢复失败："+err.Error())
			m.finishRestoreTask(ctx, &task, terminalForRollback(rbStatus), "图标恢复失败："+err.Error(), rbStatus, rbReason, workDir)
			return
		}
	}

	if err := m.progressRestore(ctx, task.ID, RestoreTaskVerifying, "verify"); err != nil {
		rbStatus, rbReason := m.finishAfterFailure(ctx, &task, snap, err.Error())
		m.finishRestoreTask(ctx, &task, terminalForRollback(rbStatus), err.Error(), rbStatus, rbReason, workDir)
		return
	}
	if err := m.injectRestoreFault("verify"); err != nil {
		rbStatus, rbReason := m.finishAfterFailure(ctx, &task, snap, "恢复后完整性检查失败："+err.Error())
		m.finishRestoreTask(ctx, &task, terminalForRollback(rbStatus), "恢复后完整性检查失败："+err.Error(), rbStatus, rbReason, workDir)
		return
	}
	if err := m.verifyAfterRestore(ctx, task, work, snap); err != nil {
		rbStatus, rbReason := m.finishAfterFailure(ctx, &task, snap, "恢复后完整性检查失败："+err.Error())
		m.finishRestoreTask(ctx, &task, terminalForRollback(rbStatus), "恢复后完整性检查失败："+err.Error(), rbStatus, rbReason, workDir)
		return
	}
	// 原始备份只读：恢复结束前再核对一次，确认归档没有被改写。
	if err := m.verifyOriginalBackup(ctx, task.BackupRunID); err != nil {
		rbStatus, rbReason := m.finishAfterFailure(ctx, &task, snap, "原始备份完整性检查失败："+err.Error())
		m.finishRestoreTask(ctx, &task, terminalForRollback(rbStatus), "原始备份完整性检查失败："+err.Error(), rbStatus, rbReason, workDir)
		return
	}
	if err := m.finishRestoreTask(ctx, &task, RestoreTaskSucceeded, "", RollbackNoop, "", workDir); err != nil {
		rbStatus, rbReason := m.finishAfterFailure(ctx, &task, snap, "记录恢复成功状态失败："+err.Error())
		m.finishRestoreTask(ctx, &task, terminalForRollback(rbStatus), "记录恢复成功状态失败："+err.Error(), rbStatus, rbReason, workDir)
		return
	}
	m.Log.Info("本地恢复成功", slog.String("task", task.ID), slog.String("run", task.BackupRunID), slog.String("scope", string(task.Scope)))
}

// terminalForRollback 只把“回滚成功”映射为 failed；回滚失败必须是独立状态。
func terminalForRollback(status RestoreRollbackStatus) RestoreTaskState {
	if status == RollbackFailed {
		return RestoreTaskRollbackFail
	}
	return RestoreTaskFailed
}

func (m *Manager) finishAfterFailure(ctx context.Context, task *RestoreTask, snap *restoreSnapshot, reason string) (RestoreRollbackStatus, string) {
	if snap == nil {
		return RollbackNoop, ""
	}
	if err := m.rollbackRestore(ctx, task, snap); err != nil {
		m.Log.Error("恢复回滚失败，保留快照", slog.String("task", task.ID), slog.String("error", err.Error()))
		return RollbackFailed, err.Error()
	}
	_ = reason
	return RollbackOK, "已回滚到恢复前快照"
}

func (m *Manager) finishRestoreTask(ctx context.Context, task *RestoreTask, state RestoreTaskState, reason string, rbStatus RestoreRollbackStatus, rbReason string, workDir string) error {
	finishCtx := ctx
	if finishCtx == nil || finishCtx.Err() != nil {
		var cancel context.CancelFunc
		finishCtx, cancel = context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
	}
	err := m.Store.FinishRestoreTask(finishCtx, task.ID, state, reason, rbStatus, rbReason, time.Now())
	if err != nil {
		m.Log.Error("记录恢复终态失败", slog.String("task", task.ID), slog.String("error", err.Error()))
		return err
	}
	task.State = state
	if reason != "" {
		task.Error = limitReason(reason, 500)
	}
	task.RollbackStatus = rbStatus
	if rbReason != "" {
		task.RollbackError = limitReason(rbReason, 500)
	}
	_ = workDir
	return nil
}

func (m *Manager) progressRestore(ctx context.Context, id string, state RestoreTaskState, step string) error {
	return m.Store.UpdateRestoreTaskProgress(ctx, id, state, step)
}

func (m *Manager) injectRestoreFault(stage string) error {
	if m.restoreFault == nil {
		return nil
	}
	return m.restoreFault(stage)
}

// createRestoreSnapshot 使用与 P6.1 相同的 VACUUM INTO 一致性机制。
// 快照目录与普通备份分离，拥有独立 ID、时间、大小、SHA-256 与完整性状态。
func (m *Manager) createRestoreSnapshot(ctx context.Context, task RestoreTask) (*restoreSnapshot, error) {
	root := filepath.Join(m.DataDir, "restore-snapshots")
	if err := os.MkdirAll(root, 0o750); err != nil {
		return nil, fmt.Errorf("创建快照根目录失败：%w", err)
	}
	finalDir := filepath.Join(root, task.ID)
	if _, err := os.Lstat(finalDir); err == nil {
		return nil, fmt.Errorf("快照目录已存在，拒绝覆盖：%s", task.ID)
	}
	tmpDir := filepath.Join(root, ".tmp-"+task.ID)
	_ = os.RemoveAll(tmpDir)
	if err := os.MkdirAll(filepath.Join(tmpDir, "icons"), 0o700); err != nil {
		return nil, fmt.Errorf("创建快照临时目录失败：%w", err)
	}
	moved := false
	defer func() {
		if !moved {
			_ = os.RemoveAll(tmpDir)
		}
	}()

	dbPath := filepath.Join(tmpDir, restoreSnapshotDBName)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	vacuum := fmt.Sprintf("VACUUM INTO '%s'", strings.ReplaceAll(dbPath, "'", "''"))
	if _, err := m.Store.DB.SQL.ExecContext(ctx, vacuum); err != nil {
		return nil, fmt.Errorf("生成恢复前数据库快照失败：%w", err)
	}
	if err := sanitizeSnapshot(ctx, dbPath); err != nil {
		return nil, fmt.Errorf("清理恢复前数据库快照失败：%w", err)
	}
	icons, iconBytes, err := copyIconTree(filepath.Join(m.DataDir, "icons"), filepath.Join(tmpDir, "icons"))
	if err != nil {
		return nil, fmt.Errorf("复制恢复前图标快照失败：%w", err)
	}
	dbHash, dbSize, err := hashFile(dbPath)
	if err != nil {
		return nil, fmt.Errorf("读取恢复前数据库快照失败：%w", err)
	}
	created := time.Now().UTC()
	manifest := restoreSnapshotManifest{
		Format:     restoreSnapshotFormat,
		TaskID:     task.ID,
		CreatedAt:  created.Format(time.RFC3339),
		Database:   archiveFile{Path: restoreSnapshotDBName, Size: dbSize, SHA256: dbHash},
		Icons:      icons,
		TotalBytes: dbSize + iconBytes,
		FileCount:  1 + len(icons),
	}
	manifestBytes, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("编码恢复前快照清单失败：%w", err)
	}
	manifestPath := filepath.Join(tmpDir, restoreSnapshotManifestName)
	if err := writeBytesSync(manifestPath, manifestBytes, 0o600); err != nil {
		return nil, fmt.Errorf("写入恢复前快照清单失败：%w", err)
	}
	snapSHA := hashBytes(manifestBytes)
	verified, err := verifyRestoreSnapshotDir(tmpDir, task.ID)
	if err != nil {
		return nil, fmt.Errorf("恢复前快照完整性校验失败：%w", err)
	}
	if verified.SHA256 != snapSHA {
		return nil, fmt.Errorf("恢复前快照清单 SHA-256 不一致")
	}
	if err := os.Rename(tmpDir, finalDir); err != nil {
		return nil, fmt.Errorf("保存恢复前快照失败：%w", err)
	}
	moved = true
	// 重命名后再次校验最终路径，避免路径或持久化差异。
	final, err := verifyRestoreSnapshotDir(finalDir, task.ID)
	if err != nil {
		_ = os.RemoveAll(finalDir)
		return nil, fmt.Errorf("最终恢复前快照校验失败：%w", err)
	}
	meta := RestoreTaskSnapshot{
		ID:         task.SnapshotID,
		TaskID:     task.ID,
		State:      "ready",
		CreatedAt:  ts(created),
		VerifiedAt: ts(time.Now()),
		SizeBytes:  final.Size,
		SHA256:     final.SHA256,
		FileCount:  final.FileCount,
	}
	if err := m.Store.FinishRestoreSnapshot(ctx, meta.ID, meta.SizeBytes, meta.SHA256, meta.FileCount, time.Now()); err != nil {
		_ = m.Store.FailRestoreSnapshot(context.Background(), meta.ID, "快照元数据落库失败："+err.Error())
		return nil, err
	}
	final.Meta = meta
	return &final, nil
}

func (m *Manager) failSnapshot(ctx context.Context, task RestoreTask, err error) {
	_ = m.Store.FailRestoreSnapshot(ctx, task.SnapshotID, err.Error())
}

func writeBytesSync(path string, data []byte, mode os.FileMode) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

func verifyRestoreSnapshotDir(dir, taskID string) (restoreSnapshot, error) {
	base := filepath.Base(dir)
	if base != taskID && base != ".tmp-"+taskID {
		return restoreSnapshot{}, fmt.Errorf("快照目录名与任务不匹配")
	}
	manifestPath := filepath.Join(dir, restoreSnapshotManifestName)
	b, err := os.ReadFile(manifestPath)
	if err != nil {
		return restoreSnapshot{}, fmt.Errorf("读取快照清单失败：%w", err)
	}
	if len(b) > 2<<20 {
		return restoreSnapshot{}, fmt.Errorf("快照清单超过安全上限")
	}
	var manifest restoreSnapshotManifest
	if err := json.Unmarshal(b, &manifest); err != nil {
		return restoreSnapshot{}, fmt.Errorf("快照清单不是合法 JSON")
	}
	if manifest.Format != restoreSnapshotFormat || manifest.TaskID != taskID {
		return restoreSnapshot{}, fmt.Errorf("快照清单标识不匹配")
	}
	if manifest.Database.Path != restoreSnapshotDBName || manifest.Database.Size <= 0 || !validSHA256(manifest.Database.SHA256) {
		return restoreSnapshot{}, fmt.Errorf("快照数据库条目非法")
	}
	if manifest.FileCount != 1+len(manifest.Icons) {
		return restoreSnapshot{}, fmt.Errorf("快照文件数量不一致")
	}
	seen := map[string]bool{}
	var total int64
	dbPath := filepath.Join(dir, restoreSnapshotDBName)
	sum, size, err := hashFile(dbPath)
	if err != nil {
		return restoreSnapshot{}, fmt.Errorf("读取快照数据库失败：%w", err)
	}
	if sum != manifest.Database.SHA256 || size != manifest.Database.Size {
		return restoreSnapshot{}, fmt.Errorf("快照数据库哈希不一致")
	}
	total += size
	expected := map[string]bool{restoreSnapshotDBName: true, restoreSnapshotManifestName: true}
	for _, ic := range manifest.Icons {
		name, err := safeArchiveName(ic.Path)
		if err != nil || name != ic.Path || !strings.HasPrefix(name, "icons/") {
			return restoreSnapshot{}, fmt.Errorf("快照图标路径非法")
		}
		if err := validateIconPath(ic.Path); err != nil {
			return restoreSnapshot{}, fmt.Errorf("快照图标类型非法")
		}
		if ic.Size <= 0 || !validSHA256(ic.SHA256) || seen[ic.Path] {
			return restoreSnapshot{}, fmt.Errorf("快照图标元数据非法")
		}
		seen[ic.Path] = true
		p := filepath.Join(dir, filepath.FromSlash(ic.Path))
		st, err := os.Lstat(p)
		if err != nil || !st.Mode().IsRegular() || st.Size() != ic.Size {
			return restoreSnapshot{}, fmt.Errorf("快照图标文件缺失或大小不一致")
		}
		h, _, err := hashFile(p)
		if err != nil || h != ic.SHA256 {
			return restoreSnapshot{}, fmt.Errorf("快照图标哈希不一致")
		}
		expected[ic.Path] = true
		total += st.Size()
	}
	// 不允许快照目录出现清单外文件（包括符号链接）。
	extra := ""
	err = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if !expected[rel] {
			extra = rel
			return fmt.Errorf("快照包含清单外文件：%s", rel)
		}
		return nil
	})
	if err != nil {
		return restoreSnapshot{}, fmt.Errorf("快照目录校验失败：%s", extra)
	}
	if manifest.TotalBytes != total {
		return restoreSnapshot{}, fmt.Errorf("快照总大小与清单不一致")
	}
	if err := verifySQLiteFile(context.Background(), dbPath); err != nil {
		return restoreSnapshot{}, fmt.Errorf("快照 SQLite 完整性校验失败：%w", err)
	}
	return restoreSnapshot{
		Meta:      RestoreTaskSnapshot{TaskID: taskID, State: "ready", SizeBytes: total, SHA256: hashBytes(b), FileCount: len(manifest.Icons) + 1},
		Dir:       dir,
		DBPath:    dbPath,
		IconsDir:  filepath.Join(dir, "icons"),
		Manifest:  manifest,
		SHA256:    hashBytes(b),
		Size:      total,
		FileCount: len(manifest.Icons) + 1,
	}, nil
}

func (m *Manager) verifyRestoreSnapshot(ctx context.Context, snap *restoreSnapshot) error {
	if snap == nil {
		return fmt.Errorf("恢复前快照不存在")
	}
	// 快照目录重新读取清单、逐文件哈希并验证 SQLite，防止快照在等待确认期间被改动。
	verified, err := verifyRestoreSnapshotDir(snap.Dir, snap.Meta.TaskID)
	if err != nil {
		return err
	}
	if verified.SHA256 != snap.Meta.SHA256 || verified.Size != snap.Meta.SizeBytes {
		return fmt.Errorf("恢复前快照已变化")
	}
	return ctx.Err()
}

func (m *Manager) loadRestoreSnapshot(ctx context.Context, task RestoreTask) (*restoreSnapshot, error) {
	meta, err := m.Store.GetRestoreSnapshot(ctx, task.SnapshotID)
	if err != nil {
		return nil, err
	}
	if meta == nil || meta.State != "ready" {
		return nil, fmt.Errorf("恢复前快照未就绪")
	}
	dir := filepath.Join(m.DataDir, "restore-snapshots", task.ID)
	verified, err := verifyRestoreSnapshotDir(dir, task.ID)
	if err != nil {
		return nil, err
	}
	if verified.SHA256 != meta.SHA256 || verified.Size != meta.SizeBytes {
		return nil, fmt.Errorf("恢复前快照与元数据不一致")
	}
	verified.Meta = *meta
	verified.Dir = dir
	verified.DBPath = filepath.Join(dir, restoreSnapshotDBName)
	verified.IconsDir = filepath.Join(dir, "icons")
	return &verified, nil
}

func (m *Manager) validateBackupForExecution(ctx context.Context, task RestoreTask, preview RestorePreview) error {
	run, err := m.Store.GetRun(ctx, task.BackupRunID)
	if err != nil {
		return err
	}
	if _, _, _, err := m.validateLocalRun(ctx, *run); err != nil {
		return err
	}
	if preview.State != RestoreReady || preview.RunID != task.BackupRunID {
		return fmt.Errorf("备份预览状态已失效")
	}
	return nil
}

func (m *Manager) verifyOriginalBackup(ctx context.Context, runID string) error {
	run, err := m.Store.GetRun(ctx, runID)
	if err != nil {
		return err
	}
	_, sum, _, err := m.validateLocalRun(ctx, *run)
	if err != nil {
		return err
	}
	if !strings.EqualFold(sum, run.SHA256) {
		return fmt.Errorf("原始备份 SHA-256 已变化")
	}
	return nil
}

func (m *Manager) extractRestoreArchive(ctx context.Context, task RestoreTask, preview RestorePreview) (*restoreArchiveData, error) {
	run, err := m.Store.GetRun(ctx, task.BackupRunID)
	if err != nil {
		return nil, err
	}
	archivePath, _, _, err := m.validateLocalRun(ctx, *run)
	if err != nil {
		return nil, err
	}
	workDir := filepath.Join(m.DataDir, "restore-work", task.ID)
	_ = os.RemoveAll(workDir)
	if err := os.MkdirAll(filepath.Join(workDir, "icons"), 0o700); err != nil {
		return nil, fmt.Errorf("创建恢复临时工作区失败：%w", err)
	}
	dbPath := filepath.Join(workDir, restoreSnapshotDBName)
	f, err := os.Open(archivePath)
	if err != nil {
		return nil, fmt.Errorf("打开备份归档失败：%w", err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return nil, fmt.Errorf("备份归档不是合法 gzip")
	}
	tr := tar.NewReader(gz)
	seen := map[string]bool{}
	var manifest archiveManifest
	haveManifest := false
	iconSeen := 0
	entries := 0
	var expanded int64
	iconsSelected := hasKey(task.Selected, "icons")
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("TAR 归档结构损坏")
		}
		entries++
		if entries > maxRestoreEntries {
			return nil, fmt.Errorf("归档条目数量超过安全上限")
		}
		name, err := safeArchiveName(h.Name)
		if err != nil {
			return nil, fmt.Errorf("归档包含非法路径")
		}
		if h.Typeflag != tar.TypeReg || seen[name] {
			return nil, fmt.Errorf("归档包含非法或重复文件")
		}
		if h.Size < 0 || h.Size > maxRestoreExpanded {
			return nil, fmt.Errorf("归档条目大小异常")
		}
		expanded += h.Size
		if expanded > maxRestoreExpanded {
			return nil, fmt.Errorf("归档解压体积超过安全上限")
		}
		seen[name] = true
		if name == manifestName {
			b, err := io.ReadAll(io.LimitReader(tr, 2<<20))
			if err != nil {
				return nil, fmt.Errorf("读取备份清单失败")
			}
			if err := json.Unmarshal(b, &manifest); err != nil {
				return nil, fmt.Errorf("备份清单不是合法 JSON")
			}
			if err := validateManifest(manifest, run.ID); err != nil {
				return nil, err
			}
			haveManifest = true
			continue
		}
		if !haveManifest {
			return nil, fmt.Errorf("备份清单不是首个条目")
		}
		want, ok := archiveFileFor(manifest, name)
		if !ok {
			return nil, fmt.Errorf("归档包含清单外文件")
		}
		switch {
		case name == databaseName:
			out, err := os.OpenFile(dbPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
			if err != nil {
				return nil, fmt.Errorf("无法写入临时数据库副本")
			}
			_, copyErr := io.Copy(out, io.LimitReader(tr, want.Size+1))
			closeErr := out.Close()
			if copyErr != nil || closeErr != nil {
				return nil, fmt.Errorf("读取数据库条目失败")
			}
			hsh, size, err := hashFile(dbPath)
			if err != nil || size != want.Size || hsh != want.SHA256 {
				return nil, fmt.Errorf("数据库条目校验失败")
			}
		case strings.HasPrefix(name, "icons/"):
			if err := validateIconPath(name); err != nil {
				return nil, err
			}
			rel := strings.TrimPrefix(name, "icons/")
			dst := filepath.Join(workDir, "icons", filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
				return nil, fmt.Errorf("创建图标临时目录失败")
			}
			hsh := sha256.New()
			var out *os.File
			if iconsSelected {
				out, err = os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
				if err != nil {
					return nil, fmt.Errorf("写入图标临时文件失败")
				}
			}
			var n int64
			if out != nil {
				n, err = io.Copy(io.MultiWriter(hsh, out), io.LimitReader(tr, want.Size+1))
				closeErr := out.Close()
				if err != nil || closeErr != nil {
					return nil, fmt.Errorf("读取图标条目失败")
				}
			} else {
				n, err = io.Copy(hsh, io.LimitReader(tr, want.Size+1))
				if err != nil {
					return nil, fmt.Errorf("读取图标条目失败")
				}
			}
			if n != want.Size || hex.EncodeToString(hsh.Sum(nil)) != want.SHA256 {
				return nil, fmt.Errorf("图标条目校验失败")
			}
			iconSeen++
		default:
			return nil, fmt.Errorf("归档包含不允许的文件类型")
		}
	}
	if err := gz.Close(); err != nil {
		return nil, fmt.Errorf("备份归档 CRC 校验失败")
	}
	if !haveManifest || iconSeen != len(manifest.Icons) {
		return nil, fmt.Errorf("备份归档缺少清单或图标")
	}
	for pth := range expectedArchiveFiles(manifest) {
		if !seen[pth] {
			return nil, fmt.Errorf("备份归档缺少必需文件")
		}
	}
	return &restoreArchiveData{
		Dir:      workDir,
		DBPath:   dbPath,
		IconsDir: filepath.Join(workDir, "icons"),
		Manifest: manifest,
	}, ctx.Err()
}

func archiveFileFor(manifest archiveManifest, name string) (archiveFile, bool) {
	if name == manifest.Database.Path {
		return manifest.Database, true
	}
	for _, ic := range manifest.Icons {
		if ic.Path == name {
			return ic, true
		}
	}
	return archiveFile{}, false
}

func expectedArchiveFiles(manifest archiveManifest) map[string]bool {
	out := map[string]bool{manifest.Database.Path: true}
	for _, ic := range manifest.Icons {
		out[ic.Path] = true
	}
	return out
}

func (m *Manager) validateRestorePlan(ctx context.Context, task RestoreTask, work *restoreArchiveData, snap *restoreSnapshot) error {
	backupDB, err := openReadOnlyDB(work.DBPath)
	if err != nil {
		return fmt.Errorf("打开备份数据库失败：%w", err)
	}
	defer backupDB.Close()
	currentDB, err := openReadOnlyDB(m.Store.DB.Path)
	if err != nil {
		return fmt.Errorf("打开当前数据库失败：%w", err)
	}
	defer currentDB.Close()

	backupIcons := iconMap(work.Manifest.Icons)
	currentIcons, _, _, err := iconTreeFingerprint(filepath.Join(m.DataDir, "icons"))
	if err != nil {
		return err
	}
	currentIconMap := iconMap(currentIcons)

	selected := stringSet(task.Selected)
	if selected["config"] {
		if err := validateNetworkTargets(ctx, backupDB); err != nil {
			return err
		}
	}
	if err := validateLayoutReferences(ctx, backupDB, currentDB, selected); err != nil {
		return err
	}
	if err := validateBookmarkIconDependencies(ctx, backupDB, currentDB, selected, backupIcons, currentIconMap); err != nil {
		return err
	}
	// 快照也必须可读且完整性良好；这是进入正式写入前的最后一道闸门。
	if err := m.verifyRestoreSnapshot(ctx, snap); err != nil {
		return err
	}
	return nil
}

func stringSet(items []string) map[string]bool {
	out := map[string]bool{}
	for _, item := range items {
		out[item] = true
	}
	return out
}

func hasKey(items []string, key string) bool {
	for _, item := range items {
		if item == key {
			return true
		}
	}
	return false
}

func iconMap(items []archiveFile) map[string]archiveFile {
	out := map[string]archiveFile{}
	for _, item := range items {
		out[item.Path] = item
	}
	return out
}

func validateNetworkTargets(ctx context.Context, source *sql.DB) error {
	var count int
	if err := source.QueryRowContext(ctx, `SELECT COUNT(*) FROM network_targets`).Scan(&count); err != nil {
		return fmt.Errorf("读取备份网络配置失败：%w", err)
	}
	if count != 3 {
		return fmt.Errorf("备份网络配置不完整，期望 3 个目标，实际 %d 个", count)
	}
	expected := map[string]bool{"router": true, "bypass_router": true, "nas": true}
	rows, err := source.QueryContext(ctx, `SELECT target_key FROM network_targets`)
	if err != nil {
		return fmt.Errorf("读取备份网络目标失败：%w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			return err
		}
		if !expected[key] {
			return fmt.Errorf("备份网络目标包含未知键")
		}
		delete(expected, key)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(expected) != 0 {
		return fmt.Errorf("备份网络目标缺少必要键")
	}
	return nil
}

func validateLayoutReferences(ctx context.Context, backupDB, currentDB *sql.DB, selected map[string]bool) error {
	bookmarksSelected := selected["bookmarks"]
	layoutsSelected := selected["layouts"]
	switch {
	case bookmarksSelected && layoutsSelected:
		ids, err := bookmarkIDs(ctx, backupDB)
		if err != nil {
			return err
		}
		return ensureLayoutsReference(ctx, backupDB, ids, "备份布局引用了备份中不存在的书签")
	case bookmarksSelected && !layoutsSelected:
		ids, err := bookmarkIDs(ctx, backupDB)
		if err != nil {
			return err
		}
		return ensureLayoutsReference(ctx, currentDB, ids, "当前布局引用了恢复后不存在的书签，拒绝仅恢复书签")
	case !bookmarksSelected && layoutsSelected:
		ids, err := bookmarkIDs(ctx, currentDB)
		if err != nil {
			return err
		}
		backupIDs, err := layoutBookmarkIDs(ctx, backupDB)
		if err != nil {
			return err
		}
		for id := range backupIDs {
			if !ids[id] {
				return fmt.Errorf("备份布局引用了当前不存在的书签，拒绝仅恢复布局")
			}
		}
	}
	return nil
}

func bookmarkIDs(ctx context.Context, db *sql.DB) (map[int64]bool, error) {
	rows, err := db.QueryContext(ctx, `SELECT id FROM bookmarks`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]bool{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

func layoutBookmarkIDs(ctx context.Context, db *sql.DB) (map[int64]bool, error) {
	rows, err := db.QueryContext(ctx, `SELECT bookmark_id FROM bookmark_layouts`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]bool{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

func ensureLayoutsReference(ctx context.Context, db *sql.DB, ids map[int64]bool, message string) error {
	layouts, err := layoutBookmarkIDs(ctx, db)
	if err != nil {
		return err
	}
	for id := range layouts {
		if !ids[id] {
			return fmt.Errorf("%s", message)
		}
	}
	return nil
}

func validateBookmarkIconDependencies(ctx context.Context, backupDB, currentDB *sql.DB, selected map[string]bool, backupIcons, currentIcons map[string]archiveFile) error {
	bookmarksSelected := selected["bookmarks"]
	iconsSelected := selected["icons"]
	if bookmarksSelected {
		refs, err := bookmarkIconFiles(ctx, backupDB)
		if err != nil {
			return err
		}
		for _, ref := range refs {
			p, err := bookmarkIconPath(ref)
			if err != nil {
				return err
			}
			backupIcon, ok := backupIcons[p]
			if !ok {
				return fmt.Errorf("备份书签引用了不存在的图标：%s", p)
			}
			if iconsSelected {
				continue
			}
			current, ok := currentIcons[p]
			if !ok || current.Size != backupIcon.Size || current.SHA256 != backupIcon.SHA256 {
				return fmt.Errorf("恢复书签需要图标 %s，但当前图标与备份不一致且未选择图标恢复", p)
			}
		}
	}
	if iconsSelected && !bookmarksSelected {
		refs, err := bookmarkIconFiles(ctx, currentDB)
		if err != nil {
			return err
		}
		for _, ref := range refs {
			p, err := bookmarkIconPath(ref)
			if err != nil {
				return err
			}
			if _, ok := backupIcons[p]; !ok {
				return fmt.Errorf("当前书签引用了备份中不存在的图标，拒绝仅恢复图标：%s", p)
			}
		}
	}
	return nil
}

func bookmarkIconFiles(ctx context.Context, db *sql.DB) ([]string, error) {
	rows, err := db.QueryContext(ctx, `SELECT icon_file FROM bookmarks WHERE icon_file <> ''`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var file string
		if err := rows.Scan(&file); err != nil {
			return nil, err
		}
		out = append(out, file)
	}
	return out, rows.Err()
}

func bookmarkIconPath(file string) (string, error) {
	file = strings.TrimSpace(file)
	name := file
	if !strings.HasPrefix(name, "icons/") {
		name = "icons/" + name
	}
	if err := validateIconPath(name); err != nil {
		return "", fmt.Errorf("书签图标路径非法：%s", file)
	}
	return name, nil
}

// applySelectedTablesTx 在一个 SQLite 事务里只复制选中的业务表。
// 绝不使用整个备份数据库替换当前数据库，未选中的表保持原样。
func (m *Manager) applySelectedTablesTx(ctx context.Context, selected []string, sourcePath string, faultOnCommit bool) error {
	selectedSet := stringSet(selected)
	source, err := openReadOnlyDB(sourcePath)
	if err != nil {
		return fmt.Errorf("打开数据源数据库失败：%w", err)
	}
	defer source.Close()

	// 当前 DB 只有一个连接，表结构校验必须在开启事务之前完成。
	tables := selectedRestoreTables(selectedSet)
	currentCols := map[string][]string{}
	for _, table := range tables {
		cols, err := tableColumns(ctx, m.Store.DB.SQL, table)
		if err != nil {
			return fmt.Errorf("读取当前表 %s 结构失败：%w", table, err)
		}
		sourceCols, err := tableColumns(ctx, source, table)
		if err != nil {
			return fmt.Errorf("读取备份表 %s 结构失败：%w", table, err)
		}
		if strings.Join(cols, ",") != strings.Join(sourceCols, ",") {
			return fmt.Errorf("备份表结构与当前不一致，无法安全恢复 %s", table)
		}
		currentCols[table] = cols
	}

	tx, err := m.Store.DB.SQL.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("开启数据库恢复事务失败：%w", err)
	}
	defer func() { _ = tx.Rollback() }()

	for _, table := range tables {
		if err := copyTable(ctx, tx, source, table, currentCols[table]); err != nil {
			return fmt.Errorf("复制 %s 表失败：%w", table, err)
		}
	}
	// 故障注入点位于已写入但未提交时；回滚调用不会再次触发同一故障。
	if faultOnCommit {
		if err := m.injectRestoreFault("db_transaction"); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("提交数据库恢复事务失败：%w", err)
	}
	return nil
}

func selectedRestoreTables(selected map[string]bool) []string {
	var out []string
	if selected["bookmarks"] {
		out = append(out, "bookmarks")
	}
	if selected["layouts"] {
		out = append(out, "bookmark_layouts")
	}
	if selected["config"] {
		out = append(out, "network_targets")
	}
	return out
}

func copyTable(ctx context.Context, tx *sql.Tx, source *sql.DB, table string, cols []string) error {
	order, ok := restoreTableOrder[table]
	if !ok {
		return fmt.Errorf("不允许恢复未知表")
	}
	query := fmt.Sprintf("SELECT %s FROM %s ORDER BY %s", strings.Join(quoteIdentifiers(cols), ","), quoteIdentifier(table), order)
	rows, err := source.QueryContext(ctx, query)
	if err != nil {
		return err
	}
	defer rows.Close()
	if _, err := tx.ExecContext(ctx, "DELETE FROM "+quoteIdentifier(table)); err != nil {
		return err
	}
	insert := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)",
		quoteIdentifier(table), strings.Join(quoteIdentifiers(cols), ","), placeholders(len(cols)))
	stmt, err := tx.PrepareContext(ctx, insert)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for rows.Next() {
		values := make([]any, len(cols))
		for i := range values {
			values[i] = new(any)
		}
		if err := rows.Scan(values...); err != nil {
			return err
		}
		args := make([]any, len(values))
		for i, v := range values {
			value := *(v.(*any))
			if b, ok := value.([]byte); ok {
				value = append([]byte(nil), b...)
			}
			args[i] = value
		}
		if _, err := stmt.ExecContext(ctx, args...); err != nil {
			return err
		}
	}
	return rows.Err()
}

func tableColumns(ctx context.Context, db *sql.DB, table string) ([]string, error) {
	if db == nil {
		return nil, fmt.Errorf("数据库连接为空")
	}
	rows, err := db.QueryContext(ctx, "PRAGMA table_info("+quoteIdentifier(table)+")")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var cols []string
	for rows.Next() {
		var cid, notnull, pk int
		var name, typ string
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
			return nil, err
		}
		cols = append(cols, name)
	}
	return cols, rows.Err()
}

func quoteIdentifier(s string) string {
	return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
}

func quoteIdentifiers(cols []string) []string {
	out := make([]string, len(cols))
	for i, c := range cols {
		out[i] = quoteIdentifier(c)
	}
	return out
}

func placeholders(n int) string {
	if n <= 0 {
		return ""
	}
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

func openReadOnlyDB(path string) (*sql.DB, error) {
	s, err := sql.Open("sqlite", "file:"+path+"?mode=ro&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	s.SetMaxOpenConns(1)
	if err := s.Ping(); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

func verifySQLiteFile(ctx context.Context, path string) error {
	db, err := openReadOnlyDB(path)
	if err != nil {
		return err
	}
	defer db.Close()
	var integrity string
	if err := db.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&integrity); err != nil {
		return err
	}
	if strings.TrimSpace(integrity) != "ok" {
		return fmt.Errorf("integrity_check: %s", integrity)
	}
	rows, err := db.QueryContext(ctx, "PRAGMA foreign_key_check")
	if err != nil {
		return err
	}
	defer rows.Close()
	if rows.Next() {
		return fmt.Errorf("foreign_key_check 发现不一致")
	}
	return rows.Err()
}

func (m *Manager) verifyAfterRestore(ctx context.Context, task RestoreTask, work *restoreArchiveData, snap *restoreSnapshot) error {
	if err := verifySQLiteFile(ctx, m.Store.DB.Path); err != nil {
		return fmt.Errorf("当前数据库完整性校验失败：%w", err)
	}
	expectedIcons := work.Manifest.Icons
	if !hasKey(task.Selected, "icons") {
		expectedIcons = snap.Manifest.Icons
	}
	return m.verifyRestoredState(ctx, task.Selected, work.DBPath, snap, expectedIcons)
}

func (m *Manager) verifyRestoredState(ctx context.Context, selected []string, sourceDBPath string, snap *restoreSnapshot, expectedIcons []archiveFile) error {
	source, err := openReadOnlyDB(sourceDBPath)
	if err != nil {
		return err
	}
	defer source.Close()
	preserved, err := openReadOnlyDB(snap.DBPath)
	if err != nil {
		return err
	}
	defer preserved.Close()
	selectedSet := stringSet(selected)
	for _, table := range selectedRestoreTables(selectedSet) {
		want, err := tableFingerprint(ctx, source, table)
		if err != nil {
			return fmt.Errorf("读取期望表 %s 失败：%w", table, err)
		}
		got, err := tableFingerprint(ctx, m.Store.DB.SQL, table)
		if err != nil {
			return fmt.Errorf("读取恢复后表 %s 失败：%w", table, err)
		}
		if got != want {
			return fmt.Errorf("恢复后 %s 表与备份不一致", table)
		}
	}
	selectedTables := stringSet(selectedRestoreTables(selectedSet))
	for _, table := range preservedRestoreTables {
		if selectedTables[table] {
			continue
		}
		want, err := tableFingerprint(ctx, preserved, table)
		if err != nil {
			return fmt.Errorf("读取快照表 %s 失败：%w", table, err)
		}
		got, err := tableFingerprint(ctx, m.Store.DB.SQL, table)
		if err != nil {
			return fmt.Errorf("读取未选择表 %s 失败：%w", table, err)
		}
		if got != want {
			return fmt.Errorf("未选择的数据表 %s 发生变化", table)
		}
	}
	if err := validateRefIntegrity(ctx, m.Store.DB.SQL, filepath.Join(m.DataDir, "icons")); err != nil {
		return err
	}
	actual, _, _, err := iconTreeFingerprint(filepath.Join(m.DataDir, "icons"))
	if err != nil {
		return err
	}
	if !sameArchiveFiles(actual, expectedIcons) {
		return fmt.Errorf("图标文件恢复后与期望状态不一致")
	}
	return nil
}

func sameArchiveFiles(a, b []archiveFile) bool {
	if len(a) != len(b) {
		return false
	}
	sort.Slice(a, func(i, j int) bool { return a[i].Path < a[j].Path })
	sort.Slice(b, func(i, j int) bool { return b[i].Path < b[j].Path })
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func tableFingerprint(ctx context.Context, db *sql.DB, table string) (tableFingerprintValue, error) {
	order, ok := restoreTableOrder[table]
	if !ok {
		return tableFingerprintValue{}, fmt.Errorf("不支持的表 %s", table)
	}
	cols, err := tableColumns(ctx, db, table)
	if err != nil {
		return tableFingerprintValue{}, err
	}
	q := fmt.Sprintf("SELECT %s FROM %s ORDER BY %s", strings.Join(quoteIdentifiers(cols), ","), quoteIdentifier(table), order)
	rows, err := db.QueryContext(ctx, q)
	if err != nil {
		return tableFingerprintValue{}, err
	}
	defer rows.Close()
	h := sha256.New()
	count := 0
	for rows.Next() {
		values := make([]any, len(cols))
		for i := range values {
			values[i] = new(any)
		}
		if err := rows.Scan(values...); err != nil {
			return tableFingerprintValue{}, err
		}
		row := make([]any, len(values))
		for i, v := range values {
			value := *(v.(*any))
			if b, ok := value.([]byte); ok {
				value = append([]byte(nil), b...)
			}
			row[i] = value
		}
		b, err := json.Marshal(row)
		if err != nil {
			return tableFingerprintValue{}, err
		}
		h.Write(b)
		h.Write([]byte{'\n'})
		count++
	}
	if err := rows.Err(); err != nil {
		return tableFingerprintValue{}, err
	}
	return tableFingerprintValue{Count: count, SHA256: hex.EncodeToString(h.Sum(nil))}, nil
}

func validateRefIntegrity(ctx context.Context, db *sql.DB, iconsRoot string) error {
	ids, err := bookmarkIDs(ctx, db)
	if err != nil {
		return err
	}
	layouts, err := layoutBookmarkIDs(ctx, db)
	if err != nil {
		return err
	}
	for id := range layouts {
		if !ids[id] {
			return fmt.Errorf("当前布局引用了不存在的书签")
		}
	}
	refs, err := bookmarkIconFiles(ctx, db)
	if err != nil {
		return err
	}
	icons, _, _, err := iconTreeFingerprint(iconsRoot)
	if err != nil {
		return err
	}
	iconSet := map[string]bool{}
	for _, ic := range icons {
		iconSet[ic.Path] = true
	}
	for _, ref := range refs {
		p, err := bookmarkIconPath(ref)
		if err != nil {
			return err
		}
		if !iconSet[p] {
			return fmt.Errorf("当前书签引用了不存在的图标：%s", p)
		}
	}
	return nil
}

func (m *Manager) rollbackRestore(ctx context.Context, task *RestoreTask, snap *restoreSnapshot) error {
	if err := m.progressRestore(ctx, task.ID, RestoreTaskRollingBack, "rollback"); err != nil {
		return err
	}
	if err := m.injectRestoreFault("rollback"); err != nil {
		return err
	}
	// 先验证快照本身可用，再执行回滚，避免用损坏快照覆盖当前数据。
	if err := m.verifyRestoreSnapshot(ctx, snap); err != nil {
		return fmt.Errorf("恢复前快照不可用：%w", err)
	}
	if len(selectedRestoreTables(stringSet(task.Selected))) > 0 {
		if err := m.applySelectedTablesTx(ctx, task.Selected, snap.DBPath, false); err != nil {
			return fmt.Errorf("回滚数据库失败：%w", err)
		}
	}
	if hasKey(task.Selected, "icons") {
		rollbackIcons := filepath.Join(m.DataDir, "restore-work", task.ID+"-rollback-icons")
		_ = os.RemoveAll(rollbackIcons)
		if _, _, err := copyIconTree(snap.IconsDir, rollbackIcons); err != nil {
			return fmt.Errorf("准备回滚图标失败：%w", err)
		}
		if err := m.replaceIcons(task.ID, rollbackIcons); err != nil {
			return fmt.Errorf("回滚图标失败：%w", err)
		}
	}
	if err := m.injectRestoreFault("rollback_verify"); err != nil {
		return err
	}
	if err := m.verifyRollbackState(ctx, task, snap); err != nil {
		return err
	}
	m.cleanupRestoreOldIcons(task.ID)
	return nil
}

func (m *Manager) verifyRollbackState(ctx context.Context, task *RestoreTask, snap *restoreSnapshot) error {
	if err := verifySQLiteFile(ctx, m.Store.DB.Path); err != nil {
		return fmt.Errorf("回滚后数据库完整性失败：%w", err)
	}
	return m.verifyRestoredState(ctx, task.Selected, snap.DBPath, snap, snap.Manifest.Icons)
}

// recoverInterruptedRestores 是服务启动时唯一的中断恢复收尾入口。
//
// 状态矩阵：
//   - idle/validating/snapshotting/ready：尚未进入正式数据写入，直接 failed + not_needed；
//   - restoring/verifying/rolling_back：可能写过数据库或图标，必须验证快照并选择性回滚；
//   - 快照不可用或回滚失败：rollback_failed，保留快照与工作区，且本轮写入入口保持锁定。
//
// 返回 unsafe=true 表示存在无法安全收尾的现场；调用方不得释放 restoreMu/dataMu。
func (m *Manager) recoverInterruptedRestores(ctx context.Context) (bool, error) {
	tasks, err := m.Store.ActiveRestoreTasks(ctx)
	if err != nil {
		return true, err
	}
	unsafe := false
	baseReason := "服务启动时检测到中断的恢复任务"
	for _, task := range tasks {
		if task.State.Terminal() {
			continue
		}
		if !restoreStateMayWrite(task.State) {
			// 没有进入正式写入：不能伪造回滚成功，也不能假装成功。
			if task.SnapshotID != "" && task.State != RestoreTaskReady {
				_ = m.Store.FailRestoreSnapshot(context.Background(), task.SnapshotID,
					"服务启动时任务在快照阶段中断，快照未确认完成")
			}
			reason := baseReason + "；" + restoreStateReason(task.State) + "，标记失败（无需回滚）"
			if err := m.Store.FinishRestoreTask(context.Background(), task.ID, RestoreTaskFailed,
				reason, RollbackNoop, "未进入数据写入阶段，未执行回滚", time.Now()); err != nil {
				unsafe = true
				m.Log.Error("记录中断恢复任务失败状态失败", slog.String("task", task.ID), slog.String("error", err.Error()))
			} else {
				m.Log.Warn("中断恢复任务未进入写入阶段，已标记失败", slog.String("task", task.ID), slog.String("state", string(task.State)))
			}
			continue
		}

		// 可能已经写入：只使用任务原始 selected，绝不整库覆盖。
		if !validRecoverySelected(task.Selected) {
			reason := baseReason + "；任务原始 selected 范围缺失或非法，无法安全选择性回滚"
			if err := m.Store.FinishRestoreTask(context.Background(), task.ID, RestoreTaskRollbackFail,
				reason, RollbackFailed, "原始 selected 范围不可用", time.Now()); err != nil {
				m.Log.Error("记录恢复任务无法回滚状态失败", slog.String("task", task.ID), slog.String("error", err.Error()))
			}
			unsafe = true
			continue
		}

		snap, err := m.loadRestoreSnapshot(ctx, task)
		if err != nil {
			reason := baseReason + "；恢复前快照不可用：" + err.Error()
			_ = m.Store.FailRestoreSnapshot(context.Background(), task.SnapshotID,
				"服务启动时恢复前快照不可用："+err.Error())
			finishErr := m.Store.FinishRestoreTask(context.Background(), task.ID, RestoreTaskRollbackFail,
				reason, RollbackFailed, "恢复前快照不可用，保留现场等待人工抢救", time.Now())
			if finishErr != nil {
				m.Log.Error("记录快照不可用状态失败", slog.String("task", task.ID), slog.String("error", finishErr.Error()))
			}
			m.Log.Error("中断恢复任务快照不可用，进入 rollback_failed",
				slog.String("task", task.ID), slog.String("error", err.Error()))
			unsafe = true
			continue
		}

		// 已经写过：重新走原有选择性表回滚，不直接整库覆盖。
		if err := m.rollbackRestore(ctx, &task, snap); err != nil {
			reason := baseReason + "；自动回滚失败：" + err.Error()
			_ = m.Store.FinishRestoreTask(context.Background(), task.ID, RestoreTaskRollbackFail,
				reason, RollbackFailed, err.Error(), time.Now())
			m.Log.Error("中断恢复任务自动回滚失败，进入 rollback_failed",
				slog.String("task", task.ID), slog.String("error", err.Error()))
			unsafe = true
			continue
		}
		reason := baseReason + "；" + restoreStateReason(task.State) + "，已按原始 selected 自动回滚"
		if err := m.Store.FinishRestoreTask(context.Background(), task.ID, RestoreTaskFailed,
			reason, RollbackOK, "服务启动后已回滚到恢复前快照", time.Now()); err != nil {
			m.Log.Error("记录中断恢复任务回滚结果失败", slog.String("task", task.ID), slog.String("error", err.Error()))
			unsafe = true
			continue
		}
		m.Log.Warn("中断恢复任务已自动回滚", slog.String("task", task.ID), slog.String("state", string(task.State)))
	}
	return unsafe, nil
}

func restoreStateMayWrite(state RestoreTaskState) bool {
	switch state {
	case RestoreTaskIdle, RestoreTaskValidating, RestoreTaskSnapshotting, RestoreTaskReady:
		return false
	case RestoreTaskRestoring, RestoreTaskVerifying, RestoreTaskRollingBack:
		return true
	default:
		// 未知状态按可能已写入处理，宁可多一次快照回滚，不可覆盖现场。
		return true
	}
}

func restoreStateReason(state RestoreTaskState) string {
	switch state {
	case RestoreTaskIdle, RestoreTaskValidating:
		return "任务处于 " + string(state) + "，尚未开始正式数据写入"
	case RestoreTaskSnapshotting:
		return "任务处于 snapshotting，恢复前快照尚未确认完成"
	case RestoreTaskReady:
		return "任务处于 ready，快照已就绪但尚未开始正式数据写入"
	case RestoreTaskRestoring:
		return "任务处于 restoring，数据库或图标可能已经写入"
	case RestoreTaskVerifying:
		return "任务处于 verifying，数据写入已完成但最终验证未完成"
	case RestoreTaskRollingBack:
		return "任务处于 rolling_back，上次回滚可能已部分执行"
	default:
		return "任务处于 " + string(state) + "，按可能已写入处理"
	}
}

func validRecoverySelected(selected []string) bool {
	if len(selected) == 0 {
		return false
	}
	allowed := map[string]bool{"database": true, "bookmarks": true, "layouts": true, "icons": true, "config": true}
	business := false
	for _, key := range selected {
		if !allowed[key] {
			return false
		}
		if key != "database" {
			business = true
		}
	}
	return business
}

func copyIconTree(src, dst string) ([]archiveFile, int64, error) {
	if err := os.MkdirAll(dst, 0o700); err != nil {
		return nil, 0, err
	}
	if _, err := os.Stat(src); err != nil {
		if os.IsNotExist(err) {
			return []archiveFile{}, 0, nil
		}
		return nil, 0, err
	}
	var out []archiveFile
	var total int64
	err := filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 || !d.Type().IsRegular() {
			return nil
		}
		base := d.Name()
		if strings.HasPrefix(base, ".") || strings.HasSuffix(base, ".tmp") {
			return nil
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		if rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
			return fmt.Errorf("图标路径越界")
		}
		rec, err := copyIconFile(p, filepath.Join(dst, rel), "icons/"+filepath.ToSlash(rel))
		if err != nil {
			return err
		}
		out = append(out, rec)
		total += rec.Size
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, total, err
}

func copyIconFile(src, dst, archivePath string) (archiveFile, error) {
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return archiveFile{}, err
	}
	in, err := os.Open(src)
	if err != nil {
		return archiveFile{}, err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return archiveFile{}, err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(out, h), in)
	closeErr := out.Close()
	if err != nil || closeErr != nil {
		return archiveFile{}, fmt.Errorf("复制图标文件失败")
	}
	return archiveFile{Path: archivePath, Size: n, SHA256: hex.EncodeToString(h.Sum(nil))}, nil
}

func iconTreeFingerprint(root string) ([]archiveFile, int64, int, error) {
	if _, err := os.Stat(root); err != nil {
		if os.IsNotExist(err) {
			return []archiveFile{}, 0, 0, nil
		}
		return nil, 0, 0, err
	}
	var out []archiveFile
	var total int64
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 || !d.Type().IsRegular() {
			return nil
		}
		if strings.HasPrefix(d.Name(), ".") || strings.HasSuffix(d.Name(), ".tmp") {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		if rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
			return fmt.Errorf("图标路径越界")
		}
		h, size, err := hashFile(p)
		if err != nil {
			return err
		}
		out = append(out, archiveFile{Path: "icons/" + filepath.ToSlash(rel), Size: size, SHA256: h})
		total += size
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, total, len(out), err
}

// replaceIcons 在数据目录内完成目录交换：先把当前目录改名，再把已校验的新目录换入。
func (m *Manager) replaceIcons(taskID, stage string) error {
	target := filepath.Join(m.DataDir, "icons")
	oldPath := filepath.Join(m.DataDir, ".icons-restore-old-"+taskID+"-"+fmt.Sprintf("%d", time.Now().UnixNano()))
	hadTarget := false
	if st, err := os.Lstat(target); err == nil {
		if !st.IsDir() {
			return fmt.Errorf("当前图标路径不是目录")
		}
		hadTarget = true
		if err := os.Rename(target, oldPath); err != nil {
			return fmt.Errorf("备份当前图标目录失败：%w", err)
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	// 当前图标目录已经改名、新目录尚未换入的窗口；真实进程中断时 icons/ 缺失。
	if err := m.injectRestoreFault("icons_swap"); err != nil {
		if hadTarget {
			_ = os.Rename(oldPath, target)
		}
		return err
	}
	if err := os.Rename(stage, target); err != nil {
		if hadTarget {
			if restoreErr := os.Rename(oldPath, target); restoreErr != nil {
				return fmt.Errorf("切换新图标目录失败，且恢复旧目录失败：%w / %v", err, restoreErr)
			}
		}
		return fmt.Errorf("切换新图标目录失败：%w", err)
	}
	if hadTarget {
		if err := os.RemoveAll(oldPath); err != nil {
			m.Log.Warn("清理旧图标临时目录失败", slog.String("error", err.Error()))
		}
	}
	return syncDir(filepath.Join(m.DataDir, "icons"))
}

func syncDir(dir string) error {
	f, err := os.Open(dir)
	if err != nil {
		return nil
	}
	defer f.Close()
	_ = f.Sync()
	return nil
}

func (m *Manager) cleanupRestoreOldIcons(taskID string) {
	matches, _ := filepath.Glob(filepath.Join(m.DataDir, ".icons-restore-old-"+taskID+"-*"))
	for _, p := range matches {
		_ = os.RemoveAll(p)
	}
}
