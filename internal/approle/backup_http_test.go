package approle

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/laoXuHome/LocalHub/internal/backup"
)

func TestBackupAdminAPIAndManualRun(t *testing.T) {
	s, ts := newTestServer(t, nil)
	if r := do(t, ts, "GET", "/api/admin/backup/overview", "", "", nil); r.code != http.StatusUnauthorized {
		t.Fatalf("访客读取备份应 401，got %d", r.code)
	}
	if r := do(t, ts, "POST", "/api/admin/backup/run", "{}", "", nil); r.code != http.StatusUnauthorized {
		t.Fatalf("访客执行备份应 401，got %d", r.code)
	}
	bootstrap(t, s, "Adm1nPassw0rd!2026")
	login := do(t, ts, "POST", "/api/auth/login", `{"username":"admin","password":"Adm1nPassw0rd!2026"}`, "", nil)
	if login.code != 200 || login.cookie == "" {
		t.Fatalf("登录失败：%d %s", login.code, login.body)
	}
	ck := login.cookie

	ov := do(t, ts, "GET", "/api/admin/backup/overview", "", ck, nil)
	if ov.code != 200 {
		t.Fatalf("overview 失败：%d %s", ov.code, ov.body)
	}
	m := ov.json(t)
	st := m["settings"].(map[string]any)
	if st["schedule_mode"] != "daily" || st["schedule_time"] != "03:00" || st["retention"].(float64) != 7 {
		t.Fatalf("默认设置不正确：%v", st)
	}
	if m["directory"].(map[string]any)["writable"] != true {
		t.Fatalf("目录应可写：%v", m["directory"])
	}

	start := do(t, ts, "POST", "/api/admin/backup/run", "{}", ck, nil)
	if start.code != http.StatusAccepted {
		t.Fatalf("手动备份应 202，got %d %s", start.code, start.body)
	}
	run := start.json(t)
	if run["status"] != "running" {
		t.Fatalf("开始状态应 running：%v", run)
	}

	deadline := time.Now().Add(20 * time.Second)
	var success bool
	var archive string
	for time.Now().Before(deadline) {
		runs := do(t, ts, "GET", "/api/admin/backup/runs", "", ck, nil)
		if runs.code != 200 {
			t.Fatalf("history 失败：%d %s", runs.code, runs.body)
		}
		var resp struct {
			Items []struct {
				ID       string `json:"id"`
				Status   string `json:"status"`
				FileName string `json:"file_name"`
				Size     int64  `json:"size_bytes"`
			} `json:"items"`
		}
		if err := json.Unmarshal(runs.body, &resp); err != nil {
			t.Fatal(err)
		}
		for _, item := range resp.Items {
			if item.ID == run["id"] && item.Status == "success" {
				success = true
				archive = item.FileName
			}
		}
		if success {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !success {
		t.Fatalf("手动备份未成功：%s", do(t, ts, "GET", "/api/admin/backup/runs", "", ck, nil).body)
	}
	if archive == "" {
		t.Fatal("成功记录缺少文件名")
	}
	if _, err := os.Stat(filepath.Join(s.cfg.DataDir, "backups", archive)); err != nil {
		t.Fatalf("备份文件不存在：%v", err)
	}

	// 目录越界必须被拒绝；合法设置要能持久化。
	bad := `{"backup_dir":"/tmp/outside","retention":7,"schedule_mode":"daily","schedule_time":"03:00","schedule_weekday":7,"interval_minutes":1440}`
	if r := do(t, ts, "PUT", "/api/admin/backup/settings", bad, ck, nil); r.code != http.StatusBadRequest {
		t.Fatalf("越界目录应 400，got %d %s", r.code, r.body)
	}
	good := `{"backup_dir":"` + filepath.Join(s.cfg.DataDir, "backups") + `","retention":3,"schedule_mode":"weekly","schedule_time":"03:00","schedule_weekday":1,"interval_minutes":90}`
	if r := do(t, ts, "PUT", "/api/admin/backup/settings", good, ck, nil); r.code != 200 {
		t.Fatalf("合法设置应 200，got %d %s", r.code, r.body)
	}
	again := do(t, ts, "GET", "/api/admin/backup/settings", "", ck, nil)
	if again.code != 200 {
		t.Fatalf("读取设置失败：%d", again.code)
	}
	saved := again.json(t)
	if saved["retention"].(float64) != 3 || saved["schedule_mode"] != "weekly" {
		t.Fatalf("设置未持久化：%v", saved)
	}

	// 容器重启语义：新建 Manager 后设置与历史仍在。
	bm, err := backup.NewManager(context.Background(), s.cfg.DataDir, s.cfg.AllowedRoot, s.db, s.log)
	if err != nil {
		t.Fatalf("重启恢复失败：%v", err)
	}
	if err := bm.WaitForStartupRecovery(context.Background()); err != nil {
		t.Fatalf("启动恢复收尾失败：%v", err)
	}
	restarted, err := bm.History(context.Background(), 10)
	if err != nil {
		t.Fatalf("重启后读取历史失败：%v", err)
	}
	if len(restarted) == 0 {
		t.Fatal("重启后历史丢失")
	}
}
