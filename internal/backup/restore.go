package backup

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/laoXuHome/LocalHub/internal/datadir"
)

const (
	restoreFormatVersion = "localhub-backup-v1"
	minRestoreSchema     = 9
	maxRestoreArchive    = int64(8 << 30)
	maxRestoreEntries    = 200000
	maxRestoreExpanded   = int64(16 << 30)
)

type RestoreScope string

const (
	RestoreScopeAll              RestoreScope = "all"
	RestoreScopeBookmarksLayouts RestoreScope = "bookmarks_layouts"
	RestoreScopeIcons            RestoreScope = "icons"
	RestoreScopeConfig           RestoreScope = "config"
)

type RestoreState string

const (
	RestoreIdle         RestoreState = "idle"
	RestoreInspecting   RestoreState = "inspecting"
	RestoreReady        RestoreState = "ready"
	RestoreIncompatible RestoreState = "incompatible"
	RestoreCorrupted    RestoreState = "corrupted"
	RestoreFailed       RestoreState = "failed"
)

type RestoreCompatibility string

const (
	CompatibilityCompatible   RestoreCompatibility = "compatible"
	CompatibilityUpgradeable  RestoreCompatibility = "upgradeable"
	CompatibilityIncompatible RestoreCompatibility = "incompatible"
	CompatibilityCorrupted    RestoreCompatibility = "corrupted"
)

type RestoreCheck struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Status string `json:"status"`
	Detail string `json:"detail"`
}

type RestoreContent struct {
	Key         string   `json:"key"`
	Label       string   `json:"label"`
	Available   bool     `json:"available"`
	Count       int      `json:"count"`
	Detail      string   `json:"detail"`
	Requires    []string `json:"requires,omitempty"`
	Independent bool     `json:"independent"`
}

type RestoreExcluded struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Reason string `json:"reason"`
}

type RestoreLayouts struct {
	Desktop int `json:"desktop"`
	Mobile  int `json:"mobile"`
	Total   int `json:"total"`
}

type RestorePreviewInput struct {
	Scope RestoreScope `json:"scope"`
}

type RestorePreview struct {
	State                RestoreState         `json:"state"`
	Scope                RestoreScope         `json:"scope"`
	RunID                string               `json:"run_id"`
	FileName             string               `json:"file_name"`
	BackupTime           string               `json:"backup_time"`
	SizeBytes            int64                `json:"size_bytes"`
	SHA256               string               `json:"sha256"`
	SHA256OK             bool                 `json:"sha256_ok"`
	ArchiveOK            bool                 `json:"archive_ok"`
	DatabaseOK           bool                 `json:"database_ok"`
	Format               string               `json:"format"`
	SchemaVersion        int                  `json:"schema_version"`
	CurrentSchemaVersion int                  `json:"current_schema_version"`
	Compatibility        RestoreCompatibility `json:"compatibility"`
	BookmarkCount        int                  `json:"bookmark_count"`
	IconCount            int                  `json:"icon_count"`
	Layouts              RestoreLayouts       `json:"layouts"`
	Content              []RestoreContent     `json:"content"`
	Requested            []string             `json:"requested"`
	Selected             []string             `json:"selected"`
	Excluded             []RestoreExcluded    `json:"excluded"`
	Checks               []RestoreCheck       `json:"checks"`
	Message              string               `json:"message"`
	InspectedAt          string               `json:"inspected_at"`
}

var (
	ErrRestoreNotRestorable = errors.New("backup is not restorable")
	ErrRestoreBusy          = errors.New("restore preview already running")
	ErrRestoreConflict      = errors.New("backup or restore operation already running")
	ErrRestoreConfirmation  = errors.New("restore confirmation missing")
	ErrRestoreNoContent     = errors.New("restore has no selected business content")
	ErrInvalidRestoreScope  = errors.New("invalid restore scope")
)

type inspectFailure struct {
	state RestoreState
	msg   string
}

func (e *inspectFailure) Error() string { return e.msg }

func corrupted(msg string) error { return &inspectFailure{state: RestoreCorrupted, msg: msg} }
func failure(msg string) error   { return &inspectFailure{state: RestoreFailed, msg: msg} }

