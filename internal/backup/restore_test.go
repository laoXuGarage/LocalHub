package backup

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	sqldb "database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func readyPreviewFixture(t *testing.T) (*Manager, Run, archiveManifest, string) {
	t.Helper()
	d, dir := testDB(t)
	seed(t, d)
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := d.SQL.Exec(`INSERT INTO bookmark_layouts (device, bookmark_id, position, size, updated_at)
		VALUES ('desktop',1,0,'large',?),('mobile',1,0,'small',?)`, now, now); err != nil {
		t.Fatalf("insert layout: %v", err)
	}
	m := newTestManager(t, d, dir)
	run, err := m.Start(context.Background(), TriggerManual)
	if err != nil {
		t.Fatal(err)
	}
	done := waitRun(t, m, run.ID)
	if done.Status != StatusSuccess {
		t.Fatalf("backup failed: %s", done.Error)
	}
	path := filepath.Join(dir, "backups", done.FileName)
	manifest, err := readManifestForCheck(path)
	if err != nil {
		t.Fatal(err)
	}
	return m, done, manifest, path
}

func TestRestorePreviewReadyAndContentScopes(t *testing.T) {
	m, run, manifest, _ := readyPreviewFixture(t)
	all, err := m.PreviewRestore(context.Background(), run.ID, RestoreScopeAll)
	if err != nil {
		t.Fatalf("preview all: %v", err)
	}
	if all.State != RestoreReady || !all.SHA256OK || !all.ArchiveOK || !all.DatabaseOK {
		t.Fatalf("preview = %+v", all)
	}
	if all.BookmarkCount != 1 || all.IconCount != 1 || all.Layouts.Desktop != 1 || all.Layouts.Mobile != 1 {
		t.Fatalf("counts = bookmarks %d icons %d layouts %+v", all.BookmarkCount, all.IconCount, all.Layouts)
	}
	if all.SchemaVersion != manifest.SchemaVersion || all.CurrentSchemaVersion != m.Store.DB.Version {
		t.Fatalf("schema = %d/%d", all.SchemaVersion, all.CurrentSchemaVersion)
	}
	if !reflect.DeepEqual(all.Requested, []string{"database", "bookmarks", "layouts", "icons", "config"}) {
		t.Fatalf("all requested = %v", all.Requested)
	}
	if !reflect.DeepEqual(all.Selected, []string{"database", "bookmarks", "layouts", "icons", "config"}) {
		t.Fatalf("all selected = %v", all.Selected)
	}
	if len(all.Content) != 5 || len(all.Excluded) != 5 || len(all.Checks) < 6 {
		t.Fatalf("content=%d excluded=%d checks=%d", len(all.Content), len(all.Excluded), len(all.Checks))
	}

	cases := []struct {
		scope         RestoreScope
		wantRequested []string
		wantSelected  []string
	}{
		{RestoreScopeBookmarksLayouts, []string{"bookmarks", "layouts"}, []string{"database", "bookmarks", "layouts"}},
		{RestoreScopeIcons, []string{"icons"}, []string{"icons"}},
		{RestoreScopeConfig, []string{"config"}, []string{"database", "config"}},
	}
	for _, tc := range cases {
		p, err := m.PreviewRestore(context.Background(), run.ID, tc.scope)
		if err != nil {
			t.Fatalf("scope %s: %v", tc.scope, err)
		}
		if p.State != RestoreReady || !reflect.DeepEqual(p.Requested, tc.wantRequested) || !reflect.DeepEqual(p.Selected, tc.wantSelected) {
			t.Fatalf("scope %s requested = %v selected = %v state = %s", tc.scope, p.Requested, p.Selected, p.State)
		}
	}
}

