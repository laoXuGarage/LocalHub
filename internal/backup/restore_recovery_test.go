package backup

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/laoXuHome/LocalHub/internal/db"
)

// P6.3.2-R1 使用真实子进程在恢复阶段执行 os.Exit，随后由另一个真实进程重启收尾。
// 故障钩子只负责在指定阶段终止进程，不是用返回值模拟中断。
const p632R1HelperEnv = "LOCALHUB_P632_R1_HELPER"

type r1Fingerprint struct {
	Bookmarks    tableFingerprintValue
	Layouts      tableFingerprintValue
	Network      tableFingerprintValue
	Icons        []archiveFile
	AdminHash    string
	SessionCount int
}

func (f r1Fingerprint) summary() string {
	var iconDigest strings.Builder
	for _, ic := range f.Icons {
		fmt.Fprintf(&iconDigest, "%s:%s;", ic.Path, ic.SHA256)
	}
	return fmt.Sprintf("bookmarks=%d/%s layouts=%d/%s network=%d/%s icons=%d[%s] admin=%s sessions=%d",
		f.Bookmarks.Count, f.Bookmarks.SHA256, f.Layouts.Count, f.Layouts.SHA256,
		f.Network.Count, f.Network.SHA256, len(f.Icons), iconDigest.String(), f.AdminHash, f.SessionCount)
}

func r1OpenDB(t *testing.T, dir string) *db.DB {
	t.Helper()
	d, err := db.Open(filepath.Join(dir, "localhub.db"))
	if err != nil {
		t.Fatalf("打开测试数据库失败：%v", err)
	}
	return d
}

func r1Setup(t *testing.T) (string, Run, r1Fingerprint) {
	t.Helper()
	dir := t.TempDir()
	d := r1OpenDB(t, dir)
	t.Cleanup(func() { _ = d.Close() })
	if err := d.Migrate(context.Background()); err != nil {
		t.Fatalf("迁移失败：%v", err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "icons"), 0o750); err != nil {
		t.Fatal(err)
	}
	seed(t, d)
	seedRestoreLayouts(t, d)
	if err := os.WriteFile(filepath.Join(dir, "icons", "1-test.png"), []byte("baseline-icon"), 0o644); err != nil {
		t.Fatal(err)
	}
	m := newTestManager(t, d, dir)
	run := makeRestoreBackup(t, m)

	// 备份完成后修改当前数据，制造“恢复会替换、回滚要还原”的真实差异。
	mutateRestoreData(t, d, dir)
	baseline := r1Capture(t, d, dir)
	if err := d.Close(); err != nil {
		t.Fatalf("关闭准备数据库失败：%v", err)
	}
	return dir, run, baseline
}

func r1Capture(t *testing.T, d *db.DB, dir string) r1Fingerprint {
	t.Helper()
	ctx := context.Background()
	b, err := tableFingerprint(ctx, d.SQL, "bookmarks")
	if err != nil {
		t.Fatal(err)
	}
	l, err := tableFingerprint(ctx, d.SQL, "bookmark_layouts")
	if err != nil {
		t.Fatal(err)
	}
	n, err := tableFingerprint(ctx, d.SQL, "network_targets")
	if err != nil {
		t.Fatal(err)
	}
	icons, _, _, err := iconTreeFingerprint(filepath.Join(dir, "icons"))
	if err != nil {
		t.Fatal(err)
	}
	var admin string
	if err := d.SQL.QueryRow(`SELECT password_hash FROM admin_users WHERE id=1`).Scan(&admin); err != nil {
		t.Fatal(err)
	}
	var sessions int
	if err := d.SQL.QueryRow(`SELECT COUNT(*) FROM sessions`).Scan(&sessions); err != nil {
		t.Fatal(err)
	}
	return r1Fingerprint{Bookmarks: b, Layouts: l, Network: n, Icons: icons, AdminHash: admin, SessionCount: sessions}
}

func r1AssertBaseline(t *testing.T, dir string, baseline r1Fingerprint) {
	t.Helper()
	d := r1OpenDB(t, dir)
	defer d.Close()
	got := r1Capture(t, d, dir)
	if !reflect.DeepEqual(got, baseline) {
		t.Fatalf("恢复前快照回滚后数据与基线不一致：\n got=%+v\nwant=%+v", got, baseline)
	}
	t.Logf("恢复前后指纹一致 baseline=%s", got.summary())
}