func (m *Manager) PreviewRestore(ctx context.Context, runID string, scope RestoreScope) (RestorePreview, error) {
	if !validRestoreScope(scope) {
		return RestorePreview{}, fmt.Errorf("%w：%s", ErrInvalidRestoreScope, scope)
	}
	if !m.restoreMu.TryLock() {
		return RestorePreview{}, ErrRestoreBusy
	}
	defer m.restoreMu.Unlock()
	return m.previewRestoreLocked(ctx, runID, scope)
}

// previewRestoreLocked 假定调用方已持有 restoreMu，供预览与执行启动复用同一套检查。
func (m *Manager) previewRestoreLocked(ctx context.Context, runID string, scope RestoreScope) (RestorePreview, error) {
	run, err := m.Store.GetRun(ctx, runID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return RestorePreview{}, ErrRunNotFound
		}
		return RestorePreview{}, fmt.Errorf("%w：读取备份记录失败", failure("读取备份记录异常"))
	}
	if run.Status != StatusSuccess {
		return RestorePreview{}, ErrRestoreNotRestorable
	}
	settings, err := m.Store.Get(ctx)
	if err != nil {
		return m.failedPreview(run, scope, "读取备份设置失败"), nil
	}
	dir, err := m.previewBackupDir(settings.BackupDir)
	if err != nil {
		return m.failedPreview(run, scope, "备份目录不可用"), nil
	}
	if run.FileName != backupFileName(run.ID) {
		return m.corruptedPreview(run, scope, "备份记录文件名不合法"), nil
	}
	archivePath := filepath.Join(dir, backupFileName(run.ID))
	info, err := os.Lstat(archivePath)
	if err != nil {
		return m.corruptedPreview(run, scope, "备份文件不存在或不可读取"), nil
	}
	if !info.Mode().IsRegular() {
		return m.corruptedPreview(run, scope, "备份文件不是普通文件"), nil
	}
	if info.Size() <= 0 || info.Size() > maxRestoreArchive || run.SizeBytes <= 0 {
		return m.corruptedPreview(run, scope, "备份文件大小不合理"), nil
	}
	if info.Size() != run.SizeBytes {
		return m.corruptedPreview(run, scope, "备份文件大小与记录不一致"), nil
	}
	sum, _, err := hashFile(archivePath)
	if err != nil {
		return m.corruptedPreview(run, scope, "读取备份文件失败"), nil
	}
	if run.SHA256 == "" || sum != run.SHA256 {
		return m.corruptedPreview(run, scope, "SHA-256 与备份记录不一致"), nil
	}
	return m.inspectArchive(ctx, run, scope, archivePath)
}

// previewBackupDir 只解析并校验既有备份目录，不在预览期间创建目录或写探测文件。
func (m *Manager) previewBackupDir(requested string) (string, error) {
	req := strings.TrimSpace(requested)
	if req == "" || !filepath.IsAbs(req) || strings.ContainsRune(req, 0) {
		return "", fmt.Errorf("备份目录非法")
	}
	root, err := filepath.EvalSymlinks(filepath.Clean(m.AllowedRoot))
	if err != nil {
		return "", fmt.Errorf("数据根不可用")
	}
	real, err := filepath.EvalSymlinks(filepath.Clean(req))
	if err != nil {
		return "", fmt.Errorf("备份目录不可用")
	}
	if err := datadir.Within(real, root); err != nil {
		return "", err
	}
	st, err := os.Stat(real)
	if err != nil || !st.IsDir() {
		return "", fmt.Errorf("备份目录不可用")
	}
	return real, nil
}

func validRestoreScope(scope RestoreScope) bool {
	return scope == RestoreScopeAll || scope == RestoreScopeBookmarksLayouts ||
		scope == RestoreScopeIcons || scope == RestoreScopeConfig
}

func (m *Manager) failedPreview(run *Run, scope RestoreScope, msg string) RestorePreview {
	p := m.basePreview(run, scope)
	p.State = RestoreFailed
	p.Message = msg
	p.InspectedAt = ts(time.Now())
	return p
}