func TestRestorePreviewZeroContentAvailabilityAndScopes(t *testing.T) {
	d, dir := testDB(t)
	if _, err := d.SQL.Exec(`DELETE FROM network_targets`); err != nil {
		t.Fatal(err)
	}
	m := newTestManager(t, d, dir)
	run, err := m.Start(context.Background(), TriggerManual)
	if err != nil {
		t.Fatal(err)
	}
	done := waitRun(t, m, run.ID)
	if done.Status != StatusSuccess {
		t.Fatalf("backup failed: %s", done.Error)
	}
	all, err := m.PreviewRestore(context.Background(), done.ID, RestoreScopeAll)
	if err != nil || all.State != RestoreReady {
		t.Fatalf("zero content preview = %s %v", all.State, err)
	}
	if all.BookmarkCount != 0 || all.IconCount != 0 || all.Layouts.Total != 0 {
		t.Fatalf("counts = bookmarks %d icons %d layouts %+v", all.BookmarkCount, all.IconCount, all.Layouts)
	}
	for _, item := range all.Content {
		if item.Key == "database" {
			if !item.Available || item.Count != 1 {
				t.Fatalf("database = %+v", item)
			}
			continue
		}
		if item.Available || item.Count != 0 {
			t.Fatalf("empty content %s = %+v", item.Key, item)
		}
	}
	if !reflect.DeepEqual(all.Requested, []string{"database"}) || !reflect.DeepEqual(all.Selected, []string{"database"}) {
		t.Fatalf("all requested=%v selected=%v", all.Requested, all.Selected)
	}
	for _, scope := range []RestoreScope{RestoreScopeBookmarksLayouts, RestoreScopeIcons, RestoreScopeConfig} {
		p, err := m.PreviewRestore(context.Background(), done.ID, scope)
		if err != nil || p.State != RestoreReady {
			t.Fatalf("scope %s = %s %v", scope, p.State, err)
		}
		if len(p.Requested) != 0 || len(p.Selected) != 0 {
			t.Fatalf("empty scope %s requested=%v selected=%v", scope, p.Requested, p.Selected)
		}
	}
}

func TestRestoreContentScopeDependencies(t *testing.T) {
	content := buildRestoreContent(snapshotStats{Bookmarks: 1}, 0)
	requested, selected := selectRestoreContent(content, RestoreScopeBookmarksLayouts)
	if !reflect.DeepEqual(requested, []string{"bookmarks"}) || !reflect.DeepEqual(selected, []string{"database", "bookmarks"}) {
		t.Fatalf("bookmarks only requested=%v selected=%v", requested, selected)
	}

	content = buildRestoreContent(snapshotStats{Config: 2}, 0)
	requested, selected = selectRestoreContent(content, RestoreScopeConfig)
	if !reflect.DeepEqual(requested, []string{"config"}) || !reflect.DeepEqual(selected, []string{"database", "config"}) {
		t.Fatalf("config only requested=%v selected=%v", requested, selected)
	}

	content = buildRestoreContent(snapshotStats{}, 2)
	requested, selected = selectRestoreContent(content, RestoreScopeIcons)
	if !reflect.DeepEqual(requested, []string{"icons"}) || !reflect.DeepEqual(selected, []string{"icons"}) {
		t.Fatalf("icons only requested=%v selected=%v", requested, selected)
	}
}

func TestRestorePreviewRejectsSHAFileCorruptionAndMissing(t *testing.T) {
	m, run, _, archivePath := readyPreviewFixture(t)
	if _, err := m.Store.DB.SQL.Exec(`UPDATE backup_runs SET sha256 = 'bad' WHERE id = ?`, run.ID); err != nil {
		t.Fatal(err)
	}
	p, err := m.PreviewRestore(context.Background(), run.ID, RestoreScopeAll)
	if err != nil || p.State != RestoreCorrupted {
		t.Fatalf("sha mismatch = %s %v", p.State, err)
	}

	if _, err := m.Store.DB.SQL.Exec(`UPDATE backup_runs SET sha256 = ? WHERE id = ?`, run.SHA256, run.ID); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(archivePath); err != nil {
		t.Fatal(err)
	}
	p, err = m.PreviewRestore(context.Background(), run.ID, RestoreScopeAll)
	if err != nil || p.State != RestoreCorrupted {
		t.Fatalf("missing file = %s %v", p.State, err)
	}
}

