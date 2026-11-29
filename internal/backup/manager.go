package backup

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/laoXuHome/LocalHub/internal/buildinfo"
	"github.com/laoXuHome/LocalHub/internal/db"
)

const backupOperationTimeout = 15 * time.Minute

// ErrStartupRecoveryUnsafe 表示启动时存在无法安全收尾的中断恢复任务。
// 此时备份、恢复和预览写入入口继续保持锁定，服务只提供只读功能。
var ErrStartupRecoveryUnsafe = errors.New("startup restore recovery left an unresolved task")

// Manager 是 LocalHub 唯一备份执行入口。手动、每日、每周和间隔计划都调用 Start。
type Manager struct {
	DataDir     string
	AllowedRoot string
	Store       *Store
	Log         *slog.Logger

	mu             sync.Mutex
	running        bool
	restoreRunning bool

	WebDAV   *WebDAVManager
	remoteMu sync.Mutex
	// restoreMu 保护恢复预览与恢复执行的整条流程；dataMu 进一步保证备份与恢复互斥。
	restoreMu sync.Mutex
	dataMu    sync.Mutex
	// restoreFault 仅供测试注入真实执行路径上的失败；生产环境永远为 nil。
	restoreFault func(stage string) error

	// 启动中断恢复收尾在后台进行；完成前 restoreMu + dataMu 一直被持有，
	// 新的备份、恢复和预览只能得到冲突错误。
	recoveryDone   chan struct{}
	recoveryUnsafe bool
	recoveryErr    error
}

// NewManager 初始化设置、恢复重启前未完成记录，并清理遗留临时文件。
// 备份目录不可写不会阻止服务启动；错误只会显示在 Backup 模块并记录日志。
func NewManager(ctx context.Context, dataDir, allowedRoot string, database *db.DB, log *slog.Logger) (*Manager, error) {
	m := &Manager{DataDir: dataDir, AllowedRoot: allowedRoot, Store: &Store{DB: database}, Log: log}
	if m.Log == nil {
		m.Log = slog.Default()
	}
	if _, err := m.Store.Init(ctx, dataDir, time.Now()); err != nil {
		return nil, err
	}
	n, err := m.Store.RecoverInterrupted(ctx, time.Now())
	if err != nil {
		m.Log.Warn("恢复备份记录失败", slog.String("error", err.Error()))
	}
	if n > 0 {
		m.Log.Warn("检测到重启前未完成的备份", slog.Int("count", n))
	}
	m.cleanupPartialFiles(ctx)
	if n, err := m.Store.RecoverRemoteInterrupted(ctx, time.Now()); err != nil {
		m.Log.Warn("恢复中断远程上传失败", slog.String("error", err.Error()))
	} else if n > 0 {
		m.Log.Warn("检测到重启前未完成的远程上传", slog.Int("count", n))
	}
	// 密钥或配置初始化失败不能阻止本地备份；WebDAV 功能会单独显示为不可用。
	if store, err := NewWebDAVStore(dataDir, database); err != nil {
		m.Log.Warn("WebDAV 配置初始化失败，本地备份继续可用", slog.String("error", err.Error()))
	} else {
		m.WebDAV = newWebDAVManager(store, log)
	}
	// 进程可能在恢复写入中途退出；启动时在后台用恢复前快照收尾。
	// 收尾完成前持有备份/恢复互斥锁，HTTP 只读接口仍可启动。
	m.startStartupRecovery()
	return m, nil
}

func (m *Manager) startStartupRecovery() {
	m.restoreMu.Lock()
	m.dataMu.Lock()
	m.recoveryDone = make(chan struct{})
	go m.runStartupRecovery()
}

