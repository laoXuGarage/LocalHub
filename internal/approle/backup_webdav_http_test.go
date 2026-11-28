package approle

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

type apiWebDAVServer struct {
	root     string
	username string
	password string
	mu       sync.Mutex
	puts     int
}

func (d *apiWebDAVServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	user, pass, ok := r.BasicAuth()
	if !ok || user != d.username || pass != d.password {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	clean := path.Clean("/" + r.URL.Path)
	file := filepath.Join(d.root, filepath.FromSlash(strings.TrimPrefix(clean, "/")))
	d.mu.Lock()
	defer d.mu.Unlock()
	switch r.Method {
	case "PROPFIND":
		if _, err := os.Stat(file); err != nil {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusMultiStatus)
		_, _ = w.Write([]byte(`<?xml version="1.0"?><d:multistatus xmlns:d="DAV:"></d:multistatus>`))
	case "MKCOL":
		if _, err := os.Stat(file); err == nil {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		if err := os.Mkdir(file, 0o750); err != nil {
			http.Error(w, "conflict", http.StatusConflict)
			return
		}
		w.WriteHeader(http.StatusCreated)
	case http.MethodPut:
		if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
			http.Error(w, "conflict", http.StatusConflict)
			return
		}
		data, err := os.ReadFile(r.URL.Path)
		_ = data
		body, err := readAllBody(r)
		if err != nil {
			http.Error(w, "read", http.StatusBadRequest)
			return
		}
		if err := os.WriteFile(file, body, 0o640); err != nil {
			http.Error(w, "write", http.StatusInternalServerError)
			return
		}
		d.puts++
		w.WriteHeader(http.StatusCreated)
	case http.MethodGet:
		data, err := os.ReadFile(file)
		if err != nil {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		_, _ = w.Write(data)
	default:
		http.Error(w, "method", http.StatusMethodNotAllowed)
	}
}

func readAllBody(r *http.Request) ([]byte, error) {
	defer r.Body.Close()
	buf := make([]byte, 0, 32*1024)
	tmp := make([]byte, 32*1024)
	for {
		n, err := r.Body.Read(tmp)
		buf = append(buf, tmp[:n]...)
		if err != nil {
			if err.Error() == "EOF" {
				return buf, nil
			}
			return nil, err
		}
	}
}

func webDAVJSON(ts *httptest.Server, method, p, body, cookie string) response {
	_ = ts
	_ = method
	_ = p
	_ = body
	_ = cookie
	return response{}
}

func TestBackupWebDAVAdminAPI(t *testing.T) {
	webdav := &apiWebDAVServer{root: t.TempDir(), username: "nas", password: "WebDAV-Passw0rd!2026"}
	wdTS := httptest.NewServer(webdav)
	defer wdTS.Close()

	s, ts := newTestServer(t, nil)
	for _, ep := range []struct{ method, path, body string }{
		{"GET", "/api/admin/backup/webdav", ""},
		{"PUT", "/api/admin/backup/webdav", `{"enabled":true}`},
		{"POST", "/api/admin/backup/webdav/test", `{}`},
		{"POST", "/api/admin/backup/runs/x/remote-retry", `{}`},
	} {
		if r := do(t, ts, ep.method, ep.path, ep.body, "", nil); r.code != http.StatusUnauthorized {
			t.Fatalf("guest %s %s should 401, got %d", ep.method, ep.path, r.code)
		}
	}
	bootstrap(t, s, "Adm1nPassw0rd!2026")
	login := do(t, ts, "POST", "/api/auth/login", `{"username":"admin","password":"Adm1nPassw0rd!2026"}`, "", nil)
	if login.code != 200 || login.cookie == "" {
		t.Fatalf("login failed: %d %s", login.code, login.body)
	}
	ck := login.cookie

	def := do(t, ts, "GET", "/api/admin/backup/webdav", "", ck, nil)
	if def.code != 200 {
		t.Fatalf("default webdav: %d %s", def.code, def.body)
	}
	d := def.json(t)
	if d["enabled"] != false || d["password_set"] != false || d["state"] != "disabled" {
		t.Fatalf("WebDAV must default off: %v", d)
	}

	for _, rawURL := range []string{
		"http://169.254.169.254/dav",
		"http://100.100.100.200/dav",
		"http://[fd00:ec2::254]/dav",
	} {
		unsafe := `{"enabled":true,"url":` + strconv.Quote(rawURL) + `,"username":"nas","password":"` + webdav.password + `","remote_dir":"/remote"}`
		if r := do(t, ts, "PUT", "/api/admin/backup/webdav", unsafe, ck, nil); r.code != http.StatusBadRequest {
			t.Fatalf("unsafe URL should 400: %s got %d %s", rawURL, r.code, r.body)
		}
	}
	body := fmt.Sprintf(`{"enabled":true,"url":%q,"username":"nas","password":%q,"remote_dir":"/remote"}`, wdTS.URL, webdav.password)
	saved := do(t, ts, "PUT", "/api/admin/backup/webdav", body, ck, nil)
	if saved.code != 200 {
		t.Fatalf("save webdav: %d %s", saved.code, saved.body)
	}
	if strings.Contains(string(saved.body), webdav.password) {
		t.Fatal("save response leaked password")
	}
	st := saved.json(t)
	if st["enabled"] != true || st["password_set"] != true {
		t.Fatalf("save settings wrong: %v", st)
	}
	if _, ok := st["password"]; ok {
		t.Fatal("save response has password field")
	}

	testOK := do(t, ts, "POST", "/api/admin/backup/webdav/test", body, ck, nil)
	if testOK.code != 200 || !strings.Contains(string(testOK.body), `"ok":true`) {
		t.Fatalf("connection test should succeed: %d %s", testOK.code, testOK.body)
	}
	bad := fmt.Sprintf(`{"enabled":true,"url":%q,"username":"nas","password":"wrong-password","remote_dir":"/remote"}`, wdTS.URL)
	testBad := do(t, ts, "POST", "/api/admin/backup/webdav/test", bad, ck, nil)
	if testBad.code != 200 || !strings.Contains(string(testBad.body), `"ok":false`) {
		t.Fatalf("wrong password test should be a failed result: %d %s", testBad.code, testBad.body)
	}
	if strings.Contains(string(testBad.body), "wrong-password") {
		t.Fatal("test response leaked submitted password")
	}

	start := do(t, ts, "POST", "/api/admin/backup/run", "{}", ck, nil)
	if start.code != http.StatusAccepted {
		t.Fatalf("manual backup: %d %s", start.code, start.body)
	}
	runID := start.json(t)["id"].(string)
	remote := waitAPIRemote(t, ts, ck, runID, "success")
	if remote["status"] != "success" || remote["remote_status"] != "success" {
		t.Fatalf("remote success metadata: %v", remote)
	}
	remotePath, _ := remote["remote_path"].(string)
	if !strings.HasPrefix(remotePath, wdTS.URL+"/remote/") {
		t.Fatalf("remote path wrong: %s", remotePath)
	}
	rel := strings.TrimPrefix(remotePath, wdTS.URL+"/remote/")
	if _, err := os.Stat(filepath.Join(webdav.root, "remote", rel)); err != nil {
		t.Fatalf("remote file missing: %v", err)
	}

	// 关闭测试服务后新建本地备份：本地成功、远程失败，本地状态不被覆盖。
	wdTS.Close()
	closedURL := wdTS.URL
	bodyBad := fmt.Sprintf(`{"enabled":true,"url":%q,"username":"nas","password":%q,"remote_dir":"/remote"}`, closedURL, webdav.password)
	if r := do(t, ts, "PUT", "/api/admin/backup/webdav", bodyBad, ck, nil); r.code != 200 {
		t.Fatalf("save closed URL: %d %s", r.code, r.body)
	}
	start2 := do(t, ts, "POST", "/api/admin/backup/run", "{}", ck, nil)
	if start2.code != http.StatusAccepted {
		t.Fatalf("second backup: %d %s", start2.code, start2.body)
	}
	runID2 := start2.json(t)["id"].(string)
	failed := waitAPIRemote(t, ts, ck, runID2, "failed")
	if failed["status"] != "success" || failed["remote_status"] != "failed" {
		t.Fatalf("remote failure must leave local success: %v", failed)
	}
	if failed["remote_error"] == "" {
		t.Fatal("remote failure missing queryable error")
	}

	// 新测试服务 + 更新配置，重试同一版本，不得新增本地备份。
	webdav2 := &apiWebDAVServer{root: t.TempDir(), username: "nas", password: webdav.password}
	wdTS2 := httptest.NewServer(webdav2)
	defer wdTS2.Close()
	bodyGood := fmt.Sprintf(`{"enabled":true,"url":%q,"username":"nas","password":%q,"remote_dir":"/remote"}`, wdTS2.URL, webdav.password)
	if r := do(t, ts, "PUT", "/api/admin/backup/webdav", bodyGood, ck, nil); r.code != 200 {
		t.Fatalf("save good URL: %d %s", r.code, r.body)
	}
	time.Sleep(50 * time.Millisecond)
	retry := do(t, ts, "POST", "/api/admin/backup/runs/"+runID2+"/remote-retry", "{}", ck, nil)
	if retry.code != http.StatusAccepted {
		t.Fatalf("retry should 202, got %d %s", retry.code, retry.body)
	}
	after := waitAPIRemote(t, ts, ck, runID2, "success")
	if after["status"] != "success" || after["remote_attempts"].(float64) < 2 {
		t.Fatalf("retry metadata: %v", after)
	}
	runs := do(t, ts, "GET", "/api/admin/backup/runs", "", ck, nil)
	var list struct {
		Items []map[string]any `json:"items"`
	}
	if err := json.Unmarshal(runs.body, &list); err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, item := range list.Items {
		if item["status"] == "success" {
			count++
		}
	}
	if count != 2 {
		t.Fatalf("retry created local versions: %d", count)
	}
}

func waitAPIRemote(t *testing.T, ts *httptest.Server, cookie, id, status string) map[string]any {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		r := do(t, ts, "GET", "/api/admin/backup/runs", "", cookie, nil)
		if r.code != 200 {
			t.Fatalf("history: %d %s", r.code, r.body)
		}
		var resp struct {
			Items []map[string]any `json:"items"`
		}
		if err := json.Unmarshal(r.body, &resp); err != nil {
			t.Fatal(err)
		}
		for _, item := range resp.Items {
			if item["id"] == id && item["remote_status"] == status {
				return item
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("remote state %s not reached for %s", status, id)
	return nil
}