func r1ActiveTask(t *testing.T, dir string) RestoreTask {
	t.Helper()
	d := r1OpenDB(t, dir)
	defer d.Close()
	tasks, err := (&Store{DB: d}).ActiveRestoreTasks(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 1 {
		t.Fatalf("期望 1 个中断任务，实际 %d", len(tasks))
	}
	return tasks[0]
}

func r1RunHelper(t *testing.T, dir, mode, stage, failStage, scope, runID, sha string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestP632R1ProcessHelper$", "-test.timeout=15s")
	cmd.Env = append(os.Environ(),
		p632R1HelperEnv+"="+mode,
		"P632_R1_DATA="+dir,
		"P632_R1_STAGE="+stage,
		"P632_R1_FAIL_STAGE="+failStage,
		"P632_R1_SCOPE="+scope,
		"P632_R1_RUN="+runID,
		"P632_R1_SHA="+sha,
	)
	var output bytes.Buffer
	cmd.Stdout = &output
	cmd.Stderr = &output
	err := cmd.Run()
	if ctx.Err() == context.DeadlineExceeded {
		t.Fatalf("真实中断子进程超时，阶段=%s，日志=%s", stage, output.String())
	}
	if err == nil {
		t.Fatalf("真实中断子进程未终止，阶段=%s，日志=%s", stage, output.String())
	}
	if err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			t.Fatalf("启动真实中断子进程失败：%v", err)
		}
		if exitErr.ExitCode() != 97 {
			t.Fatalf("真实中断子进程未按预期终止，code=%d 日志=%s", exitErr.ExitCode(), output.String())
		}
		t.Logf("真实中断子进程已终止 stage=%s code=97 日志=%s", stage, strings.TrimSpace(output.String()))
		return output.String()
	}
	return output.String()
}

func r1StartRecovery(t *testing.T, dir string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestP632R1ProcessHelper$", "-test.timeout=15s")
	cmd.Env = append(os.Environ(), p632R1HelperEnv+"=recover", "P632_R1_DATA="+dir)
	var output bytes.Buffer
	cmd.Stdout = &output
	cmd.Stderr = &output
	if err := cmd.Run(); err != nil {
		t.Fatalf("真实重启收尾进程失败：%v 日志=%s", err, output.String())
	}
	t.Logf("真实重启收尾进程已正常退出 code=0 日志=%s", strings.TrimSpace(output.String()))
	return output.String()
}

func TestP632R1ProcessHelper(t *testing.T) {
	mode := os.Getenv(p632R1HelperEnv)
	if mode == "" {
		return
	}
	dir := os.Getenv("P632_R1_DATA")
	if dir == "" {
		t.Fatal("缺少 P632_R1_DATA")
	}
	d := r1OpenDB(t, dir)
	defer d.Close()
	if err := d.Migrate(context.Background()); err != nil {
		t.Fatalf("子进程迁移失败：%v", err)
	}
	m, err := NewManager(context.Background(), dir, dir, d, slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})))
	if err != nil {
		t.Fatalf("子进程创建 Manager 失败：%v", err)
	}
	if err := m.WaitForStartupRecovery(context.Background()); err != nil && !errors.Is(err, ErrStartupRecoveryUnsafe) {
		t.Fatalf("子进程启动收尾失败：%v", err)
	}
	if mode == "recover" {
		return
	}
	if mode != "run" {
		t.Fatalf("未知 helper mode=%s", mode)
	}
	killStage := os.Getenv("P632_R1_STAGE")
	failStage := os.Getenv("P632_R1_FAIL_STAGE")
	m.SetRestoreFaultForTest(func(stage string) error {
		if failStage != "" && stage == failStage {
			return fmt.Errorf("p632r1 forced failure at %s", stage)
		}
		if killStage != "" && stage == killStage {
			fmt.Fprintf(os.Stderr, "P632R1 REAL INTERRUPT at %s\n", stage)
			os.Exit(97)
		}
		return nil
	})
	_, err = m.StartRestore(context.Background(), os.Getenv("P632_R1_RUN"), RestoreStartInput{
		Scope: RestoreScope(os.Getenv("P632_R1_SCOPE")), Confirm: true, ExpectedSHA256: os.Getenv("P632_R1_SHA"),
	})
	if err != nil {
		t.Fatalf("子进程启动恢复失败：%v", err)
	}
	// 真正的任务在后台执行；等待故障钩子终止本进程。
	for {
		time.Sleep(time.Hour)
	}
}