func TestRestorePreviewRejectsTruncatedTar(t *testing.T) {
	m, run, _, archivePath := readyPreviewFixture(t)
	f, err := os.OpenFile(archivePath, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	st, _ := f.Stat()
	if err := f.Truncate(st.Size() - 80); err != nil {
		f.Close()
		t.Fatal(err)
	}
	f.Close()
	p, err := m.PreviewRestore(context.Background(), run.ID, RestoreScopeAll)
	if err != nil || p.State != RestoreCorrupted {
		t.Fatalf("truncated = %s %v", p.State, err)
	}
}

func TestRestorePreviewRejectsSQLiteIntegrityFailure(t *testing.T) {
	d, dir := testDB(t)
	seed(t, d)
	m := newTestManager(t, d, dir)
	id := "20261129T000000Z-restorefail"
	dbData := []byte("not-a-sqlite-database")
	manifest := testManifest(id, dbData, m.Store.DB.Version)
	path := filepath.Join(dir, "backups", backupFileName(id))
	writeTestArchive(t, path, manifest, []testTarEntry{{name: databaseName, data: dbData}})
	if _, err := d.SQL.Exec(`INSERT INTO backup_runs (id,status,trigger,started_at,finished_at,file_name,size_bytes,sha256,schema_version,created_at)
		VALUES (?,?,?,?,?,?,?,?,?,?)`, id, "success", "manual", ts(time.Now()), ts(time.Now()), backupFileName(id), fileSize(t, path), hashFileString(t, path), manifest.SchemaVersion, ts(time.Now())); err != nil {
		t.Fatal(err)
	}
	p, err := m.PreviewRestore(context.Background(), id, RestoreScopeAll)
	if err != nil || p.State != RestoreCorrupted || p.DatabaseOK {
		t.Fatalf("sqlite corrupted = %s %v db=%v", p.State, err, p.DatabaseOK)
	}
}

func TestRestorePreviewRejectsSchemaIncompatible(t *testing.T) {
	d, dir := testDB(t)
	seed(t, d)
	m := newTestManager(t, d, dir)
	_, _, _, archivePath := readyPreviewFixture(t)
	dbData := extractDatabaseBytes(t, archivePath)
	_ = d
	_ = dir
	id := "20261129T000001Z-incompatible"
	path := filepath.Join(dir, "backups", backupFileName(id))
	manifest := testManifest(id, dbData, m.Store.DB.Version+1)
	writeTestArchive(t, path, manifest, []testTarEntry{{name: databaseName, data: dbData}})
	if _, err := d.SQL.Exec(`INSERT INTO backup_runs (id,status,trigger,started_at,finished_at,file_name,size_bytes,sha256,schema_version,created_at)
		VALUES (?,?,?,?,?,?,?,?,?,?)`, id, "success", "manual", ts(time.Now()), ts(time.Now()), backupFileName(id), fileSize(t, path), hashFileString(t, path), manifest.SchemaVersion, ts(time.Now())); err != nil {
		t.Fatal(err)
	}
	p, err := m.PreviewRestore(context.Background(), id, RestoreScopeAll)
	if err != nil || p.State != RestoreIncompatible || p.Compatibility != CompatibilityIncompatible {
		t.Fatalf("incompatible = %+v %v", p, err)
	}
}

func TestRestorePreviewRejectsPathTraversalAndSymlink(t *testing.T) {
	d, dir := testDB(t)
	seed(t, d)
	m := newTestManager(t, d, dir)
	_, _, _, archivePath := readyPreviewFixture(t)
	dbData := extractDatabaseBytes(t, archivePath)

	for _, tc := range []struct {
		id   string
		kind string
	}{
		{"20261129T000002Z-traversal", "traversal"},
		{"20261129T000003Z-symlink", "symlink"},
	} {
		path := filepath.Join(dir, "backups", backupFileName(tc.id))
		manifest := testManifest(tc.id, dbData, m.Store.DB.Version)
		entries := []testTarEntry{{name: databaseName, data: dbData}}
		switch tc.kind {
		case "traversal":
			entries = append(entries, testTarEntry{name: "../escape.txt", data: []byte("escape")})
		case "symlink":
			entries = append(entries, testTarEntry{name: "icons/link.png", typeflag: tar.TypeSymlink, linkname: "/etc/passwd"})
		}
		writeTestArchive(t, path, manifest, entries)
		if _, err := d.SQL.Exec(`INSERT INTO backup_runs (id,status,trigger,started_at,finished_at,file_name,size_bytes,sha256,schema_version,created_at)
			VALUES (?,?,?,?,?,?,?,?,?,?)`, tc.id, "success", "manual", ts(time.Now()), ts(time.Now()), backupFileName(tc.id), fileSize(t, path), hashFileString(t, path), manifest.SchemaVersion, ts(time.Now())); err != nil {
			t.Fatal(err)
		}
		p, err := m.PreviewRestore(context.Background(), tc.id, RestoreScopeAll)
		if err != nil || p.State != RestoreCorrupted {
			t.Fatalf("%s = %s %v", tc.kind, p.State, err)
		}
	}
}

func TestRestorePreviewRejectsMissingRequiredIcon(t *testing.T) {
	d, dir := testDB(t)
	seed(t, d)
	m := newTestManager(t, d, dir)
	_, _, _, archivePath := readyPreviewFixture(t)
	dbData := extractDatabaseBytes(t, archivePath)
	id := "20261129T000004Z-missingicon"
	manifest := testManifest(id, dbData, m.Store.DB.Version)
	manifest.Icons = []archiveFile{{Path: "icons/missing.png", Size: 10, SHA256: hashBytes([]byte("0123456789"))}}
	path := filepath.Join(dir, "backups", backupFileName(id))
	writeTestArchive(t, path, manifest, []testTarEntry{{name: databaseName, data: dbData}})
	if _, err := d.SQL.Exec(`INSERT INTO backup_runs (id,status,trigger,started_at,finished_at,file_name,size_bytes,sha256,schema_version,created_at)
		VALUES (?,?,?,?,?,?,?,?,?,?)`, id, "success", "manual", ts(time.Now()), ts(time.Now()), backupFileName(id), fileSize(t, path), hashFileString(t, path), manifest.SchemaVersion, ts(time.Now())); err != nil {
		t.Fatal(err)
	}
	p, err := m.PreviewRestore(context.Background(), id, RestoreScopeAll)
	if err != nil || p.State != RestoreCorrupted {
		t.Fatalf("missing icon = %s %v", p.State, err)
	}
}

func TestRestorePreviewRunNotFoundAndFailed(t *testing.T) {
	m, _, _, _ := readyPreviewFixture(t)
	if _, err := m.PreviewRestore(context.Background(), "does-not-exist", RestoreScopeAll); !errors.Is(err, ErrRunNotFound) {
		t.Fatalf("not found err = %v", err)
	}
	failed := Run{ID: "20261129T000005Z-failed", Status: StatusRunning, Trigger: TriggerManual, StartedAt: ts(time.Now())}
	if err := m.Store.CreateRun(context.Background(), failed); err != nil {
		t.Fatal(err)
	}
	if err := m.Store.FinishFailed(context.Background(), failed.ID, "test failure", time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := m.PreviewRestore(context.Background(), failed.ID, RestoreScopeAll); !errors.Is(err, ErrRestoreNotRestorable) {
		t.Fatalf("failed err = %v", err)
	}
}

func TestRestorePreviewDoesNotChangeData(t *testing.T) {
	m, run, _, archivePath := readyPreviewFixture(t)
	ctx := context.Background()
	var bookmarks, layouts, config int
	if err := m.Store.DB.SQL.QueryRow(`SELECT COUNT(*) FROM bookmarks`).Scan(&bookmarks); err != nil {
		t.Fatal(err)
	}
	if err := m.Store.DB.SQL.QueryRow(`SELECT COUNT(*) FROM bookmark_layouts`).Scan(&layouts); err != nil {
		t.Fatal(err)
	}
	if err := m.Store.DB.SQL.QueryRow(`SELECT COUNT(*) FROM network_targets`).Scan(&config); err != nil {
		t.Fatal(err)
	}
	iconPath := filepath.Join(m.DataDir, "icons", "1-test.png")
	iconBefore := hashFileString(t, iconPath)
	if _, err := m.PreviewRestore(ctx, run.ID, RestoreScopeAll); err != nil {
		t.Fatal(err)
	}
	var bookmarksAfter, layoutsAfter, configAfter int
	if err := m.Store.DB.SQL.QueryRow(`SELECT COUNT(*) FROM bookmarks`).Scan(&bookmarksAfter); err != nil {
		t.Fatal(err)
	}
	if err := m.Store.DB.SQL.QueryRow(`SELECT COUNT(*) FROM bookmark_layouts`).Scan(&layoutsAfter); err != nil {
		t.Fatal(err)
	}
	if err := m.Store.DB.SQL.QueryRow(`SELECT COUNT(*) FROM network_targets`).Scan(&configAfter); err != nil {
		t.Fatal(err)
	}
	if bookmarks != bookmarksAfter || layouts != layoutsAfter || config != configAfter {
		t.Fatalf("preview changed counts: bookmarks %d/%d layouts %d/%d config %d/%d", bookmarks, bookmarksAfter, layouts, layoutsAfter, config, configAfter)
	}
	if iconBefore != hashFileString(t, iconPath) {
		t.Fatal("preview changed icon file")
	}
	if fileHash := hashFileString(t, archivePath); fileHash != run.SHA256 {
		t.Fatal("preview changed archive")
	}
}

func testManifest(id string, dbData []byte, schema int) archiveManifest {
	return archiveManifest{
		Format:        backupFormat,
		VersionID:     id,
		FileName:      backupFileName(id),
		CreatedAt:     time.Now().UTC().Format(time.RFC3339),
		Trigger:       TriggerManual,
		AppVersion:    "test",
		SchemaVersion: schema,
		Database:      archiveFile{Path: databaseName, Size: int64(len(dbData)), SHA256: hashBytes(dbData)},
		Icons:         []archiveFile{},
		TotalBytes:    int64(len(dbData)),
	}
}

type testTarEntry struct {
	name     string
	data     []byte
	typeflag byte
	linkname string
}

func writeTestArchive(t *testing.T, dst string, manifest archiveManifest, entries []testTarEntry) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(dst)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	gz := gzip.NewWriter(f)
	tr := tar.NewWriter(gz)
	mb, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := writeTarBytes(tr, manifestName, mb, 0o600, time.Now()); err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		tf := e.typeflag
		if tf == 0 {
			tf = tar.TypeReg
		}
		h := &tar.Header{Name: e.name, Mode: 0o600, Size: int64(len(e.data)), Typeflag: tf, Linkname: e.linkname, Format: tar.FormatPAX}
		if tf != tar.TypeReg {
			h.Size = 0
		}
		if err := tr.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if tf == tar.TypeReg {
			if _, err := tr.Write(e.data); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tr.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
}

func extractDatabaseBytes(t *testing.T, archivePath string) []byte {
	t.Helper()
	f, err := os.Open(archivePath)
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
		if err != nil {
			t.Fatalf("read archive: %v", err)
		}
		if h.Name != databaseName {
			continue
		}
		b, err := io.ReadAll(tr)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
}

func fileSize(t *testing.T, path string) int64 {
	t.Helper()
	st, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return st.Size()
}

func hashFileString(t *testing.T, path string) string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func TestRestorePreviewMarksOlderSchemaUpgradeable(t *testing.T) {
	d, dir := testDB(t)
	seed(t, d)
	m := newTestManager(t, d, dir)
	oldDB := filepath.Join(t.TempDir(), "schema9.db")
	s, err := sqldb.Open("sqlite", "file:"+oldDB)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, name TEXT NOT NULL, applied_at TEXT NOT NULL)`,
		`INSERT INTO schema_migrations VALUES (9,'0009_backup','2026-01-01T00:00:00Z')`,
		`CREATE TABLE bookmarks (id INTEGER PRIMARY KEY, icon_file TEXT NOT NULL DEFAULT '')`,
		`CREATE TABLE bookmark_layouts (device TEXT NOT NULL, bookmark_id INTEGER NOT NULL, position INTEGER NOT NULL, size TEXT NOT NULL, updated_at TEXT NOT NULL)`,
		`CREATE TABLE network_targets (target_key TEXT PRIMARY KEY, address TEXT NOT NULL, enabled INTEGER NOT NULL)`,
	} {
		if _, err := s.Exec(q); err != nil {
			s.Close()
			t.Fatal(err)
		}
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	dbData, err := os.ReadFile(oldDB)
	if err != nil {
		t.Fatal(err)
	}
	id := "20261129T000007Z-upgradeable"
	manifest := testManifest(id, dbData, 9)
	path := filepath.Join(dir, "backups", backupFileName(id))
	writeTestArchive(t, path, manifest, []testTarEntry{{name: databaseName, data: dbData}})
	if _, err := d.SQL.Exec(`INSERT INTO backup_runs (id,status,trigger,started_at,finished_at,file_name,size_bytes,sha256,schema_version,created_at)
		VALUES (?,?,?,?,?,?,?,?,?,?)`, id, "success", "manual", ts(time.Now()), ts(time.Now()), backupFileName(id), fileSize(t, path), hashFileString(t, path), 9, ts(time.Now())); err != nil {
		t.Fatal(err)
	}
	p, err := m.PreviewRestore(context.Background(), id, RestoreScopeAll)
	if err != nil || p.State != RestoreReady || p.Compatibility != CompatibilityUpgradeable {
		t.Fatalf("upgradeable = %+v %v", p, err)
	}
}

func TestRestorePreviewRejectsDuplicateEntryAndReportsFailedSeparately(t *testing.T) {
	d, dir := testDB(t)
	seed(t, d)
	m := newTestManager(t, d, dir)
	_, _, _, archivePath := readyPreviewFixture(t)
	dbData := extractDatabaseBytes(t, archivePath)
	id := "20261129T000008Z-duplicate"
	manifest := testManifest(id, dbData, m.Store.DB.Version)
	path := filepath.Join(dir, "backups", backupFileName(id))
	writeTestArchive(t, path, manifest, []testTarEntry{{name: databaseName, data: dbData}, {name: databaseName, data: dbData}})
	if _, err := d.SQL.Exec(`INSERT INTO backup_runs (id,status,trigger,started_at,finished_at,file_name,size_bytes,sha256,schema_version,created_at)
		VALUES (?,?,?,?,?,?,?,?,?,?)`, id, "success", "manual", ts(time.Now()), ts(time.Now()), backupFileName(id), fileSize(t, path), hashFileString(t, path), manifest.SchemaVersion, ts(time.Now())); err != nil {
		t.Fatal(err)
	}
	p, err := m.PreviewRestore(context.Background(), id, RestoreScopeAll)
	if err != nil || p.State != RestoreCorrupted {
		t.Fatalf("duplicate = %s %v", p.State, err)
	}
}

func TestRestorePreviewConcurrencyAndInternalFailureState(t *testing.T) {
	m, run, _, _ := readyPreviewFixture(t)
	m.restoreMu.Lock()
	_, err := m.PreviewRestore(context.Background(), run.ID, RestoreScopeAll)
	m.restoreMu.Unlock()
	if !errors.Is(err, ErrRestoreBusy) {
		t.Fatalf("concurrency err = %v", err)
	}

	tmp := t.TempDir()
	t.Setenv("TMPDIR", filepath.Join(tmp, "missing"))
	p, err := m.PreviewRestore(context.Background(), run.ID, RestoreScopeAll)
	if err != nil {
		t.Fatalf("internal failure should return state, got err %v", err)
	}
	if p.State != RestoreFailed || p.State == RestoreCorrupted {
		t.Fatalf("internal failure state = %s", p.State)
	}
}

func TestRestorePreviewRejectsSymlinkArchive(t *testing.T) {
	m, run, _, archivePath := readyPreviewFixture(t)
	copyPath := filepath.Join(t.TempDir(), "copy.tar.gz")
	data, err := os.ReadFile(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(copyPath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(archivePath); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(copyPath, archivePath); err != nil {
		t.Fatal(err)
	}
	p, err := m.PreviewRestore(context.Background(), run.ID, RestoreScopeAll)
	if err != nil || p.State != RestoreCorrupted {
		t.Fatalf("symlink archive = %s %v", p.State, err)
	}
}