func (m *Manager) corruptedPreview(run *Run, scope RestoreScope, msg string) RestorePreview {
	p := m.basePreview(run, scope)
	p.State = RestoreCorrupted
	p.Compatibility = CompatibilityCorrupted
	p.Message = msg
	p.Checks = []RestoreCheck{
		{Key: "file", Label: "备份文件", Status: "fail", Detail: msg},
	}
	p.InspectedAt = ts(time.Now())
	return p
}

func (m *Manager) basePreview(run *Run, scope RestoreScope) RestorePreview {
	excluded := []RestoreExcluded{
		{Key: "admin_password", Label: "管理员明文密码", Reason: "数据库只保存 bcrypt 哈希，归档不含明文密码"},
		{Key: "sessions", Label: "登录会话", Reason: "sessions 与 login_attempts 已在生成快照时删除"},
		{Key: "session_secret", Label: "会话秘密", Reason: "服务端会话秘密不进入备份归档"},
		{Key: "webdav_password", Label: "WebDAV 明文密码", Reason: "只保存加密后的配置，归档不含明文密码"},
		{Key: "webdav_key", Label: "WebDAV 加密密钥", Reason: "密钥位于数据目录，不进入归档"},
	}
	return RestorePreview{
		State:                RestoreIdle,
		Scope:                scope,
		RunID:                run.ID,
		FileName:             run.FileName,
		BackupTime:           run.FinishedAt,
		SizeBytes:            run.SizeBytes,
		SHA256:               run.SHA256,
		Format:               restoreFormatVersion,
		Layouts:              RestoreLayouts{},
		Content:              []RestoreContent{},
		Requested:            []string{},
		Selected:             []string{},
		Excluded:             excluded,
		Checks:               []RestoreCheck{},
		CurrentSchemaVersion: m.Store.DB.Version,
	}
}