// runStartupRecovery 在后台完成中断恢复收尾。只有确认没有恢复写入且收尾全部成功时才释放
// restoreMu + dataMu；任何错误、异常或无法确认的状态都会永久保持写锁，避免覆盖现场。
func (m *Manager) runStartupRecovery() {
	defer close(m.recoveryDone)
	unsafe, err := true, error(nil)
	defer func() {
		if r := recover(); r != nil {
			unsafe = true
			err = fmt.Errorf("启动恢复收尾异常：%v", r)
		}
		m.mu.Lock()
		m.recoveryUnsafe = unsafe
		m.recoveryErr = err
		m.mu.Unlock()
		if unsafe || err != nil {
			m.Log.Error("中断恢复收尾未安全完成，备份与恢复写入保持锁定",
				slog.Bool("unsafe", unsafe), slog.String("error", errText(err)))
			return
		}
		m.dataMu.Unlock()
		m.restoreMu.Unlock()
		m.Log.Info("中断恢复任务收尾完成")
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	unsafe, err = m.recoverInterruptedRestores(ctx)
}

// WaitForStartupRecovery 等待启动收尾完成；无法安全收尾时返回 ErrStartupRecoveryUnsafe。
// 测试和运维脚本使用；HTTP 请求不等待，而是通过互斥锁得到 409。
func (m *Manager) WaitForStartupRecovery(ctx context.Context) error {
	if m.recoveryDone == nil {
		return nil
	}
	select {
	case <-m.recoveryDone:
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.recoveryErr != nil {
			return m.recoveryErr
		}
		if m.recoveryUnsafe {
			return ErrStartupRecoveryUnsafe
		}
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func (m *Manager) cleanupPartialFiles(ctx context.Context) {
	settings, err := m.Store.Get(ctx)
	if err != nil || settings.BackupDir == "" {
		return
	}
	dir, err := ensureBackupDir(m.AllowedRoot, settings.BackupDir)
	if err != nil {
		return
	}
	matches, _ := filepath.Glob(filepath.Join(dir, ".localhub-backup-*.partial"))
	for _, p := range matches {
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			m.Log.Warn("清理遗留备份临时文件失败", slog.String("error", err.Error()))
		}
	}
}

// SetRestoreFaultForTest 只供同进程测试注入真实执行路径故障。
// 它没有 HTTP、CLI 或配置入口，生产运行不会设置该函数。
func (m *Manager) SetRestoreFaultForTest(fn func(stage string) error) {
	m.restoreFault = fn
}

func (m *Manager) isRunning() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.running
}

// Start 启动一次备份。手动与自动共用同一执行器；并发请求返回 ErrBusy。
func (m *Manager) Start(ctx context.Context, trigger Trigger) (Run, error) {
	if trigger != TriggerManual && trigger != TriggerDaily && trigger != TriggerWeekly && trigger != TriggerInterval {
		return Run{}, fmt.Errorf("未知备份触发方式：%s", trigger)
	}
	// 恢复执行持有 restoreMu + dataMu；备份开始必须与恢复及恢复预览互斥。
	if !m.restoreMu.TryLock() {
		return Run{}, ErrBusy
	}
	if !m.dataMu.TryLock() {
		m.restoreMu.Unlock()
		return Run{}, ErrBusy
	}
	m.mu.Lock()
	if m.running {
		m.mu.Unlock()
		m.dataMu.Unlock()
		m.restoreMu.Unlock()
		return Run{}, ErrBusy
	}
	m.running = true
	m.mu.Unlock()

	failStart := func(err error) (Run, error) {
		m.mu.Lock()
		m.running = false
		m.mu.Unlock()
		m.dataMu.Unlock()
		m.restoreMu.Unlock()
		return Run{}, err
	}

	settings, err := m.Store.Get(ctx)
	if err != nil {
		return failStart(err)
	}
	startTime := time.Now()
	run := Run{
		ID:        newVersionID(startTime),
		Status:    StatusRunning,
		Trigger:   trigger,
		StartedAt: ts(startTime),
	}
	if err := m.Store.CreateRun(ctx, run); err != nil {
		return failStart(err)
	}
	if trigger != TriggerManual {
		if err := m.Store.MarkAutoStarted(ctx, startTime); err != nil {
			_ = m.Store.FinishFailed(context.Background(), run.ID, "记录自动计划失败："+err.Error(), time.Now())
			return failStart(err)
		}
	}
	if settings.BackupDir == "" {
		go m.execute(run, settings, "尚未配置本地备份目录")
		return run, nil
	}
	go m.execute(run, settings, "")
	return run, nil
}

func (m *Manager) execute(run Run, settings Settings, preflight string) {
	dataLocked := true
	defer func() {
		if dataLocked {
			m.dataMu.Unlock()
			m.restoreMu.Unlock()
		}
	}()
	defer func() {
		m.mu.Lock()
		m.running = false
		m.mu.Unlock()
	}()
	ctx, cancel := context.WithTimeout(context.Background(), backupOperationTimeout)
	defer cancel()

	var finalPath string
	partialPath := ""
	defer func() {
		if r := recover(); r != nil {
			m.finishFailed(run.ID, fmt.Sprintf("备份执行异常：%v", r))
			if partialPath != "" {
				_ = os.Remove(partialPath)
			}
		}
	}()

	if preflight != "" {
		m.finishFailed(run.ID, preflight)
		return
	}
	dir, err := ensureBackupDir(m.AllowedRoot, settings.BackupDir)
	if err != nil {
		m.finishFailed(run.ID, err.Error())
		return
	}
	partialPath = filepath.Join(dir, ".localhub-backup-"+run.ID+".partial")
	finalPath = filepath.Join(dir, backupFileName(run.ID))
	m.Log.Info("开始本地备份", slog.String("id", run.ID), slog.String("trigger", string(run.Trigger)))
	manifest, err := writeBackupArchive(ctx, m.Store.DB, m.DataDir, partialPath, run.ID, run.Trigger, parseTS(run.StartedAt))
	if err != nil {
		m.finishFailed(run.ID, err.Error())
		_ = os.Remove(partialPath)
		return
	}
	if _, err := verifyBackupArchive(partialPath, run.ID); err != nil {
		m.finishFailed(run.ID, "备份完整性校验失败："+err.Error())
		_ = os.Remove(partialPath)
		return
	}
	if err := os.Rename(partialPath, finalPath); err != nil {
		m.finishFailed(run.ID, "保存备份文件失败："+err.Error())
		_ = os.Remove(partialPath)
		return
	}
	partialPath = ""
	sum, size, err := hashFile(finalPath)
	if err != nil {
		_ = os.Remove(finalPath)
		m.finishFailed(run.ID, "读取备份文件失败："+err.Error())
		return
	}
	if err := m.Store.FinishSuccess(ctx, run.ID, size, sum, manifest.SchemaVersion, buildinfo.Version, time.Now()); err != nil {
		_ = os.Remove(finalPath)
		m.finishFailed(run.ID, err.Error())
		return
	}
	m.Log.Info("本地备份完成", slog.String("id", run.ID), slog.Int64("size", size), slog.Int("icons", len(manifest.Icons)))
	if err := m.cleanupRetention(ctx); err != nil {
		m.Log.Warn("清理旧备份失败", slog.String("error", err.Error()))
	}
	// 本地备份事务在此结束；远程上传使用独立 remoteMu，不能长时间占用本地执行锁。
	m.mu.Lock()
	m.running = false
	m.mu.Unlock()
	dataLocked = false
	m.dataMu.Unlock()
	m.restoreMu.Unlock()
	// 固定顺序：本地归档完成、完整性已验证、记录为 success 之后才允许远程上传。
	m.uploadAfterLocalSuccess(ctx, run.ID)
}

func (m *Manager) finishFailed(id, reason string) {
	if err := m.Store.FinishFailed(context.Background(), id, reason, time.Now()); err != nil {
		m.Log.Error("记录备份失败状态失败", slog.String("id", id), slog.String("error", err.Error()))
	}
	m.Log.Warn("本地备份失败", slog.String("id", id), slog.String("reason", reason))
}

func (m *Manager) uploadAfterLocalSuccess(ctx context.Context, id string) {
	if m.WebDAV == nil {
		if err := m.Store.SetRemoteNotConfigured(ctx, id, time.Now()); err != nil {
			m.Log.Warn("记录远程未配置失败", slog.String("id", id), slog.String("error", err.Error()))
		}
		return
	}
	cfg, err := m.WebDAV.Store.GetConfig(ctx)
	if err != nil {
		m.finishRemoteFailure(ctx, id, "", "读取 WebDAV 配置失败："+err.Error())
		return
	}
	if !cfg.Enabled {
		if err := m.Store.SetRemoteNotConfigured(ctx, id, time.Now()); err != nil {
			m.Log.Warn("记录远程未配置失败", slog.String("id", id), slog.String("error", err.Error()))
		}
		return
	}
	target, err := webDAVRemoteURL(cfg, backupFileName(id))
	if err != nil {
		m.finishRemoteFailure(ctx, id, "", "构造远程路径失败："+err.Error())
		return
	}
	if err := m.Store.PrepareRemote(ctx, id, target, time.Now()); err != nil {
		m.finishRemoteFailure(ctx, id, target, "准备远程上传失败："+err.Error())
		return
	}
	m.remoteMu.Lock()
	defer m.remoteMu.Unlock()
	if err := m.uploadRunLocked(ctx, id, cfg, target); err != nil {
		m.Log.Warn("远程上传失败，本地备份保持成功", slog.String("id", id), slog.String("reason", err.Error()))
	}
}

// RetryRemote 针对单个本地成功版本手动重试；不创建新的本地备份。
func (m *Manager) RetryRemote(ctx context.Context, id string) (Run, error) {
	if m.WebDAV == nil {
		return Run{}, ErrWebDAVUnavailable
	}
	run, err := m.Store.GetRun(ctx, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Run{}, ErrRunNotFound
		}
		return Run{}, err
	}
	if run.Status != StatusSuccess {
		return Run{}, fmt.Errorf("%w：只有本地备份成功的版本才能重试远程上传", ErrBackupIntegrity)
	}
	if run.RemoteStatus == RemoteSuccess {
		return Run{}, ErrRemoteAlreadySuccess
	}
	if run.RemoteStatus == RemoteUploading {
		return Run{}, ErrRemoteBusy
	}
	cfg, err := m.WebDAV.Store.GetConfig(ctx)
	if err != nil {
		return Run{}, err
	}
	if !cfg.Enabled {
		return Run{}, ErrWebDAVDisabled
	}
	if cfg.PasswordCipher == "" {
		return Run{}, fmt.Errorf("%w：WebDAV 密码未配置", ErrWebDAVUnavailable)
	}
	if _, _, _, err := m.validateLocalRun(ctx, *run); err != nil {
		return Run{}, err
	}
	target, err := webDAVRemoteURL(cfg, backupFileName(id))
	if err != nil {
		return Run{}, fmt.Errorf("%w：%v", ErrInvalidWebDAV, err)
	}
	if !m.remoteMu.TryLock() {
		return Run{}, ErrRemoteBusy
	}
	locked := true
	defer func() {
		if locked {
			m.remoteMu.Unlock()
		}
	}()
	if err := m.Store.PrepareRemote(ctx, id, target, time.Now()); err != nil {
		return Run{}, err
	}
	updated, err := m.Store.GetRun(ctx, id)
	if err != nil {
		return Run{}, err
	}
	locked = false
	go func() {
		defer m.remoteMu.Unlock()
		uploadCtx, cancel := context.WithTimeout(context.Background(), backupOperationTimeout)
		defer cancel()
		if err := m.uploadRunLocked(uploadCtx, id, cfg, target); err != nil {
			m.Log.Warn("手动重试远程上传失败", slog.String("id", id), slog.String("reason", err.Error()))
		}
	}()
	return *updated, nil
}