func TestP632R1RealProcessInterrupts(t *testing.T) {
	cases := []struct {
		name              string
		stage             string
		failStage         string
		scope             RestoreScope
		wantState         RestoreTaskState
		wantRollback      RestoreRollbackStatus
		wantSnapshot      string
		wantErrorContains string
	}{
		{"before_snapshot", "snapshot", "", RestoreScopeAll, RestoreTaskFailed, RollbackNoop, "failed", "标记失败（无需回滚）"},
		{"during_snapshot", "snapshot_write", "", RestoreScopeAll, RestoreTaskFailed, RollbackNoop, "failed", "标记失败（无需回滚）"},
		{"after_snapshot_before_write", "before_restore", "", RestoreScopeAll, RestoreTaskFailed, RollbackNoop, "ready", "标记失败（无需回滚）"},
		{"transaction_in_progress", "db_transaction", "", RestoreScopeBookmarksLayouts, RestoreTaskFailed, RollbackOK, "ready", "自动回滚"},
		{"after_commit_before_icons", "db_commit", "", RestoreScopeAll, RestoreTaskFailed, RollbackOK, "ready", "自动回滚"},
		{"icons_swap_in_progress", "icons_swap", "", RestoreScopeAll, RestoreTaskFailed, RollbackOK, "ready", "自动回滚"},
		{"before_final_verify", "verify", "", RestoreScopeAll, RestoreTaskFailed, RollbackOK, "ready", "自动回滚"},
		{"rollback_interrupted", "rollback", "verify", RestoreScopeAll, RestoreTaskFailed, RollbackOK, "ready", "自动回滚"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir, run, baseline := r1Setup(t)
			t.Logf("恢复前基线 fingerprint=%s", baseline.summary())
			r1RunHelper(t, dir, "run", tc.stage, tc.failStage, string(tc.scope), run.ID, run.SHA256)
			task := r1ActiveTask(t, dir)
			t.Logf("中断现场 task=%s state=%s selected=%v snapshot=%s", task.ID, task.State, task.Selected, task.SnapshotID)
			if task.State.Terminal() {
				t.Fatalf("子进程中断后任务不应是终态：%s", task.State)
			}
			r1StartRecovery(t, dir)

			d := r1OpenDB(t, dir)
			defer d.Close()
			stored, err := (&Store{DB: d}).GetRestoreTask(context.Background(), task.ID)
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("启动收尾结果 task=%s state=%s rollback=%s error=%s", stored.ID, stored.State, stored.RollbackStatus, stored.Error)
			if stored.State != tc.wantState || stored.RollbackStatus != tc.wantRollback {
				t.Fatalf("收尾状态=%s/%s，期望 %s/%s，error=%s", stored.State, stored.RollbackStatus, tc.wantState, tc.wantRollback, stored.Error)
			}
			if !strings.Contains(stored.Error, tc.wantErrorContains) {
				t.Fatalf("错误原因缺少 %q：%s", tc.wantErrorContains, stored.Error)
			}
			if stored.Snapshot == nil || stored.Snapshot.State != tc.wantSnapshot {
				t.Fatalf("快照状态=%+v，期望 %s", stored.Snapshot, tc.wantSnapshot)
			}
			r1AssertBaseline(t, dir, baseline)

			if tc.scope == RestoreScopeBookmarksLayouts {
				// 未选择的配置与图标必须保持中断现场，不能被回滚误覆盖。
				cur := r1Capture(t, d, dir)
				if !reflect.DeepEqual(cur.Network, baseline.Network) || !reflect.DeepEqual(cur.Icons, baseline.Icons) {
					t.Fatalf("未选择的配置或图标发生变化")
				}
			}
			if tc.wantSnapshot == "ready" {
				if _, err := os.Stat(filepath.Join(dir, "restore-snapshots", task.ID)); err != nil {
					t.Fatalf("已就绪的快照必须保留：%v", err)
				}
			}
		})
	}
}

