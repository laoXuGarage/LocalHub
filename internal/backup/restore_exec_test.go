package backup

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/laoXuHome/LocalHub/internal/db"
)

func seedRestoreLayouts(t *testing.T, d *db.DB) {
	t.Helper()
	now := time.Now().UTC().Format(time.RFC3339)
	for _, device := range []string{"desktop", "mobile"} {
		if _, err := d.SQL.Exec(`INSERT INTO bookmark_layouts (device, bookmark_id, position, size, updated_at)
			VALUES (?,1,0,?,?)`, device, map[string]string{"desktop": "large", "mobile": "medium"}[device], now); err != nil {
			t.Fatalf("insert layout: %v", err)
		}
	}
}

func mutateRestoreData(t *testing.T, d *db.DB, dir string) {
	t.Helper()
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := d.SQL.Exec(`UPDATE bookmarks SET name='current-bookmark', lan_url='http://current.local', updated_at=? WHERE id=1`, now); err != nil {
		t.Fatal(err)
	}
	if _, err := d.SQL.Exec(`INSERT INTO bookmarks
		(name,lan_url,wan_url,description,icon_type,icon_value,enabled,visibility,open_mode,docker_container,sort_order,created_at,updated_at,folder_path)
		VALUES ('extra-bookmark','http://extra.local','', '', 'emoji','',1,'public','newtab','',9,?,?, '')`, now, now); err != nil {
		t.Fatal(err)
	}
	if _, err := d.SQL.Exec(`UPDATE bookmark_layouts SET position=3,size='small',updated_at=? WHERE device='desktop' AND bookmark_id=1`, now); err != nil {
		t.Fatal(err)
	}
	if _, err := d.SQL.Exec(`UPDATE network_targets SET address='changed.local',updated_at=? WHERE target_key='router'`, now); err != nil {
		t.Fatal(err)
	}
	if _, err := d.SQL.Exec(`UPDATE network_targets SET address='bypass.local',enabled=1,updated_at=? WHERE target_key='bypass_router'`, now); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "icons", "1-test.png"), []byte("changed-png"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "icons", "2-test.png"), []byte("extra-png"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func makeRestoreBackup(t *testing.T, m *Manager) Run {
	t.Helper()
	run, err := m.Start(context.Background(), TriggerManual)
	if err != nil {
		t.Fatal(err)
	}
	done := waitRun(t, m, run.ID)
	if done.Status != StatusSuccess {
		t.Fatalf("backup failed: %s", done.Error)
	}
	waitManagerIdle(t, m)
	return done
}

func prepareRestore(t *testing.T, m *Manager, runID string, scope RestoreScope) (RestorePreview, RestoreTask) {
	t.Helper()
	p, err := m.PreviewRestore(context.Background(), runID, scope)
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	if p.State != RestoreReady {
		t.Fatalf("preview state=%s message=%s", p.State, p.Message)
	}
	task, err := m.StartRestore(context.Background(), runID, RestoreStartInput{
		Scope: scope, Confirm: true, ExpectedSHA256: p.SHA256,
	})
	if err != nil {
		t.Fatalf("start restore: %v", err)
	}
	return p, task
}

func waitRestore(t *testing.T, m *Manager, id string) RestoreTask {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		task, err := m.Store.GetRestoreTask(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		if task.State.Terminal() {
			return *task
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("restore %s did not finish", id)
	return RestoreTask{}
}

func scalarString(t *testing.T, d *db.DB, q string, args ...any) string {
	t.Helper()
	var out string
	if err := d.SQL.QueryRow(q, args...).Scan(&out); err != nil {
		t.Fatalf("query %s: %v", q, err)
	}
	return out
}

func scalarInt(t *testing.T, d *db.DB, q string, args ...any) int {
	t.Helper()
	var out int
	if err := d.SQL.QueryRow(q, args...).Scan(&out); err != nil {
		t.Fatalf("query %s: %v", q, err)
	}
	return out
}

func hashFileBytes(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func TestRestoreAllSuccessSnapshotAndCredentialIsolation(t *testing.T) {
	d, dir := testDB(t)
	seed(t, d)
	seedRestoreLayouts(t, d)
	m := newTestManager(t, d, dir)
	run := makeRestoreBackup(t, m)
	archive := filepath.Join(dir, "backups", run.FileName)
	archiveSHA := hashFileBytes(t, archive)
	oldBookmark := scalarString(t, d, `SELECT name FROM bookmarks WHERE id=1`)
	oldRouter := scalarString(t, d, `SELECT address FROM network_targets WHERE target_key='router'`)
	adminHash := scalarString(t, d, `SELECT password_hash FROM admin_users WHERE id=1`)
	sessionHash := scalarString(t, d, `SELECT token_hash FROM sessions WHERE id='sess1'`)
	mutateRestoreData(t, d, dir)

	p, task := prepareRestore(t, m, run.ID, RestoreScopeAll)
	if !containsAll(p.Selected, []string{"database", "bookmarks", "layouts", "icons", "config"}) {
		t.Fatalf("selected=%v", p.Selected)
	}
	done := waitRestore(t, m, task.ID)
	if done.State != RestoreTaskSucceeded {
		t.Fatalf("state=%s error=%s rollback=%s", done.State, done.Error, done.RollbackStatus)
	}
	if done.Snapshot == nil || done.Snapshot.State != "ready" {
		t.Fatalf("snapshot=%+v", done.Snapshot)
	}
	if got := scalarString(t, d, `SELECT name FROM bookmarks WHERE id=1`); got != oldBookmark {
		t.Fatalf("bookmark=%s want=%s", got, oldBookmark)
	}
	if scalarInt(t, d, `SELECT COUNT(*) FROM bookmarks`) != 1 {
		t.Fatalf("extra bookmark not removed")
	}
	if got := scalarString(t, d, `SELECT address FROM network_targets WHERE target_key='router'`); got != oldRouter {
		t.Fatalf("router=%s want=%s", got, oldRouter)
	}
	if scalarString(t, d, `SELECT password_hash FROM admin_users WHERE id=1`) != adminHash {
		t.Fatalf("admin credential changed")
	}
	if scalarString(t, d, `SELECT token_hash FROM sessions WHERE id='sess1'`) != sessionHash {
		t.Fatalf("session changed")
	}
	if hashFileBytes(t, archive) != archiveSHA {
		t.Fatalf("original backup changed")
	}
	snapshotDB := filepath.Join(dir, "restore-snapshots", task.ID, "localhub.db")
	s, err := sql.Open("sqlite", "file:"+snapshotDB+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if n := queryCount(t, s, `SELECT COUNT(*) FROM sessions`); n != 0 {
		t.Fatalf("snapshot sessions=%d", n)
	}
	if n := queryCount(t, s, `SELECT COUNT(*) FROM login_attempts`); n != 0 {
		t.Fatalf("snapshot login_attempts=%d", n)
	}
	if b, _ := os.ReadFile(snapshotDB); bytes.Contains(b, []byte("Adm1nPassw0rd")) {
		t.Fatalf("snapshot contains plaintext admin password")
	}
}

func containsAll(items, want []string) bool {
	have := map[string]bool{}
	for _, item := range items {
		have[item] = true
	}
	for _, item := range want {
		if !have[item] {
			return false
		}
	}
	return true
}

func queryCount(t *testing.T, d *sql.DB, q string) int {
	t.Helper()
	var n int
	if err := d.QueryRow(q).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestSelectiveBookmarksLayoutsPreservesConfigAndIcons(t *testing.T) {
	d, dir := testDB(t)
	seed(t, d)
	seedRestoreLayouts(t, d)
	m := newTestManager(t, d, dir)
	run := makeRestoreBackup(t, m)
	mutateRestoreData(t, d, dir)
	oldName := "nas"
	currentRouter := scalarString(t, d, `SELECT address FROM network_targets WHERE target_key='router'`)
	extraIcon := hashFileBytes(t, filepath.Join(dir, "icons", "2-test.png"))

	_, task := prepareRestore(t, m, run.ID, RestoreScopeBookmarksLayouts)
	done := waitRestore(t, m, task.ID)
	if done.State != RestoreTaskSucceeded {
		t.Fatalf("state=%s error=%s rollback=%s", done.State, done.Error, done.RollbackStatus)
	}
	if got := scalarString(t, d, `SELECT name FROM bookmarks WHERE id=1`); got != oldName {
		t.Fatalf("bookmark=%s want=%s", got, oldName)
	}
	if scalarInt(t, d, `SELECT COUNT(*) FROM bookmarks`) != 1 {
		t.Fatalf("extra bookmark")
	}
	if got := scalarString(t, d, `SELECT address FROM network_targets WHERE target_key='router'`); got != currentRouter {
		t.Fatalf("unselected config changed: %s", got)
	}
	if got := hashFileBytes(t, filepath.Join(dir, "icons", "2-test.png")); got != extraIcon {
		t.Fatalf("unselected icon changed")
	}
	if scalarInt(t, d, `SELECT COUNT(*) FROM bookmark_layouts WHERE device='desktop' AND position=3`) != 0 {
		t.Fatalf("layout not restored")
	}
}

func TestSelectiveIconsAndConfigPreserveBusinessData(t *testing.T) {
	d, dir := testDB(t)
	seed(t, d)
	seedRestoreLayouts(t, d)
	m := newTestManager(t, d, dir)
	run := makeRestoreBackup(t, m)
	oldRouter := scalarString(t, d, `SELECT address FROM network_targets WHERE target_key='router'`)
	mutateRestoreData(t, d, dir)
	currentBookmark := scalarString(t, d, `SELECT name FROM bookmarks WHERE id=1`)

	// 图标独立恢复：书签和布局都不应被替换。
	_, iconTask := prepareRestore(t, m, run.ID, RestoreScopeIcons)
	iconDone := waitRestore(t, m, iconTask.ID)
	if iconDone.State != RestoreTaskSucceeded {
		t.Fatalf("icons state=%s error=%s", iconDone.State, iconDone.Error)
	}
	if scalarString(t, d, `SELECT name FROM bookmarks WHERE id=1`) != currentBookmark {
		t.Fatalf("icons scope changed bookmarks")
	}
	if _, err := os.Stat(filepath.Join(dir, "icons", "2-test.png")); !os.IsNotExist(err) {
		t.Fatalf("icons scope did not replace icon directory")
	}
	iconAfterIcons := hashFileBytes(t, filepath.Join(dir, "icons", "1-test.png"))
	if iconAfterIcons != hashBytes([]byte("fake-png")) {
		t.Fatalf("icon content not restored: %s", iconAfterIcons)
	}

	// 必要配置独立恢复：只改 network_targets，bookmarks/layouts/icons 不动。
	_, configTask := prepareRestore(t, m, run.ID, RestoreScopeConfig)
	configDone := waitRestore(t, m, configTask.ID)
	if configDone.State != RestoreTaskSucceeded {
		t.Fatalf("config state=%s error=%s", configDone.State, configDone.Error)
	}
	if got := scalarString(t, d, `SELECT address FROM network_targets WHERE target_key='router'`); got != oldRouter {
		t.Fatalf("config not restored: %s", got)
	}
	if scalarString(t, d, `SELECT name FROM bookmarks WHERE id=1`) != currentBookmark {
		t.Fatalf("config scope changed bookmarks")
	}
	if scalarInt(t, d, `SELECT COUNT(*) FROM bookmark_layouts WHERE device='desktop' AND position=3`) != 1 {
		t.Fatalf("config scope changed layouts")
	}
	if _, err := os.Stat(filepath.Join(dir, "icons", "2-test.png")); !os.IsNotExist(err) {
		t.Fatalf("config scope changed icon directory")
	}
	if got := hashFileBytes(t, filepath.Join(dir, "icons", "1-test.png")); got != iconAfterIcons {
		t.Fatalf("config scope changed icon content")
	}
}

func TestRestoreSnapshotFailurePreventsWrites(t *testing.T) {
	d, dir := testDB(t)
	seed(t, d)
	seedRestoreLayouts(t, d)
	m := newTestManager(t, d, dir)
	run := makeRestoreBackup(t, m)
	mutateRestoreData(t, d, dir)
	beforeName := scalarString(t, d, `SELECT name FROM bookmarks WHERE id=1`)
	m.restoreFault = func(stage string) error {
		if stage == "snapshot" {
			return errors.New("injected snapshot failure")
		}
		return nil
	}
	_, task := prepareRestore(t, m, run.ID, RestoreScopeAll)
	done := waitRestore(t, m, task.ID)
	if done.State != RestoreTaskFailed || done.RollbackStatus != RollbackNoop {
		t.Fatalf("state=%s rollback=%s", done.State, done.RollbackStatus)
	}
	if scalarString(t, d, `SELECT name FROM bookmarks WHERE id=1`) != beforeName {
		t.Fatalf("snapshot failure changed data")
	}
	if done.Snapshot == nil || done.Snapshot.State != "failed" {
		t.Fatalf("snapshot state=%+v", done.Snapshot)
	}
}

func TestRestoreSecondRequestAndBackupAreRejectedWhileRunning(t *testing.T) {
	d, dir := testDB(t)
	seed(t, d)
	seedRestoreLayouts(t, d)
	m := newTestManager(t, d, dir)
	run := makeRestoreBackup(t, m)
	mutateRestoreData(t, d, dir)
	p, _ := m.PreviewRestore(context.Background(), run.ID, RestoreScopeAll)
	reached := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	m.restoreFault = func(stage string) error {
		if stage == "before_restore" {
			once.Do(func() { close(reached) })
			<-release
		}
		return nil
	}
	task, err := m.StartRestore(context.Background(), run.ID, RestoreStartInput{
		Scope: RestoreScopeAll, Confirm: true, ExpectedSHA256: p.SHA256,
	})
	if err != nil {
		t.Fatal(err)
	}
	<-reached
	if _, err := m.StartRestore(context.Background(), run.ID, RestoreStartInput{
		Scope: RestoreScopeAll, Confirm: true, ExpectedSHA256: p.SHA256,
	}); !errors.Is(err, ErrRestoreConflict) {
		t.Fatalf("second restore err=%v", err)
	}
	if _, err := m.Start(context.Background(), TriggerManual); !errors.Is(err, ErrBusy) {
		t.Fatalf("backup during restore err=%v", err)
	}
	close(release)
	done := waitRestore(t, m, task.ID)
	if done.State != RestoreTaskSucceeded {
		t.Fatalf("state=%s error=%s", done.State, done.Error)
	}
}

func TestRestoreDatabaseAndIconFailuresRollBack(t *testing.T) {
	cases := []struct{ name, stage string }{
		{"database", "db_transaction"},
		{"icons", "icons_write"},
		{"verify", "verify"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d, dir := testDB(t)
			seed(t, d)
			seedRestoreLayouts(t, d)
			m := newTestManager(t, d, dir)
			run := makeRestoreBackup(t, m)
			mutateRestoreData(t, d, dir)
			beforeName := scalarString(t, d, `SELECT name FROM bookmarks WHERE id=1`)
			beforeRouter := scalarString(t, d, `SELECT address FROM network_targets WHERE target_key='router'`)
			beforeIcon := hashFileBytes(t, filepath.Join(dir, "icons", "1-test.png"))
			m.restoreFault = func(stage string) error {
				if stage == tc.stage {
					return errors.New("injected " + tc.stage)
				}
				return nil
			}
			_, task := prepareRestore(t, m, run.ID, RestoreScopeAll)
			done := waitRestore(t, m, task.ID)
			if done.State != RestoreTaskFailed || done.RollbackStatus != RollbackOK {
				t.Fatalf("state=%s rollback=%s err=%s", done.State, done.RollbackStatus, done.Error)
			}
			if scalarString(t, d, `SELECT name FROM bookmarks WHERE id=1`) != beforeName {
				t.Fatalf("bookmark not rolled back")
			}
			if scalarString(t, d, `SELECT address FROM network_targets WHERE target_key='router'`) != beforeRouter {
				t.Fatalf("config not rolled back")
			}
			if hashFileBytes(t, filepath.Join(dir, "icons", "1-test.png")) != beforeIcon {
				t.Fatalf("icon not rolled back")
			}
			if done.Snapshot == nil || done.Snapshot.State != "ready" {
				t.Fatalf("snapshot missing after rollback")
			}
		})
	}
}

// TestRestoreRealDatabaseConstraintFailureRollsBack 使用真实 SQLite 触发器制造写入失败，
// 不使用测试故障注入返回值；验证失败后按快照回滚真实业务数据。
func TestRestoreRealDatabaseConstraintFailureRollsBack(t *testing.T) {
	d, dir := testDB(t)
	seed(t, d)
	seedRestoreLayouts(t, d)
	m := newTestManager(t, d, dir)
	run := makeRestoreBackup(t, m)
	mutateRestoreData(t, d, dir)
	beforeName := scalarString(t, d, `SELECT name FROM bookmarks WHERE id=1`)
	beforeCount := scalarInt(t, d, `SELECT COUNT(*) FROM bookmarks`)
	beforeRouter := scalarString(t, d, `SELECT address FROM network_targets WHERE target_key='router'`)
	beforeIcon := hashFileBytes(t, filepath.Join(dir, "icons", "1-test.png"))
	// 备份中的书签名为 nas；恢复写入该行时触发器会真实 abort。
	if _, err := d.SQL.Exec(`CREATE TRIGGER p632_real_write_failure
		BEFORE INSERT ON bookmarks WHEN NEW.name='nas'
		BEGIN SELECT RAISE(ABORT,'real restore write failure'); END`); err != nil {
		t.Fatal(err)
	}
	_, task := prepareRestore(t, m, run.ID, RestoreScopeAll)
	done := waitRestore(t, m, task.ID)
	if done.State != RestoreTaskFailed || done.RollbackStatus != RollbackOK {
		t.Fatalf("state=%s rollback=%s err=%s", done.State, done.RollbackStatus, done.Error)
	}
	if !strings.Contains(done.Error, "real restore write failure") {
		t.Fatalf("error did not come from SQLite trigger: %s", done.Error)
	}
	if got := scalarString(t, d, `SELECT name FROM bookmarks WHERE id=1`); got != beforeName {
		t.Fatalf("bookmark not rolled back: %s", got)
	}
	if got := scalarInt(t, d, `SELECT COUNT(*) FROM bookmarks`); got != beforeCount {
		t.Fatalf("bookmark count not rolled back: %d", got)
	}
	if got := scalarString(t, d, `SELECT address FROM network_targets WHERE target_key='router'`); got != beforeRouter {
		t.Fatalf("config not rolled back: %s", got)
	}
	if got := hashFileBytes(t, filepath.Join(dir, "icons", "1-test.png")); got != beforeIcon {
		t.Fatalf("icon not rolled back")
	}
	if done.Snapshot == nil || done.Snapshot.State != "ready" {
		t.Fatalf("snapshot missing after rollback")
	}
	if _, err := d.SQL.Exec(`DROP TRIGGER IF EXISTS p632_real_write_failure`); err != nil {
		t.Fatal(err)
	}
}

func TestRestoreRollbackFailureKeepsSnapshotAndWork(t *testing.T) {
	d, dir := testDB(t)
	seed(t, d)
	seedRestoreLayouts(t, d)
	m := newTestManager(t, d, dir)
	run := makeRestoreBackup(t, m)
	mutateRestoreData(t, d, dir)
	m.restoreFault = func(stage string) error {
		if stage == "verify" || stage == "rollback" {
			return errors.New("injected " + stage + " failure")
		}
		return nil
	}
	_, task := prepareRestore(t, m, run.ID, RestoreScopeAll)
	done := waitRestore(t, m, task.ID)
	if done.State != RestoreTaskRollbackFail || done.RollbackStatus != RollbackFailed {
		t.Fatalf("state=%s rollback=%s", done.State, done.RollbackStatus)
	}
	if done.Snapshot == nil || done.Snapshot.State != "ready" {
		t.Fatalf("snapshot not retained")
	}
	if _, err := os.Stat(filepath.Join(dir, "restore-snapshots", task.ID)); err != nil {
		t.Fatalf("snapshot dir missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "restore-work", task.ID)); err != nil {
		t.Fatalf("rescue work dir missing: %v", err)
	}
}

func TestRestoreSnapshotSurvivesBackupRetention(t *testing.T) {
	d, dir := testDB(t)
	seed(t, d)
	seedRestoreLayouts(t, d)
	m := newTestManager(t, d, dir)
	run := makeRestoreBackup(t, m)
	mutateRestoreData(t, d, dir)
	_, task := prepareRestore(t, m, run.ID, RestoreScopeConfig)
	done := waitRestore(t, m, task.ID)
	if done.State != RestoreTaskSucceeded {
		t.Fatalf("state=%s", done.State)
	}
	snapshotDir := filepath.Join(dir, "restore-snapshots", task.ID)
	if _, err := os.Stat(filepath.Join(snapshotDir, "manifest.json")); err != nil {
		t.Fatalf("snapshot missing after restore: %v", err)
	}
	st, err := m.Settings(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.SaveSettings(context.Background(), SettingsInput{
		BackupDir:       st.BackupDir,
		Retention:       1,
		ScheduleMode:    st.ScheduleMode,
		ScheduleTime:    st.ScheduleTime,
		ScheduleWeekday: st.ScheduleWeekday,
		IntervalMinutes: st.IntervalMinutes,
	}); err != nil {
		t.Fatal(err)
	}
	makeRestoreBackup(t, m)
	makeRestoreBackup(t, m)
	if err := m.cleanupRetention(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(snapshotDir, "localhub.db")); err != nil {
		t.Fatalf("backup retention removed restore snapshot: %v", err)
	}
}

func TestRestoreTaskSurvivesManagerRestart(t *testing.T) {
	d, dir := testDB(t)
	seed(t, d)
	seedRestoreLayouts(t, d)
	m := newTestManager(t, d, dir)
	run := makeRestoreBackup(t, m)
	mutateRestoreData(t, d, dir)
	_, task := prepareRestore(t, m, run.ID, RestoreScopeConfig)
	done := waitRestore(t, m, task.ID)
	if done.State != RestoreTaskSucceeded {
		t.Fatalf("state=%s", done.State)
	}
	path := d.Path
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	d2, err := db.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d2.Close() })
	if err := d2.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	m2 := newTestManager(t, d2, dir)
	got, err := m2.Store.GetRestoreTask(context.Background(), task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.State != RestoreTaskSucceeded || got.Scope != RestoreScopeConfig || got.Snapshot == nil {
		t.Fatalf("persisted task=%+v", got)
	}
}

func TestRestoreRejectsMissingConfirmationAndNoContent(t *testing.T) {
	d, dir := testDB(t)
	seed(t, d)
	m := newTestManager(t, d, dir)
	run := makeRestoreBackup(t, m)
	p, err := m.PreviewRestore(context.Background(), run.ID, RestoreScopeAll)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.StartRestore(context.Background(), run.ID, RestoreStartInput{
		Scope: RestoreScopeAll, Confirm: false, ExpectedSHA256: p.SHA256,
	}); !errors.Is(err, ErrRestoreConfirmation) {
		t.Fatalf("missing confirm err=%v", err)
	}
	if _, err := m.StartRestore(context.Background(), run.ID, RestoreStartInput{
		Scope: RestoreScopeAll, Confirm: true, ExpectedSHA256: strings.Repeat("0", 64),
	}); !errors.Is(err, ErrRestoreConfirmation) {
		t.Fatalf("bad sha err=%v", err)
	}
}