func (m *Manager) inspectArchive(ctx context.Context, run *Run, scope RestoreScope, archivePath string) (RestorePreview, error) {
	p := m.basePreview(run, scope)
	p.State = RestoreInspecting
	p.SHA256OK = true
	p.Checks = []RestoreCheck{}

	tmpDir, err := os.MkdirTemp("", "localhub-restore-preview-*")
	if err != nil {
		p.State = RestoreFailed
		p.Message = "无法创建临时检查目录"
		p.InspectedAt = ts(time.Now())
		return p, nil
	}
	defer os.RemoveAll(tmpDir)

	f, err := os.Open(archivePath)
	if err != nil {
		return m.corruptedFromInspect(p, "打开备份归档失败"), nil
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return m.corruptedFromInspect(p, "备份归档不是合法 gzip"), nil
	}

	tr := tar.NewReader(gz)
	seen := map[string]bool{}
	expected := map[string]archiveFile{}
	var manifest archiveManifest
	haveManifest := false
	dbPath := filepath.Join(tmpDir, "snapshot.db")
	var expanded int64
	entries := 0
	iconSeen := 0

	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return m.corruptedFromInspect(p, "TAR 归档结构损坏"), nil
		}
		entries++
		if entries > maxRestoreEntries {
			return m.corruptedFromInspect(p, "归档条目数量超过安全上限"), nil
		}
		name, err := safeArchiveName(h.Name)
		if err != nil {
			return m.corruptedFromInspect(p, "归档包含非法路径"), nil
		}
		if h.Typeflag != tar.TypeReg {
			return m.corruptedFromInspect(p, "归档包含符号链接或非普通文件"), nil
		}
		if seen[name] {
			return m.corruptedFromInspect(p, "归档包含重复文件"), nil
		}
		seen[name] = true
		if h.Size < 0 || h.Size > maxRestoreExpanded {
			return m.corruptedFromInspect(p, "归档条目大小异常"), nil
		}
		expanded += h.Size
		if expanded > maxRestoreExpanded {
			return m.corruptedFromInspect(p, "归档解压体积超过安全上限"), nil
		}
		if name == manifestName {
			if haveManifest {
				return m.corruptedFromInspect(p, "归档包含重复清单"), nil
			}
			b, err := io.ReadAll(io.LimitReader(tr, 2<<20))
			if err != nil {
				return m.corruptedFromInspect(p, "读取备份清单失败"), nil
			}
			if err := json.Unmarshal(b, &manifest); err != nil {
				return m.corruptedFromInspect(p, "备份清单不是合法 JSON"), nil
			}
			if err := validateManifest(manifest, run.ID); err != nil {
				return m.corruptedFromInspect(p, err.Error()), nil
			}
			expected[manifest.Database.Path] = manifest.Database
			for _, ic := range manifest.Icons {
				expected[ic.Path] = ic
			}
			haveManifest = true
			continue
		}
		if !haveManifest {
			return m.corruptedFromInspect(p, "备份清单不是首个条目"), nil
		}
		want, ok := expected[name]
		if !ok {
			return m.corruptedFromInspect(p, "归档包含清单外文件"), nil
		}
		if name == databaseName {
			if err := os.MkdirAll(filepath.Dir(dbPath), 0o700); err != nil {
				p.State = RestoreFailed
				p.Message = "无法创建临时检查目录"
				p.InspectedAt = ts(time.Now())
				return p, nil
			}
			out, err := os.OpenFile(dbPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
			if err != nil {
				p.State = RestoreFailed
				p.Message = "无法写入临时数据库副本"
				p.InspectedAt = ts(time.Now())
				return p, nil
			}
			_, copyErr := io.Copy(out, io.LimitReader(tr, want.Size+1))
			closeErr := out.Close()
			if copyErr != nil || closeErr != nil {
				return m.corruptedFromInspect(p, "读取数据库条目失败"), nil
			}
			hsh, size, err := hashFile(dbPath)
			if err != nil || size != want.Size || hsh != want.SHA256 {
				return m.corruptedFromInspect(p, "数据库条目校验失败"), nil
			}
			continue
		}
		if strings.HasPrefix(name, "icons/") {
			if err := validateIconPath(name); err != nil {
				return m.corruptedFromInspect(p, err.Error()), nil
			}
			hsh := sha256.New()
			n, err := io.Copy(hsh, io.LimitReader(tr, want.Size+1))
			if err != nil {
				return m.corruptedFromInspect(p, "读取图标条目失败"), nil
			}
			if n != want.Size || hex.EncodeToString(hsh.Sum(nil)) != want.SHA256 {
				return m.corruptedFromInspect(p, "图标条目校验失败"), nil
			}
			iconSeen++
			continue
		}
		return m.corruptedFromInspect(p, "归档包含不允许的文件类型"), nil
	}
	if err := gz.Close(); err != nil {
		return m.corruptedFromInspect(p, "备份归档 CRC 校验失败"), nil
	}
	if !haveManifest {
		return m.corruptedFromInspect(p, "备份归档缺少清单"), nil
	}
	for pth := range expected {
		if !seen[pth] {
			return m.corruptedFromInspect(p, "备份归档缺少必需文件"), nil
		}
	}
	if iconSeen != len(manifest.Icons) {
		return m.corruptedFromInspect(p, "归档图标数量与清单不一致"), nil
	}

	p.Format = manifest.Format
	p.SchemaVersion = manifest.SchemaVersion
	p.BackupTime = manifest.CreatedAt
	p.ArchiveOK = true
	p.Checks = append(p.Checks, RestoreCheck{Key: "file", Label: "备份文件", Status: "pass", Detail: "文件存在，大小与记录一致"})
	p.Checks = append(p.Checks, RestoreCheck{Key: "sha256", Label: "SHA-256", Status: "pass", Detail: "归档整体哈希与记录一致"})
	p.Checks = append(p.Checks, RestoreCheck{Key: "archive", Label: "TAR/GZIP 结构", Status: "pass", Detail: "压缩流、条目哈希与清单一致"})
	p.Checks = append(p.Checks, RestoreCheck{Key: "paths", Label: "路径与文件类型", Status: "pass", Detail: "无路径穿越、符号链接、重复或非法文件"})

	if manifest.Format != restoreFormatVersion {
		p.State = RestoreIncompatible
		p.Compatibility = CompatibilityIncompatible
		p.Message = "不识别该备份格式，禁止进入恢复确认"
		p.InspectedAt = ts(time.Now())
		return p, nil
	}
	current := m.Store.DB.Version
	p.CurrentSchemaVersion = current
	switch {
	case manifest.SchemaVersion > current:
		p.State = RestoreIncompatible
		p.Compatibility = CompatibilityIncompatible
		p.Message = "备份 schema 版本高于当前程序，禁止恢复"
	case manifest.SchemaVersion < minRestoreSchema:
		p.State = RestoreIncompatible
		p.Compatibility = CompatibilityIncompatible
		p.Message = "备份 schema 版本过低，当前程序不支持"
	case manifest.SchemaVersion < current:
		p.Compatibility = CompatibilityUpgradeable
	default:
		p.Compatibility = CompatibilityCompatible
	}
	if p.State == RestoreIncompatible {
		p.Checks = append(p.Checks, RestoreCheck{Key: "compatibility", Label: "版本兼容性", Status: "fail", Detail: p.Message})
		p.InspectedAt = ts(time.Now())
		return p, nil
	}

	stats, dbErr := inspectSnapshotDB(ctx, dbPath, manifest.SchemaVersion, manifest.Icons)
	if dbErr != nil {
		return m.databaseCorrupted(p, "SQLite 数据库完整性校验失败"), nil
	}
	p.DatabaseOK = true
	p.BookmarkCount = stats.Bookmarks
	p.IconCount = len(manifest.Icons)
	p.Layouts = stats.Layouts
	p.Checks = append(p.Checks, RestoreCheck{Key: "database", Label: "SQLite 完整性", Status: "pass", Detail: "PRAGMA integrity_check = ok"})
	p.Checks = append(p.Checks, RestoreCheck{Key: "required", Label: "必需文件", Status: "pass", Detail: "清单与数据库快照齐全"})
	p.Checks = append(p.Checks, RestoreCheck{Key: "icons", Label: "图标文件", Status: "pass", Detail: fmt.Sprintf("%d 个图标路径合法且与清单一致", len(manifest.Icons))})
	p.Checks = append(p.Checks, RestoreCheck{Key: "compatibility", Label: "版本兼容性", Status: "pass", Detail: compatibilityDetail(p.Compatibility, manifest.SchemaVersion, current)})

	p.Content = buildRestoreContent(stats, len(manifest.Icons))
	p.Requested, p.Selected = selectRestoreContent(p.Content, scope)
	p.State = RestoreReady
	p.Message = "检查通过，可确认执行恢复；执行前将自动创建恢复前快照"
	p.InspectedAt = ts(time.Now())
	return p, nil
}