func TestP632R1InvalidSnapshotBecomesRollbackFailed(t *testing.T) {
	cases := []struct {
		name   string
		damage func(t *testing.T, dir, taskID string)
	}{
		{"missing", func(t *testing.T, dir, taskID string) {
			if err := os.RemoveAll(filepath.Join(dir, "restore-snapshots", taskID)); err != nil {
				t.Fatal(err)
			}
		}},
		{"corrupted_database", func(t *testing.T, dir, taskID string) {
			p := filepath.Join(dir, "restore-snapshots", taskID, restoreSnapshotDBName)
			f, err := os.OpenFile(p, os.O_APPEND|os.O_WRONLY, 0)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := f.Write([]byte("corrupt")); err != nil {
				_ = f.Close()
				t.Fatal(err)
			}
			if err := f.Close(); err != nil {
				t.Fatal(err)
			}
		}},
		{"manifest_sha_mismatch", func(t *testing.T, dir, taskID string) {
			p := filepath.Join(dir, "restore-snapshots", taskID, restoreSnapshotManifestName)
			b, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			s := string(b)
			idx := strings.Index(s, `"sha256": "`)
			if idx < 0 {
				t.Fatal("manifest 缺少 sha256")
			}
			start := idx + len(`"sha256": "`)
			repl := byte('0')
			if s[start] == '0' {
				repl = '1'
			}
			s = s[:start] + string(repl) + s[start+1:]
			if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
				t.Fatal(err)
			}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir, run, _ := r1Setup(t)
			r1RunHelper(t, dir, "run", "db_commit", "", string(RestoreScopeAll), run.ID, run.SHA256)
			task := r1ActiveTask(t, dir)
			tc.damage(t, dir, task.ID)
			t.Logf("快照损坏场景=%s task=%s state=%s", tc.name, task.ID, task.State)
			r1StartRecovery(t, dir)

			d := r1OpenDB(t, dir)
			defer d.Close()
			stored, err := (&Store{DB: d}).GetRestoreTask(context.Background(), task.ID)
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("快照不可用结果 scenario=%s state=%s rollback=%s snapshot=%s error=%s", tc.name, stored.State, stored.RollbackStatus, stored.Snapshot.State, stored.Error)
			if stored.State != RestoreTaskRollbackFail || stored.RollbackStatus != RollbackFailed {
				t.Fatalf("快照不可用必须 rollback_failed，实际=%s/%s error=%s", stored.State, stored.RollbackStatus, stored.Error)
			}
			if !strings.Contains(stored.Error, "快照不可用") {
				t.Fatalf("错误原因缺少快照不可用：%s", stored.Error)
			}
			if stored.Snapshot == nil || stored.Snapshot.State != "failed" || !strings.Contains(stored.Snapshot.Error, "快照不可用") {
				t.Fatalf("快照元数据应标记不可用：%+v", stored.Snapshot)
			}
			if _, err := os.Stat(filepath.Join(dir, "restore-work", task.ID)); err != nil {
				t.Fatalf("回滚失败必须保留工作区：%v", err)
			}
			if info, err := os.Stat(filepath.Join(dir, "restore-snapshots")); err != nil || !info.IsDir() {
				t.Fatalf("必须保留 restore-snapshots 根目录：%v", err)
			}
		})
	}
}

