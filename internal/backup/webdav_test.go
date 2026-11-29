package backup

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type webDAVTestServer struct {
	root     string
	username string
	password string
	delay    time.Duration
	mu       sync.Mutex
}

func newWebDAVTestServer(t *testing.T) (*webDAVTestServer, *httptest.Server) {
	t.Helper()
	d := &webDAVTestServer{root: t.TempDir(), username: "nas", password: "webdav-pass-2026"}
	ts := httptest.NewServer(d)
	t.Cleanup(ts.Close)
	return d, ts
}

func (d *webDAVTestServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	user, pass, ok := r.BasicAuth()
	if !ok || user != d.username || pass != d.password {
		w.Header().Set("WWW-Authenticate", `Basic realm="test"`)
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	clean := path.Clean("/" + r.URL.Path)
	rel := strings.TrimPrefix(clean, "/")
	file := filepath.Join(d.root, filepath.FromSlash(rel))
	relCheck, err := filepath.Rel(d.root, file)
	if err != nil || strings.HasPrefix(relCheck, "..") {
		http.Error(w, "bad path", http.StatusBadRequest)
		return
	}
	if d.delay > 0 && (r.Method == http.MethodPut || r.Method == http.MethodGet) {
		time.Sleep(d.delay)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	switch r.Method {
	case "PROPFIND":
		if _, err := os.Stat(file); err != nil {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/xml; charset=utf-8")
		w.WriteHeader(http.StatusMultiStatus)
		_, _ = io.WriteString(w, `<?xml version="1.0"?><d:multistatus xmlns:d="DAV:"></d:multistatus>`)
	case "MKCOL":
		if _, err := os.Stat(file); err == nil {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		if err := os.Mkdir(file, 0o750); err != nil {
			http.Error(w, "mkcol failed", http.StatusConflict)
			return
		}
		w.WriteHeader(http.StatusCreated)
	case http.MethodPut:
		if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
			http.Error(w, "put failed", http.StatusConflict)
			return
		}
		data, err := io.ReadAll(io.LimitReader(r.Body, 20<<20))
		if err != nil {
			http.Error(w, "read failed", http.StatusBadRequest)
			return
		}
		if err := os.WriteFile(file, data, 0o640); err != nil {
			http.Error(w, "write failed", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusCreated)
	case http.MethodGet:
		data, err := os.ReadFile(file)
		if err != nil {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/gzip")
		w.Header().Set("Content-Length", fmt.Sprintf("%d", len(data)))
		_, _ = w.Write(data)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func waitRemote(t *testing.T, m *Manager, id string, status RemoteStatus) Run {
	t.Helper()
	deadline := time.Now().Add(25 * time.Second)
	for time.Now().Before(deadline) {
		run, err := m.Store.GetRun(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		if run.RemoteStatus == status {
			return *run
		}
		time.Sleep(50 * time.Millisecond)
	}
	run, _ := m.Store.GetRun(context.Background(), id)
	t.Fatalf("远程状态未变为 %s：%+v", status, run)
	return Run{}
}

func TestWebDAVConfigEncryptsAndRedactsPassword(t *testing.T) {
	d, dir := testDB(t)
	seed(t, d)
	m := newTestManager(t, d, dir)
	if m.WebDAV == nil {
		t.Fatal("WebDAV manager missing")
	}
	server, ts := newWebDAVTestServer(t)
	_ = server
	in := WebDAVSettingsInput{Enabled: true, URL: ts.URL, Username: "nas", Password: "webdav-pass-2026", RemoteDir: "/remote"}
	st, err := m.WebDAV.Save(context.Background(), in)
	if err != nil {
		t.Fatalf("save webdav: %v", err)
	}
	if !st.PasswordSet || st.State != WebDAVUntested {
		t.Fatalf("settings redaction/state wrong: %+v", st)
	}
	if strings.Contains(fmt.Sprintf("%+v", st), in.Password) {
		t.Fatal("public settings leaked password")
	}
	var cipher string
	if err := d.SQL.QueryRow(`SELECT password_cipher FROM backup_webdav_settings WHERE id = 1`).Scan(&cipher); err != nil {
		t.Fatal(err)
	}
	if cipher == "" || strings.Contains(cipher, in.Password) {
		t.Fatal("password cipher missing or plaintext")
	}
	res, err := m.WebDAV.Test(context.Background(), in)
	if err != nil || !res.OK {
		t.Fatalf("test connection: %+v err=%v", res, err)
	}
	st2, err := m.WebDAV.Settings(context.Background())
	if err != nil || st2.State != WebDAVConnected {
		t.Fatalf("connected state: %+v err=%v", st2, err)
	}
	if strings.Contains(fmt.Sprintf("%+v", st2), in.Password) {
		t.Fatal("settings after test leaked password")
	}
}

func TestWebDAVAutomaticUploadAndRetryIsolation(t *testing.T) {
	d, dir := testDB(t)
	seed(t, d)
	m := newTestManager(t, d, dir)
	server, ts := newWebDAVTestServer(t)
	_ = server
	in := WebDAVSettingsInput{Enabled: true, URL: ts.URL, Username: "nas", Password: "webdav-pass-2026", RemoteDir: "/remote"}
	if _, err := m.WebDAV.Save(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	start, err := m.Start(context.Background(), TriggerManual)
	if err != nil {
		t.Fatal(err)
	}
	run := waitRun(t, m, start.ID)
	if run.Status != StatusSuccess {
		t.Fatalf("local backup failed: %+v", run)
	}
	run = waitRemote(t, m, start.ID, RemoteSuccess)
	if run.Status != StatusSuccess || run.RemoteSizeBytes != run.SizeBytes || run.RemoteSHA256 != run.SHA256 {
		t.Fatalf("remote metadata wrong: %+v", run)
	}
	if _, err := m.RetryRemote(context.Background(), start.ID); err != ErrRemoteAlreadySuccess {
		t.Fatalf("retry after success should be rejected, got %v", err)
	}
}

func TestWebDAVLocalFailureDoesNotUploadAndRemoteRetryUsesExistingFile(t *testing.T) {
	d, dir := testDB(t)
	seed(t, d)
	m := newTestManager(t, d, dir)
	server, ts := newWebDAVTestServer(t)
	_ = server
	in := WebDAVSettingsInput{Enabled: true, URL: ts.URL, Username: "nas", Password: "webdav-pass-2026", RemoteDir: "/remote"}
	if _, err := m.WebDAV.Save(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	// 先把服务器停掉，保证上传失败但本地仍成功。
	ts.Close()
	start, err := m.Start(context.Background(), TriggerManual)
	if err != nil {
		t.Fatal(err)
	}
	run := waitRun(t, m, start.ID)
	if run.Status != StatusSuccess {
		t.Fatalf("local backup should stay success: %+v", run)
	}
	run = waitRemote(t, m, start.ID, RemoteFailed)
	if run.Status != StatusSuccess || run.RemoteError == "" {
		t.Fatalf("remote failure changed local state or missing error: %+v", run)
	}
	// 用同一端口不可恢复；启动新的测试服务并更新配置，重试必须复用本地归档。
	server2, ts2 := newWebDAVTestServer(t)
	_ = server2
	in.URL = ts2.URL
	if _, err := m.WebDAV.Save(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	before, _, _ := m.Store.Counts(context.Background())
	retried, err := m.RetryRemote(context.Background(), start.ID)
	if err != nil {
		t.Fatalf("retry: %v", err)
	}
	if retried.Status != StatusSuccess {
		t.Fatalf("retry created invalid local state: %+v", retried)
	}
	run = waitRemote(t, m, start.ID, RemoteSuccess)
	if run.Status != StatusSuccess || run.RemoteAttempts < 2 {
		t.Fatalf("retry success metadata wrong: %+v", run)
	}
	after, _, _ := m.Store.Counts(context.Background())
	if after != before {
		t.Fatalf("retry created a new local backup: before=%v after=%v", before, after)
	}
}

func TestWebDAVRejectsUnsafeAddresses(t *testing.T) {
	d, dir := testDB(t)
	seed(t, d)
	m := newTestManager(t, d, dir)
	cases := []string{
		"ftp://nas.local/dav",
		"http://169.254.169.254/latest/meta-data",
		"http://100.100.100.200/latest/meta-data",
		"http://[fd00:ec2::254]/latest/meta-data",
		"http://user:pass@nas.local/dav",
		"http://nas.local/dav?x=1",
	}
	for _, raw := range cases {
		_, err := m.WebDAV.Save(context.Background(), WebDAVSettingsInput{Enabled: true, URL: raw, Username: "u", Password: "p"})
		if err == nil {
			t.Fatalf("unsafe URL accepted: %s", raw)
		}
	}
}

func TestWebDAVCloudMetadataBlockedAtDial(t *testing.T) {
	c := newWebDAVClient()
	for _, addr := range []string{
		"169.254.169.254:80",
		"100.100.100.200:80",
		"[fd00:ec2::254]:80",
	} {
		if _, err := c.safeDial(context.Background(), "tcp", addr); err == nil {
			t.Fatalf("metadata address reached dial stage: %s", addr)
		}
	}
}

func TestWebDAVAllowsRFC1918AndLoopback(t *testing.T) {
	c := newWebDAVClient()
	for _, host := range []string{"10.0.0.5", "172.16.0.1", "192.168.1.10", "127.0.0.1"} {
		ips, err := c.validatedIPs(context.Background(), host)
		if err != nil || len(ips) == 0 {
			t.Fatalf("legitimate NAS/loopback address rejected: %s (%v)", host, err)
		}
	}
}

func TestWebDAVLocalFailureDoesNotUpload(t *testing.T) {
	d, dir := testDB(t)
	seed(t, d)
	m := newTestManager(t, d, dir)
	server, ts := newWebDAVTestServer(t)
	_ = server
	in := WebDAVSettingsInput{Enabled: true, URL: ts.URL, Username: "nas", Password: "webdav-pass-2026", RemoteDir: "/remote"}
	if _, err := m.WebDAV.Save(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	settings, err := m.Store.Get(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(settings.BackupDir, 0o550); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chmod(settings.BackupDir, 0o750) }()
	start, err := m.Start(context.Background(), TriggerManual)
	if err != nil {
		t.Fatal(err)
	}
	run := waitRun(t, m, start.ID)
	if run.Status != StatusFailed {
		t.Fatalf("local backup should fail: %+v", run)
	}
	if run.RemoteStatus != "" {
		t.Fatalf("local failure should not have remote state: %+v", run)
	}
	if entries, _ := os.ReadDir(server.root); len(entries) != 0 {
		t.Fatalf("local failure caused remote request/files: %v", entries)
	}
}

func TestWebDAVConcurrentRetryIsLimited(t *testing.T) {
	d, dir := testDB(t)
	seed(t, d)
	m := newTestManager(t, d, dir)
	server, ts := newWebDAVTestServer(t)
	server.delay = 150 * time.Millisecond
	_ = ts
	in := WebDAVSettingsInput{Enabled: true, URL: ts.URL, Username: "nas", Password: "webdav-pass-2026", RemoteDir: "/remote"}
	if _, err := m.WebDAV.Save(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	start, err := m.Start(context.Background(), TriggerManual)
	if err != nil {
		t.Fatal(err)
	}
	run := waitRun(t, m, start.ID)
	if run.Status != StatusSuccess {
		t.Fatalf("local backup: %+v", run)
	}
	waitRemote(t, m, start.ID, RemoteUploading)
	if _, err := m.RetryRemote(context.Background(), start.ID); !errors.Is(err, ErrRemoteBusy) {
		t.Fatalf("concurrent retry should be limited, got %v", err)
	}
	waitRemote(t, m, start.ID, RemoteSuccess)
}

func TestWebDAVConfigAndRemoteStateSurviveRestart(t *testing.T) {
	d, dir := testDB(t)
	seed(t, d)
	m := newTestManager(t, d, dir)
	server, ts := newWebDAVTestServer(t)
	_ = server
	in := WebDAVSettingsInput{Enabled: true, URL: ts.URL, Username: "nas", Password: "webdav-pass-2026", RemoteDir: "/remote"}
	if _, err := m.WebDAV.Save(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	if _, err := m.WebDAV.Test(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	start, err := m.Start(context.Background(), TriggerManual)
	if err != nil {
		t.Fatal(err)
	}
	run := waitRemote(t, m, waitRun(t, m, start.ID).ID, RemoteSuccess)
	m2, err := NewManager(context.Background(), dir, dir, d, m.Log)
	if err != nil {
		t.Fatal(err)
	}
	if err := m2.WaitForStartupRecovery(context.Background()); err != nil {
		t.Fatalf("startup recovery: %v", err)
	}
	st, err := m2.WebDAV.Settings(context.Background())
	if err != nil || !st.Enabled || !st.PasswordSet {
		t.Fatalf("webdav config lost after restart: %+v err=%v", st, err)
	}
	run2, err := m2.Store.GetRun(context.Background(), run.ID)
	if err != nil || run2.RemoteStatus != RemoteSuccess || run2.RemotePath != run.RemotePath {
		t.Fatalf("remote status lost after restart: %+v err=%v", run2, err)
	}
}