func (m *Manager) uploadRunLocked(ctx context.Context, id string, cfg webDAVConfig, target string) error {
	run, err := m.Store.GetRun(ctx, id)
	if err != nil {
		return err
	}
	if run.Status != StatusSuccess {
		return fmt.Errorf("%w：本地备份未处于成功状态", ErrBackupIntegrity)
	}
	localPath, sum, size, err := m.validateLocalRun(ctx, *run)
	if err != nil {
		m.finishRemoteFailure(ctx, id, target, err.Error())
		return err
	}
	if _, err := m.Store.MarkRemoteUploading(ctx, id, target, time.Now()); err != nil {
		m.finishRemoteFailure(ctx, id, target, "占用远程上传状态失败："+err.Error())
		return err
	}
	password, err := m.WebDAV.Store.decrypt(cfg.PasswordCipher)
	if err != nil {
		reason := "读取 WebDAV 密码失败：" + err.Error()
		m.finishRemoteFailure(ctx, id, target, reason)
		return fmt.Errorf("%w：%s", ErrWebDAVUnavailable, reason)
	}
	remotePath, remoteSize, remoteSHA, err := m.WebDAV.Upload(ctx, cfg, password, localPath, backupFileName(id), sum, size)
	if err != nil {
		m.finishRemoteFailure(ctx, id, target, err.Error())
		return err
	}
	if remotePath == "" {
		remotePath = target
	}
	if err := m.Store.FinishRemoteSuccess(ctx, id, remotePath, remoteSize, remoteSHA, time.Now()); err != nil {
		return err
	}
	m.Log.Info("远程备份完成", slog.String("id", id), slog.String("path", remotePath), slog.Int64("size", remoteSize))
	return nil
}