func (m *Manager) corruptedFromInspect(p RestorePreview, msg string) RestorePreview {
	p.State = RestoreCorrupted
	p.Compatibility = CompatibilityCorrupted
	p.Message = msg
	p.ArchiveOK = false
	p.DatabaseOK = false
	p.Checks = append(p.Checks, RestoreCheck{Key: "inspect", Label: "完整性检查", Status: "fail", Detail: msg})
	p.InspectedAt = ts(time.Now())
	return p
}

func (m *Manager) databaseCorrupted(p RestorePreview, msg string) RestorePreview {
	p.State = RestoreCorrupted
	p.Compatibility = CompatibilityCorrupted
	p.Message = msg
	p.ArchiveOK = true
	p.DatabaseOK = false
	p.Checks = append(p.Checks, RestoreCheck{Key: "database", Label: "SQLite 完整性", Status: "fail", Detail: msg})
	p.InspectedAt = ts(time.Now())
	return p
}

func safeArchiveName(name string) (string, error) {
	if name == "" || strings.ContainsRune(name, 0) || strings.Contains(name, `\`) {
		return "", fmt.Errorf("非法归档路径")
	}
	trimmed := strings.TrimPrefix(name, "./")
	clean := path.Clean(trimmed)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || strings.HasPrefix(clean, "/") {
		return "", fmt.Errorf("归档路径穿越")
	}
	if clean != trimmed {
		return "", fmt.Errorf("归档路径不规范")
	}
	return clean, nil
}

func validateManifest(m archiveManifest, runID string) error {
	if m.VersionID == "" || m.VersionID != runID || m.FileName != backupFileName(runID) {
		return fmt.Errorf("备份清单版本标识不匹配")
	}
	if m.Format == "" || m.SchemaVersion <= 0 || m.CreatedAt == "" {
		return fmt.Errorf("备份清单缺少必要元数据")
	}
	if m.Database.Path != databaseName || m.Database.Size <= 0 || !validSHA256(m.Database.SHA256) {
		return fmt.Errorf("备份清单数据库条目非法")
	}
	if len(m.Icons) > maxRestoreEntries {
		return fmt.Errorf("备份清单图标数量超限")
	}
	seen := map[string]bool{}
	for _, ic := range m.Icons {
		name, err := safeArchiveName(ic.Path)
		if err != nil || name != ic.Path {
			return fmt.Errorf("图标路径非法")
		}
		if err := validateIconPath(ic.Path); err != nil {
			return err
		}
		if ic.Size <= 0 || !validSHA256(ic.SHA256) {
			return fmt.Errorf("图标条目元数据非法")
		}
		if seen[ic.Path] {
			return fmt.Errorf("图标路径重复")
		}
		seen[ic.Path] = true
	}
	return nil
}

func validSHA256(s string) bool {
	if len(s) != 64 {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

func validateIconPath(name string) error {
	if !strings.HasPrefix(name, "icons/") {
		return fmt.Errorf("图标不在 icons 目录")
	}
	base := path.Base(name)
	if base == "." || base == ".." || strings.HasPrefix(base, ".") {
		return fmt.Errorf("图标文件名非法")
	}
	switch strings.ToLower(path.Ext(base)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".ico":
		return nil
	default:
		return fmt.Errorf("图标文件类型不允许")
	}
}

type snapshotStats struct {
	Bookmarks int
	Layouts   RestoreLayouts
	Config    int
}

func inspectSnapshotDB(ctx context.Context, dbPath string, manifestSchema int, icons []archiveFile) (snapshotStats, error) {
	s, err := sql.Open("sqlite", "file:"+dbPath+"?mode=ro&_pragma=busy_timeout(5000)")
	if err != nil {
		return snapshotStats{}, err
	}
	defer s.Close()
	s.SetMaxOpenConns(1)
	if err := s.PingContext(ctx); err != nil {
		return snapshotStats{}, err
	}
	var integrity string
	if err := s.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&integrity); err != nil {
		return snapshotStats{}, err
	}
	if strings.TrimSpace(integrity) != "ok" {
		return snapshotStats{}, fmt.Errorf("integrity check: %s", integrity)
	}
	var dbSchema int
	if err := s.QueryRowContext(ctx, `SELECT COALESCE(MAX(version),0) FROM schema_migrations`).Scan(&dbSchema); err != nil {
		return snapshotStats{}, err
	}
	if dbSchema != manifestSchema {
		return snapshotStats{}, fmt.Errorf("schema mismatch")
	}
	var stats snapshotStats
	if err := s.QueryRowContext(ctx, `SELECT COUNT(*) FROM bookmarks`).Scan(&stats.Bookmarks); err != nil {
		return snapshotStats{}, err
	}
	layoutRows, err := s.QueryContext(ctx, `SELECT device, COUNT(*) FROM bookmark_layouts GROUP BY device`)
	if err != nil {
		return snapshotStats{}, err
	}
	for layoutRows.Next() {
		var device string
		var n int
		if err := layoutRows.Scan(&device, &n); err != nil {
			layoutRows.Close()
			return snapshotStats{}, err
		}
		if device == "desktop" {
			stats.Layouts.Desktop = n
		} else if device == "mobile" {
			stats.Layouts.Mobile = n
		}
	}
	if err := layoutRows.Err(); err != nil {
		layoutRows.Close()
		return snapshotStats{}, err
	}
	layoutRows.Close()
	stats.Layouts.Total = stats.Layouts.Desktop + stats.Layouts.Mobile
	if err := s.QueryRowContext(ctx, `SELECT COUNT(*) FROM network_targets`).Scan(&stats.Config); err != nil {
		return snapshotStats{}, err
	}
	// 每个书签引用的图标必须真实存在，且不能是穿越路径或未知扩展名。
	rows, err := s.QueryContext(ctx, `SELECT icon_file FROM bookmarks WHERE icon_file <> ''`)
	if err != nil {
		return snapshotStats{}, err
	}
	defer rows.Close()
	iconSet := map[string]bool{}
	for _, ic := range icons {
		iconSet[ic.Path] = true
	}
	for rows.Next() {
		var file string
		if err := rows.Scan(&file); err != nil {
			return snapshotStats{}, err
		}
		if err := validateIconPath("icons/" + file); err != nil || !iconSet["icons/"+file] {
			return snapshotStats{}, fmt.Errorf("referenced icon missing or invalid")
		}
	}
	if err := rows.Err(); err != nil {
		return snapshotStats{}, err
	}
	return stats, nil
}

func buildRestoreContent(stats snapshotStats, icons int) []RestoreContent {
	return []RestoreContent{
		{Key: "database", Label: "SQLite 数据库", Available: true, Count: 1, Detail: "完整数据库快照，包含下列业务数据", Independent: true},
		{Key: "bookmarks", Label: "书签数据", Available: stats.Bookmarks > 0, Count: stats.Bookmarks, Detail: fmt.Sprintf("%d 个书签", stats.Bookmarks), Requires: []string{"database"}, Independent: false},
		{Key: "layouts", Label: "桌面与移动布局", Available: stats.Layouts.Total > 0, Count: stats.Layouts.Total, Detail: fmt.Sprintf("桌面 %d 项，移动 %d 项", stats.Layouts.Desktop, stats.Layouts.Mobile), Requires: []string{"database"}, Independent: false},
		{Key: "icons", Label: "图标文件", Available: icons > 0, Count: icons, Detail: fmt.Sprintf("%d 个图标文件", icons), Independent: true},
		{Key: "config", Label: "必要业务配置", Available: stats.Config > 0, Count: stats.Config, Detail: fmt.Sprintf("%d 个网络探测目标等业务配置", stats.Config), Requires: []string{"database"}, Independent: false},
	}
}

// selectRestoreContent 将“用户主动选择”和“实际纳入恢复范围”分开。
// selected 会按数据库、书签、布局、图标、配置的稳定顺序输出，并补入必要依赖。
func selectRestoreContent(content []RestoreContent, scope RestoreScope) ([]string, []string) {
	available := map[string]bool{}
	for _, item := range content {
		available[item.Key] = item.Available
	}
	candidates := []string{"database", "bookmarks", "layouts", "icons", "config"}
	switch scope {
	case RestoreScopeAll:
		// 全部恢复只主动选择实际存在的内容。
	case RestoreScopeBookmarksLayouts:
		candidates = []string{"bookmarks", "layouts"}
	case RestoreScopeIcons:
		candidates = []string{"icons"}
	case RestoreScopeConfig:
		candidates = []string{"config"}
	}
	requested := make([]string, 0, len(candidates))
	selectedSet := map[string]bool{}
	for _, key := range candidates {
		if available[key] {
			requested = append(requested, key)
			selectedSet[key] = true
		}
	}
	for _, key := range requested {
		if key == "bookmarks" || key == "layouts" || key == "config" {
			if available["database"] {
				selectedSet["database"] = true
			}
		}
	}
	ordered := []string{"database", "bookmarks", "layouts", "icons", "config"}
	selected := make([]string, 0, len(selectedSet))
	for _, key := range ordered {
		if selectedSet[key] {
			selected = append(selected, key)
		}
	}
	return requested, selected
}

func compatibilityDetail(c RestoreCompatibility, schema, current int) string {
	switch c {
	case CompatibilityCompatible:
		return fmt.Sprintf("格式与 schema v%d 兼容", schema)
	case CompatibilityUpgradeable:
		return fmt.Sprintf("schema v%d 可升级到当前 v%d", schema, current)
	case CompatibilityIncompatible:
		return "版本不兼容，禁止恢复"
	default:
		return "完整性检查失败"
	}
}