func TestP632R1UnsafeStartupKeepsGateAndReads(t *testing.T) {
	dir, run, _ := r1Setup(t)
	r1RunHelper(t, dir, "run", "db_commit", "", string(RestoreScopeAll), run.ID, run.SHA256)
	task := r1ActiveTask(t, dir)
	if err := os.RemoveAll(filepath.Join(dir, "restore-snapshots", task.ID)); err != nil {
		t.Fatal(err)
	}

	d := r1OpenDB(t, dir)
	defer d.Close()
	m, err := NewManager(context.Background(), dir, dir, d, slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})))
	if err != nil {
		t.Fatal(err)
	}
	waitErr := m.WaitForStartupRecovery(context.Background())
	if !errors.Is(waitErr, ErrStartupRecoveryUnsafe) {
		t.Fatalf("快照缺失的启动收尾必须返回不安全，实际=%v", waitErr)
	}
	// 真实的不安全启动收尾会永久保持两把写锁。
	_, backupErr := m.Start(context.Background(), TriggerManual)
	if !errors.Is(backupErr, ErrBusy) {
		t.Fatalf("不安全收尾后备份应被拒绝，实际=%v", backupErr)
	}
	_, previewErr := m.PreviewRestore(context.Background(), run.ID, RestoreScopeAll)
	if !errors.Is(previewErr, ErrRestoreBusy) {
		t.Fatalf("不安全收尾后预览应被拒绝，实际=%v", previewErr)
	}
	_, restoreErr := m.StartRestore(context.Background(), run.ID, RestoreStartInput{Scope: RestoreScopeAll, Confirm: true, ExpectedSHA256: run.SHA256})
	if !errors.Is(restoreErr, ErrRestoreConflict) {
		t.Fatalf("不安全收尾后恢复应被拒绝，实际=%v", restoreErr)
	}
	if err := d.Ping(context.Background()); err != nil {
		t.Fatalf("不安全收尾后健康检查应可用：%v", err)
	}
	if _, err := m.Overview(context.Background()); err != nil {
		t.Fatalf("不安全收尾后备份概览应可读：%v", err)
	}
	if _, err := m.Store.ListRestoreTasks(context.Background(), 10); err != nil {
		t.Fatalf("不安全收尾后恢复任务应可读：%v", err)
	}
	stored, err := m.Store.GetRestoreTask(context.Background(), task.ID)
	if err != nil || stored == nil || stored.State != RestoreTaskRollbackFail {
		t.Fatalf("不安全收尾后任务状态应可读且为 rollback_failed：task=%+v err=%v", stored, err)
	}
	t.Logf("不安全启动收尾完成 wait=%v backup=%v preview=%v restore=%v task=%s state=%s", waitErr, backupErr, previewErr, restoreErr, stored.ID, stored.State)
}

func TestP632R1RecoveryGateRejectsWrites(t *testing.T) {
	dir, run, _ := r1Setup(t)
	r1RunHelper(t, dir, "run", "db_commit", "", string(RestoreScopeAll), run.ID, run.SHA256)
	task := r1ActiveTask(t, dir)

	d := r1OpenDB(t, dir)
	defer d.Close()
	m := &Manager{DataDir: dir, AllowedRoot: dir, Store: &Store{DB: d}, Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))}
	// 模拟启动收尾期间持有写锁；所有写入型入口必须被拒绝。
	m.restoreMu.Lock()
	m.dataMu.Lock()
	defer m.restoreMu.Unlock()
	defer m.dataMu.Unlock()
	_, backupErr := m.Start(context.Background(), TriggerManual)
	if !errors.Is(backupErr, ErrBusy) {
		t.Fatalf("收尾期间备份应返回 ErrBusy，实际=%v", backupErr)
	}
	_, previewErr := m.PreviewRestore(context.Background(), run.ID, RestoreScopeAll)
	if !errors.Is(previewErr, ErrRestoreBusy) {
		t.Fatalf("收尾期间预览应返回 ErrRestoreBusy，实际=%v", previewErr)
	}
	_, restoreErr := m.StartRestore(context.Background(), run.ID, RestoreStartInput{Scope: RestoreScopeAll, Confirm: true, ExpectedSHA256: run.SHA256})
	if !errors.Is(restoreErr, ErrRestoreConflict) {
		t.Fatalf("收尾期间恢复应返回 ErrRestoreConflict，实际=%v", restoreErr)
	}
	t.Logf("启动收尾门闩拒绝写入 task=%s backup=%v preview=%v restore=%v", task.ID, backupErr, previewErr, restoreErr)
	if task.ID == "" {
		t.Fatal("缺少中断任务")
	}
}
