package backup

import (
	"context"
	"crypto/rand"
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

// Manager 是 LocalHub 唯一备份执行入口。手动、每日、每周和间隔计划都调用 Start。
type Manager struct {
	DataDir     string
	AllowedRoot string
	Store       *Store
	Log         *slog.Logger

	mu      sync.Mutex
	running bool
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
	return m, nil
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
	m.mu.Lock()
	if m.running {
		m.mu.Unlock()
		return Run{}, ErrBusy
	}
	m.running = true
	m.mu.Unlock()

	failStart := func(err error) (Run, error) {
		m.mu.Lock()
		m.running = false
		m.mu.Unlock()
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
}

func (m *Manager) finishFailed(id, reason string) {
	if err := m.Store.FinishFailed(context.Background(), id, reason, time.Now()); err != nil {
		m.Log.Error("记录备份失败状态失败", slog.String("id", id), slog.String("error", err.Error()))
	}
	m.Log.Warn("本地备份失败", slog.String("id", id), slog.String("reason", reason))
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
	out := Overview{
		Settings:     settings,
		Directory:    InspectDirectory(settings, m.AllowedRoot),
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