func (m *Manager) validateLocalRun(ctx context.Context, run Run) (string, string, int64, error) {
	if run.FileName == "" {
		return "", "", 0, fmt.Errorf("%w：备份记录缺少文件名", ErrBackupIntegrity)
	}
	name := filepath.Base(run.FileName)
	if name != run.FileName || !strings.HasPrefix(name, "localhub-backup-") || !strings.HasSuffix(name, ".tar.gz") {
		return "", "", 0, fmt.Errorf("%w：备份文件名非法", ErrBackupIntegrity)
	}
	settings, err := m.Store.Get(ctx)
	if err != nil {
		return "", "", 0, err
	}
	dir, err := ensureBackupDir(m.AllowedRoot, settings.BackupDir)
	if err != nil {
		return "", "", 0, err
	}
	localPath := filepath.Join(dir, name)
	st, err := os.Stat(localPath)
	if err != nil {
		if os.IsNotExist(err) {
			return "", "", 0, fmt.Errorf("%w：本地备份文件不存在", ErrBackupFileMissing)
		}
		return "", "", 0, fmt.Errorf("读取本地备份文件失败：%v", err)
	}
	if !st.Mode().IsRegular() {
		return "", "", 0, fmt.Errorf("%w：本地备份不是普通文件", ErrBackupIntegrity)
	}
	if run.SizeBytes > 0 && st.Size() != run.SizeBytes {
		return "", "", 0, fmt.Errorf("%w：本地备份大小与记录不一致", ErrBackupIntegrity)
	}
	if _, err := verifyBackupArchive(localPath, run.ID); err != nil {
		return "", "", 0, fmt.Errorf("%w：%v", ErrBackupIntegrity, err)
	}
	sum, size, err := hashFile(localPath)
	if err != nil {
		return "", "", 0, fmt.Errorf("计算本地备份校验值失败：%v", err)
	}
	if run.SHA256 != "" && !strings.EqualFold(run.SHA256, sum) {
		return "", "", 0, fmt.Errorf("%w：本地备份 SHA-256 与记录不一致", ErrBackupIntegrity)
	}
	return localPath, sum, size, nil
}

