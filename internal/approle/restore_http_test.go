package approle

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/laoXuHome/LocalHub/internal/backup"
)

func TestRestorePreviewAdminOnlyAndContract(t *testing.T) {
	s, ts := newTestServer(t, nil)
	if r := do(t, ts, "POST", "/api/admin/backup/runs/x/restore-preview", `{"scope":"all"}`, "", nil); r.code != http.StatusUnauthorized {
		t.Fatalf("访客恢复预览应 401，got %d", r.code)
	}
	bootstrap(t, s, "Adm1nPassw0rd!2026")
	login := do(t, ts, "POST", "/api/auth/login", `{"username":"admin","password":"Adm1nPassw0rd!2026"}`, "", nil)
	if login.code != 200 {
		t.Fatalf("登录失败：%d %s", login.code, login.body)
	}
	ck := login.cookie

	start := do(t, ts, "POST", "/api/admin/backup/run", "{}", ck, nil)
	if start.code != http.StatusAccepted {
		t.Fatalf("备份开始失败：%d %s", start.code, start.body)
	}
	runID := start.json(t)["id"].(string)
	waitBackupSuccess(t, ts, runID, ck)

	preview := do(t, ts, "POST", "/api/admin/backup/runs/"+runID+"/restore-preview", `{"scope":"all"}`, ck, nil)
	if preview.code != 200 {
		t.Fatalf("恢复预览失败：%d %s", preview.code, preview.body)
	}
	var doc struct {
		State      string `json:"state"`
		Scope      string `json:"scope"`
		SHA256OK   bool   `json:"sha256_ok"`
		ArchiveOK  bool   `json:"archive_ok"`
		DatabaseOK bool   `json:"database_ok"`
		Content    []struct {
			Key       string `json:"key"`
			Available bool   `json:"available"`
		} `json:"content"`
		Selected []string `json:"selected"`
		Excluded []struct {
			Key string `json:"key"`
		} `json:"excluded"`
		Checks []struct {
			Key    string `json:"key"`
			Status string `json:"status"`
		} `json:"checks"`
	}
	if err := json.Unmarshal(preview.body, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.State != "ready" || !doc.SHA256OK || !doc.ArchiveOK || !doc.DatabaseOK || doc.Scope != "all" {
		t.Fatalf("preview = %s sha=%v archive=%v db=%v scope=%s", doc.State, doc.SHA256OK, doc.ArchiveOK, doc.DatabaseOK, doc.Scope)
	}
	if len(doc.Content) != 5 || len(doc.Excluded) != 5 || len(doc.Checks) < 6 {
		t.Fatalf("content=%d excluded=%d checks=%d", len(doc.Content), len(doc.Excluded), len(doc.Checks))
	}

	icons := do(t, ts, "POST", "/api/admin/backup/runs/"+runID+"/restore-preview", `{"scope":"icons"}`, ck, nil)
	if icons.code != 200 || icons.json(t)["state"] != "ready" {
		t.Fatalf("icons scope：%d %s", icons.code, icons.body)
	}
	badScope := do(t, ts, "POST", "/api/admin/backup/runs/"+runID+"/restore-preview", `{"scope":"everything"}`, ck, nil)
	if badScope.code != http.StatusBadRequest {
		t.Fatalf("非法 scope 应 400，got %d %s", badScope.code, badScope.body)
	}
	missing := do(t, ts, "POST", "/api/admin/backup/runs/not-found/restore-preview", `{"scope":"all"}`, ck, nil)
	if missing.code != http.StatusNotFound {
		t.Fatalf("不存在版本应 404，got %d %s", missing.code, missing.body)
	}

	failed := backup.Run{ID: "20261129T000006Z-httpfailed", Status: backup.StatusRunning, Trigger: backup.TriggerManual, StartedAt: time.Now().UTC().Format(time.RFC3339Nano)}
	if err := s.backup.Store.CreateRun(context.Background(), failed); err != nil {
		t.Fatal(err)
	}
	if err := s.backup.Store.FinishFailed(context.Background(), failed.ID, "test", time.Now()); err != nil {
		t.Fatal(err)
	}
	notRestorable := do(t, ts, "POST", "/api/admin/backup/runs/"+failed.ID+"/restore-preview", `{"scope":"all"}`, ck, nil)
	if notRestorable.code != http.StatusConflict {
		t.Fatalf("失败备份应 409，got %d %s", notRestorable.code, notRestorable.body)
	}
}

func TestRestorePreviewCorruptionDoesNotBreakOtherAPIs(t *testing.T) {
	s, ts := newTestServer(t, nil)
	bootstrap(t, s, "Adm1nPassw0rd!2026")
	login := do(t, ts, "POST", "/api/auth/login", `{"username":"admin","password":"Adm1nPassw0rd!2026"}`, "", nil)
	ck := login.cookie
	start := do(t, ts, "POST", "/api/admin/backup/run", "{}", ck, nil)
	runID := start.json(t)["id"].(string)
	waitBackupSuccess(t, ts, runID, ck)
	if _, err := s.backup.Store.DB.SQL.Exec(`UPDATE backup_runs SET sha256='bad' WHERE id=?`, runID); err != nil {
		t.Fatal(err)
	}
	preview := do(t, ts, "POST", "/api/admin/backup/runs/"+runID+"/restore-preview", `{"scope":"all"}`, ck, nil)
	if preview.code != 200 || preview.json(t)["state"] != "corrupted" {
		t.Fatalf("损坏预览：%d %s", preview.code, preview.body)
	}
	for _, path := range []string{
		"/api/bookmarks",
		"/api/bookmarks/layout",
		"/api/admin/backup/overview",
		"/api/admin/backup/runs",
		"/api/admin/backup/webdav",
		"/api/admin/docker/status",
	} {
		if r := do(t, ts, "GET", path, "", ck, nil); r.code >= 500 {
			t.Fatalf("%s 在预览失败后异常：%d %s", path, r.code, r.body)
		}
	}
}

func waitBackupSuccess(t *testing.T, ts *httptest.Server, id, cookie string) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		runs := do(t, ts, "GET", "/api/admin/backup/runs", "", cookie, nil)
		if runs.code != 200 {
			t.Fatalf("history：%d %s", runs.code, runs.body)
		}
		var resp struct {
			Items []struct {
				ID     string `json:"id"`
				Status string `json:"status"`
			} `json:"items"`
		}
		if err := json.Unmarshal(runs.body, &resp); err != nil {
			t.Fatal(err)
		}
		for _, item := range resp.Items {
			if item.ID == id && item.Status == "success" {
				return
			}
			if item.ID == id && item.Status == "failed" {
				t.Fatalf("备份失败：%s", runs.body)
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("备份未在限定时间内完成")
}

func TestRestoreExecutionAdminOnlyAndPersistedStatus(t *testing.T) {
	s, ts := newTestServer(t, nil)
	if r := do(t, ts, "POST", "/api/admin/backup/runs/x/restore", `{"scope":"all","confirm":true,"expected_sha256":"x"}`, "", nil); r.code != http.StatusUnauthorized {
		t.Fatalf("访客启动恢复应 401，got %d", r.code)
	}
	if r := do(t, ts, "GET", "/api/admin/backup/restores", "", "", nil); r.code != http.StatusUnauthorized {
		t.Fatalf("访客恢复列表应 401，got %d", r.code)
	}
	if r := do(t, ts, "GET", "/api/admin/backup/restores/x", "", "", nil); r.code != http.StatusUnauthorized {
		t.Fatalf("访客恢复详情应 401，got %d", r.code)
	}
	bootstrap(t, s, "Adm1nPassw0rd!2026")
	login := do(t, ts, "POST", "/api/auth/login", `{"username":"admin","password":"Adm1nPassw0rd!2026"}`, "", nil)
	if login.code != 200 {
		t.Fatalf("登录失败：%d %s", login.code, login.body)
	}
	ck := login.cookie
	start := do(t, ts, "POST", "/api/admin/backup/run", "{}", ck, nil)
	runID := start.json(t)["id"].(string)
	waitBackupSuccess(t, ts, runID, ck)
	preview := do(t, ts, "POST", "/api/admin/backup/runs/"+runID+"/restore-preview", `{"scope":"all"}`, ck, nil)
	if preview.code != 200 {
		t.Fatalf("预览失败：%d %s", preview.code, preview.body)
	}
	sha := preview.json(t)["sha256"].(string)

	if r := do(t, ts, "POST", "/api/admin/backup/runs/"+runID+"/restore", `{"scope":"all","confirm":false,"expected_sha256":"`+sha+`"}`, ck, nil); r.code != http.StatusBadRequest {
		t.Fatalf("未确认应 400，got %d %s", r.code, r.body)
	}
	if r := do(t, ts, "POST", "/api/admin/backup/runs/"+runID+"/restore", `{"scope":"all","confirm":true,"expected_sha256":"`+strings.Repeat("0", 64)+`"}`, ck, nil); r.code != http.StatusBadRequest {
		t.Fatalf("SHA 不一致应 400，got %d %s", r.code, r.body)
	}
	if r := do(t, ts, "POST", "/api/admin/backup/runs/"+runID+"/restore", `{"scope":"bad","confirm":true,"expected_sha256":"`+sha+`"}`, ck, nil); r.code != http.StatusBadRequest {
		t.Fatalf("非法 scope 应 400，got %d %s", r.code, r.body)
	}

	started := do(t, ts, "POST", "/api/admin/backup/runs/"+runID+"/restore", `{"scope":"all","confirm":true,"expected_sha256":"`+sha+`"}`, ck, nil)
	if started.code != http.StatusAccepted {
		t.Fatalf("启动恢复应 202，got %d %s", started.code, started.body)
	}
	taskID := started.json(t)["id"].(string)
	final := waitRestoreHTTP(t, ts, taskID, ck)
	if final.State != "succeeded" || final.Snapshot == nil || final.Snapshot.State != "ready" {
		t.Fatalf("task = %+v", final)
	}
	if len(final.Requested) == 0 || len(final.Selected) == 0 {
		t.Fatalf("task plan empty: %+v", final)
	}
	// 刷新/重新登录后仍可按任务 ID 查询。
	again := do(t, ts, "GET", "/api/admin/backup/restores/"+taskID, "", ck, nil)
	if again.code != 200 || again.json(t)["state"] != "succeeded" {
		t.Fatalf("详情查询失败：%d %s", again.code, again.body)
	}
	health := do(t, ts, "GET", "/health", "", ck, nil)
	var healthDoc struct {
		Database struct {
			Status string `json:"status"`
			Error  string `json:"error"`
		} `json:"database"`
	}
	if err := json.Unmarshal(health.body, &healthDoc); err != nil {
		t.Fatal(err)
	}
	if health.code >= 500 && healthDoc.Database.Status != "ok" {
		t.Fatalf("健康检查数据库异常：%d %s", health.code, health.body)
	}
	for _, path := range []string{"/api/bookmarks", "/api/admin/docker/status"} {
		if r := do(t, ts, "GET", path, "", ck, nil); r.code >= 500 {
			t.Fatalf("%s 在恢复后异常：%d %s", path, r.code, r.body)
		}
	}
}

type restoreTaskView struct {
	ID        string   `json:"id"`
	State     string   `json:"state"`
	Requested []string `json:"requested"`
	Selected  []string `json:"selected"`
	Snapshot  *struct {
		State string `json:"state"`
	} `json:"snapshot"`
}

func waitRestoreHTTP(t *testing.T, ts *httptest.Server, id, ck string) restoreTaskView {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		r := do(t, ts, "GET", "/api/admin/backup/restores/"+id, "", ck, nil)
		if r.code != 200 {
			t.Fatalf("任务查询失败：%d %s", r.code, r.body)
		}
		var v restoreTaskView
		if err := json.Unmarshal(r.body, &v); err != nil {
			t.Fatal(err)
		}
		if v.State == "succeeded" || v.State == "failed" || v.State == "rollback_failed" {
			return v
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("恢复任务未在限定时间内完成")
	return restoreTaskView{}
}

func TestRestoreFailureKeepsReadsHealthAndSession(t *testing.T) {
	s, ts := newTestServer(t, nil)
	bootstrap(t, s, "Adm1nPassw0rd!2026")
	login := do(t, ts, "POST", "/api/auth/login", `{"username":"admin","password":"Adm1nPassw0rd!2026"}`, "", nil)
	ck := login.cookie
	start := do(t, ts, "POST", "/api/admin/backup/run", "{}", ck, nil)
	runID := start.json(t)["id"].(string)
	waitBackupSuccess(t, ts, runID, ck)
	beforeBookmarks := do(t, ts, "GET", "/api/bookmarks", "", ck, nil)
	if beforeBookmarks.code != 200 {
		t.Fatalf("bookmarks before: %d", beforeBookmarks.code)
	}
	preview := do(t, ts, "POST", "/api/admin/backup/runs/"+runID+"/restore-preview", `{"scope":"all"}`, ck, nil)
	if preview.code != 200 {
		t.Fatalf("preview: %d %s", preview.code, preview.body)
	}
	s.backup.SetRestoreFaultForTest(func(stage string) error {
		if stage == "db_transaction" {
			return errors.New("injected HTTP database failure")
		}
		return nil
	})
	defer s.backup.SetRestoreFaultForTest(nil)
	started := do(t, ts, "POST", "/api/admin/backup/runs/"+runID+"/restore", `{"scope":"all","confirm":true,"expected_sha256":"`+preview.json(t)["sha256"].(string)+`"}`, ck, nil)
	if started.code != http.StatusAccepted {
		t.Fatalf("start: %d %s", started.code, started.body)
	}
	final := waitRestoreHTTP(t, ts, started.json(t)["id"].(string), ck)
	if final.State != "failed" || final.Snapshot == nil || final.Snapshot.State != "ready" {
		t.Fatalf("failed task: %+v", final)
	}
	afterBookmarks := do(t, ts, "GET", "/api/bookmarks", "", ck, nil)
	if afterBookmarks.code != 200 || !bytes.Equal(afterBookmarks.body, beforeBookmarks.body) {
		t.Fatalf("bookmarks changed after failed restore: %d", afterBookmarks.code)
	}
	health := do(t, ts, "GET", "/health", "", ck, nil)
	var healthDoc struct {
		Database struct {
			Status string `json:"status"`
		} `json:"database"`
	}
	if err := json.Unmarshal(health.body, &healthDoc); err != nil {
		t.Fatal(err)
	}
	if healthDoc.Database.Status != "ok" {
		t.Fatalf("health database after failed restore: %s", health.body)
	}
	for _, path := range []string{"/", "/api/bookmarks/layout", "/api/admin/docker/status", "/api/admin/backup/restores"} {
		t.Logf("GET %s", path)
		r := do(t, ts, "GET", path, "", ck, nil)
		if r.code >= 500 {
			t.Fatalf("%s after failed restore: %d %s", path, r.code, r.body)
		}
	}
	// 同一管理员会话仍可读取恢复结果，说明历史会话没有被备份覆盖。
	if r := do(t, ts, "GET", "/api/admin/backup/restores/"+final.ID, "", ck, nil); r.code != 200 {
		t.Fatalf("session lost after failed restore: %d", r.code)
	}
}

func TestP632R1StartupRecoveryHealthAndBookmarks(t *testing.T) {
	s, ts := newTestServer(t, nil)
	// 写权限巡检是独立的后台任务；这里只验证启动收尾后健康接口与只读接口可用。
	s.state.set(true, nil)
	if r := do(t, ts, "GET", "/health", "", "", nil); r.code != http.StatusOK {
		t.Fatalf("启动收尾完成后健康检查应 200：%d %s", r.code, r.body)
	}
	bootstrap(t, s, "Adm1nPassw0rd!2026")
	login := do(t, ts, "POST", "/api/auth/login", `{"username":"admin","password":"Adm1nPassw0rd!2026"}`, "", nil)
	if login.code != http.StatusOK {
		t.Fatalf("登录失败：%d %s", login.code, login.body)
	}
	if r := do(t, ts, "GET", "/api/bookmarks", "", login.cookie, nil); r.code != http.StatusOK {
		t.Fatalf("启动收尾完成后书签读取应 200：%d %s", r.code, r.body)
	}
}
