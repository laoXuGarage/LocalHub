package approle

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