func (m *Manager) finishRemoteFailure(ctx context.Context, id, path, reason string) {
	if err := m.Store.FinishRemoteFailed(ctx, id, path, reason, time.Now()); err != nil {
		m.Log.Warn("记录远程失败状态失败", slog.String("id", id), slog.String("error", err.Error()))
	}
}

// cleanupRetention 只删除超过保留数量的成功版本，失败版本不占名额，最新成功版本永不删除。
func (m *Manager) cleanupRetention(ctx context.Context) error {
	settings, err := m.Store.Get(ctx)
	if err != nil {
		return err
	}
	retention := settings.Retention
	if retention < 1 {
		retention = 7
	}
	runs, err := m.Store.SuccessRuns(ctx, 1000)
	if err != nil {
		return err
	}
	if len(runs) <= retention {
		return nil
	}
	dir, err := ensureBackupDir(m.AllowedRoot, settings.BackupDir)
	if err != nil {
		return err
	}
	var firstErr error
	for _, r := range runs[retention:] {
		name := r.FileName
		if name == "" {
			name = backupFileName(r.ID)
		}
		if filepath.Base(name) != name || !strings.HasPrefix(name, "localhub-backup-") || !strings.HasSuffix(name, ".tar.gz") {
			if firstErr == nil {
				firstErr = fmt.Errorf("拒绝删除非法备份文件名：%q", name)
			}
			continue
		}
		p := filepath.Join(dir, name)
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			if firstErr == nil {
				firstErr = fmt.Errorf("删除旧备份文件失败：%w", err)
			}
			continue
		}
		if err := m.Store.DeleteRun(ctx, r.ID); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		m.Log.Info("清理旧备份版本", slog.String("id", r.ID), slog.String("file", name))
	}
	return firstErr
}

