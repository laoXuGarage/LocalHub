package backup

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"database/sql"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/laoXuHome/LocalHub/internal/db"
)

func testDB(t *testing.T) (*db.DB, string) {
	t.Helper()
	dir := t.TempDir()
	d, err := db.Open(filepath.Join(dir, "localhub.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = d.Close() })
	if err := d.Migrate(context.Background()); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "icons"), 0o750); err != nil {
		t.Fatal(err)
	}
	return d, dir
}

func seed(t *testing.T, d *db.DB) {
	t.Helper()
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := d.SQL.Exec(`INSERT INTO admin_users (username, password_hash, created_at, updated_at, password_changed_at)
		VALUES ('admin','$2a$12$C6UzMDM.H6dfI/f/IKcEe.uN0vJ0m9L6e.7dQpPNrTPn4P4Vq5FyW',?,?,?)`, now, now, now); err != nil {
		t.Fatalf("insert admin: %v", err)
	}
	if _, err := d.SQL.Exec(`INSERT INTO sessions (id, admin_id, token_hash, created_at, expires_at, last_seen_at, ip, user_agent, revoked_at)
		VALUES ('sess1',1,'hash1',?,?,?,'127.0.0.1','test','')`, now, now, now); err != nil {
		t.Fatalf("insert session: %v", err)
	}
	if _, err := d.SQL.Exec(`INSERT INTO login_attempts (ip, username, success, attempted_at) VALUES ('127.0.0.1','admin',0,?)`, now); err != nil {
		t.Fatalf("insert login attempt: %v", err)
	}
	if _, err := d.SQL.Exec(`INSERT INTO bookmarks (name, lan_url, wan_url, description, icon_type, icon_value, enabled, visibility, open_mode, docker_container, sort_order, created_at, updated_at, folder_path)
		VALUES ('nas','http://nas.local','https://nas.example','备份测试', 'emoji','',1,'public','newtab','',0,?,?, '')`, now, now); err != nil {
		t.Fatalf("insert bookmark: %v", err)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(d.Path), "icons", "1-test.png"), []byte("fake-png"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func newTestManager(t *testing.T, d *db.DB, dir string) *Manager {
	t.Helper()
	m, err := NewManager(context.Background(), dir, dir, d, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatalf("new manager: %v", err)
	}
	if err := m.WaitForStartupRecovery(context.Background()); err != nil {
		t.Fatalf("startup recovery: %v", err)
	}
	return m
}

func waitRun(t *testing.T, m *Manager, id string) Run {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		run, err := m.Store.GetRun(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		if run.Status != StatusRunning {
			// 终态记录先写入，执行器随后才释放备份/恢复写锁；等待锁释放，
			// 避免同一测试紧接着的预览或备份被误判为并发操作。
			for i := 0; i < 200; i++ {
				if m.restoreMu.TryLock() {
					m.restoreMu.Unlock()
					return *run
				}
				time.Sleep(5 * time.Millisecond)
			}
			t.Fatalf("backup %s finished but write lock was not released", id)
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("backup %s did not finish", id)
	return Run{}
}

func extractDB(t *testing.T, archive string, dst string) {
	t.Helper()
	f, err := os.Open(archive)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if h.Name != databaseName {
			continue
		}
		out, err := os.Create(dst)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.Copy(out, tr); err != nil {
			out.Close()
			t.Fatal(err)
		}
		if err := out.Close(); err != nil {
			t.Fatal(err)
		}
		return
	}
	t.Fatal("database entry not found")
}

func TestManualBackupIsConsistentAndExcludesSecrets(t *testing.T) {
	d, dir := testDB(t)
	seed(t, d)
	m := newTestManager(t, d, dir)
	run, err := m.Start(context.Background(), TriggerManual)
	if err != nil {
		t.Fatal(err)
	}
	done := waitRun(t, m, run.ID)
	if done.Status != StatusSuccess {
		t.Fatalf("status = %s, error = %s", done.Status, done.Error)
	}
	path := filepath.Join(dir, "backups", done.FileName)
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("archive: %v", err)
	}
	manifest, err := verifyBackupArchive(path, done.ID)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if manifest.Database.SHA256 == "" || manifest.SchemaVersion < 9 {
		t.Fatalf("manifest = %+v", manifest)
	}
	if len(manifest.Icons) != 1 {
		t.Fatalf("icons = %d", len(manifest.Icons))
	}
	checkDB := filepath.Join(t.TempDir(), "check.db")
	extractDB(t, path, checkDB)
	s, err := sql.Open("sqlite", "file:"+checkDB)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var sessions, attempts, bookmarks int
	if err := s.QueryRow(`SELECT COUNT(*) FROM sessions`).Scan(&sessions); err != nil {
		t.Fatal(err)
	}
	if err := s.QueryRow(`SELECT COUNT(*) FROM login_attempts`).Scan(&attempts); err != nil {
		t.Fatal(err)
	}
	if err := s.QueryRow(`SELECT COUNT(*) FROM bookmarks`).Scan(&bookmarks); err != nil {
		t.Fatal(err)
	}
	if sessions != 0 || attempts != 0 || bookmarks != 1 {
		t.Fatalf("snapshot sessions=%d attempts=%d bookmarks=%d", sessions, attempts, bookmarks)
	}
	if err := s.QueryRow(`PRAGMA integrity_check`).Scan(new(string)); err != nil {
		t.Fatal(err)
	}
}

func waitManagerIdle(t *testing.T, m *Manager) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if !m.isRunning() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("backup manager did not become idle")
}

func TestRetentionKeepsOnlySuccessfulVersions(t *testing.T) {
	d, dir := testDB(t)
	seed(t, d)
	m := newTestManager(t, d, dir)
	if _, err := m.SaveSettings(context.Background(), SettingsInput{
		BackupDir: filepath.Join(dir, "backups"), Retention: 2, ScheduleMode: ModeManual,
		ScheduleTime: "03:00", ScheduleWeekday: 7, IntervalMinutes: 60,
	}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		run, err := m.Start(context.Background(), TriggerManual)
		if err != nil {
			t.Fatal(err)
		}
		if done := waitRun(t, m, run.ID); done.Status != StatusSuccess {
			t.Fatalf("backup %d failed: %s", i, done.Error)
		}
		waitManagerIdle(t, m)
	}
	deadline := time.Now().Add(5 * time.Second)
	var success int
	var err error
	for time.Now().Before(deadline) {
		success, _, err = m.Counts(context.Background())
		if err == nil && success == 2 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if success != 2 {
		t.Fatalf("success count = %d, want 2", success)
	}
	files, _ := filepath.Glob(filepath.Join(dir, "backups", "localhub-backup-*.tar.gz"))
	if len(files) != 2 {
		t.Fatalf("archive count = %d, want 2", len(files))
	}
}

func TestFailureDoesNotDestroyExistingBackup(t *testing.T) {
	d, dir := testDB(t)
	seed(t, d)
	m := newTestManager(t, d, dir)
	first, err := m.Start(context.Background(), TriggerManual)
	if err != nil {
		t.Fatal(err)
	}
	if done := waitRun(t, m, first.ID); done.Status != StatusSuccess {
		t.Fatal(done.Error)
	}
	waitManagerIdle(t, m)
	backupDir := filepath.Join(dir, "backups")
	if err := os.Chmod(backupDir, 0o500); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chmod(backupDir, 0o750) }()
	// 目录不可写时，下一次执行会在目录检查处失败，不能影响已有记录。
	failed, err := m.Start(context.Background(), TriggerManual)
	if err != nil {
		t.Fatal(err)
	}
	done := waitRun(t, m, failed.ID)
	if done.Status != StatusFailed {
		t.Fatalf("status = %s, want failed", done.Status)
	}
	success, _, err := m.Counts(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if success != 1 {
		t.Fatalf("existing success lost: %d", success)
	}
	if err := d.Ping(context.Background()); err != nil {
		t.Fatalf("main db affected: %v", err)
	}
}

func TestDirectoryMustStayUnderAllowedRoot(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if _, err := ensureBackupDir(root, outside); err == nil {
		t.Fatal("outside directory accepted")
	}
	if _, err := ensureBackupDir(root, filepath.Join(root, "nested", "backup")); err != nil {
		t.Fatal(err)
	}
}

func TestScheduleDailyWeeklyIntervalInShanghai(t *testing.T) {
	loc := Loc()
	settings := Settings{ScheduleMode: ModeDaily, ScheduleTime: "03:00"}
	now := time.Date(2026, 11, 28, 2, 0, 0, 0, loc)
	if due(settings, now) {
		t.Fatal("daily 03:00 should not be due at 02:00")
	}
	if got := NextRun(settings, now); got.Hour() != 3 || got.Minute() != 0 || got.Day() != 28 {
		t.Fatalf("next daily = %v", got)
	}
	if !due(settings, time.Date(2026, 11, 28, 3, 1, 0, 0, loc)) {
		t.Fatal("daily 03:00 should be due at 03:01")
	}
	settings.LastAutoAt = time.Date(2026, 11, 28, 3, 0, 0, 0, loc).UTC().Format(time.RFC3339)
	if due(settings, time.Date(2026, 11, 28, 4, 0, 0, 0, loc)) {
		t.Fatal("same slot should not run twice")
	}
	week := Settings{ScheduleMode: ModeWeekly, ScheduleTime: "03:00", ScheduleWeekday: 1}
	if !due(week, time.Date(2026, 12, 7, 3, 1, 0, 0, loc)) {
		t.Fatal("weekly Monday 03:00 should be due")
	}
	interval := Settings{ScheduleMode: ModeInterval, IntervalMinutes: 30, LastAutoAt: time.Now().Add(-31 * time.Minute).UTC().Format(time.RFC3339)}
	if !due(interval, time.Now()) {
		t.Fatal("interval should be due")
	}
}