func (m *Manager) Settings(ctx context.Context) (Settings, error) { return m.Store.Get(ctx) }

func (m *Manager) SaveSettings(ctx context.Context, in SettingsInput) (Settings, error) {
	return m.Store.SaveSettings(ctx, in, m.AllowedRoot, time.Now())
}

func (m *Manager) History(ctx context.Context, limit int) ([]Run, error) {
	return m.Store.ListRuns(ctx, limit)
}

func (m *Manager) LastRun(ctx context.Context) (*Run, error) { return m.Store.LastRun(ctx) }

func (m *Manager) Counts(ctx context.Context) (int, int, error) { return m.Store.Counts(ctx) }

func (m *Manager) Directory(ctx context.Context) (DirectoryStatus, error) {
	settings, err := m.Store.Get(ctx)
	if err != nil {
		return DirectoryStatus{}, err
	}
	return InspectDirectory(settings, m.AllowedRoot), nil
}

// Overview 组合界面首屏数据；不把绝对宿主机路径之外的任何敏感信息返回前端。
func (m *Manager) Overview(ctx context.Context) (Overview, error) {
	settings, err := m.Store.Get(ctx)
	if err != nil {
		return Overview{}, err
	}
	last, err := m.Store.LastRun(ctx)
	if err != nil {
		return Overview{}, err
	}
	success, failed, err := m.Store.Counts(ctx)
	if err != nil {
		return Overview{}, err
	}
	webdav := WebDAVSettings{State: WebDAVUnavailable}
	if m.WebDAV != nil {
		if st, err := m.WebDAV.Settings(ctx); err == nil {
			webdav = st
		}
	}
	out := Overview{
		Settings:     settings,
		Directory:    InspectDirectory(settings, m.AllowedRoot),
		WebDAV:       webdav,
		LastRun:      last,
		Timezone:     backupTimezone,
		SuccessCount: success,
		FailedCount:  failed,
		HistoryLimit: 100,
		BackupFormat: backupFormat,
	}
	if last != nil && last.Status == StatusRunning {
		out.Running = last
	}
	next := NextRun(settings, time.Now())
	if !next.IsZero() {
		out.NextRunAt = next.Format(time.RFC3339)
	}
	return out, nil
}

func newVersionID(now time.Time) string {
	b := make([]byte, 4)
	if _, err := rand.Read(b); err != nil {
		return now.UTC().Format("20060102T150405Z") + "-" + fmt.Sprintf("%08x", now.UnixNano()&0xffffffff)
	}
	return now.UTC().Format("20060102T150405Z") + "-" + hex.EncodeToString(b)
}

// ErrNotRunning 仅用于内部状态核对。
var ErrNotRunning = errors.New("backup not running")
