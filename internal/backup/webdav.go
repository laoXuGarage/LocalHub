package backup

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/laoXuHome/LocalHub/internal/db"
)

// WebDAVManager 是 WebDAV 配置、连接测试与远程上传的唯一服务入口。
// 它只在管理员 API 或本地备份成功后的远程阶段调用，不参与主服务启动。
type WebDAVManager struct {
	Store  *WebDAVStore
	Client *webDAVClient
	Log    *slog.Logger
}

func NewWebDAVManager(dataDir string, database *db.DB, log *slog.Logger) (*WebDAVManager, error) {
	store, err := NewWebDAVStore(dataDir, database)
	if err != nil {
		return nil, err
	}
	return newWebDAVManager(store, log), nil
}

func newWebDAVManager(store *WebDAVStore, log *slog.Logger) *WebDAVManager {
	if log == nil {
		log = slog.Default()
	}
	return &WebDAVManager{Store: store, Client: newWebDAVClient(), Log: log}
}

func (w *WebDAVManager) Settings(ctx context.Context) (WebDAVSettings, error) {
	if w == nil || w.Store == nil {
		return WebDAVSettings{State: WebDAVUnavailable}, ErrWebDAVUnavailable
	}
	cfg, err := w.Store.GetConfig(ctx)
	if err != nil {
		return WebDAVSettings{State: WebDAVUnavailable}, err
	}
	return w.Store.publicSettings(cfg)
}

func (w *WebDAVManager) Save(ctx context.Context, in WebDAVSettingsInput) (WebDAVSettings, error) {
	if w == nil || w.Store == nil {
		return WebDAVSettings{State: WebDAVUnavailable}, ErrWebDAVUnavailable
	}
	normalized, err := normalizeWebDAVInput(in)
	if err != nil {
		return WebDAVSettings{}, err
	}
	if normalized.URL != "" {
		u, err := parseWebDAVURL(normalized.URL)
		if err != nil {
			return WebDAVSettings{}, err
		}
		if err := w.Client.checkHost(ctx, u.Hostname()); err != nil {
			return WebDAVSettings{}, err
		}
	}
	return w.Store.SaveConfig(ctx, normalized, time.Now())
}

func (w *WebDAVManager) Upload(ctx context.Context, cfg webDAVConfig, password, localPath, fileName, localSHA string, localSize int64) (string, int64, string, error) {
	if w == nil || w.Client == nil {
		return "", 0, "", ErrWebDAVUnavailable
	}
	return w.Client.upload(ctx, cfg, cfg.Username, password, localPath, fileName, localSHA, localSize)
}

// Test 使用表单或已保存配置测试连接。返回的失败是正常测试结论；仅配置本身非法时才返回 error。
func (w *WebDAVManager) Test(ctx context.Context, in WebDAVSettingsInput) (WebDAVTestResult, error) {
	if w == nil || w.Store == nil {
		return WebDAVTestResult{}, ErrWebDAVUnavailable
	}
	normalized, err := normalizeWebDAVInput(in)
	if err != nil {
		return WebDAVTestResult{}, err
	}
	cur, err := w.Store.GetConfig(ctx)
	if err != nil {
		return WebDAVTestResult{}, err
	}
	cfg := webDAVConfig{
		Enabled:    normalized.Enabled,
		URL:        normalized.URL,
		Username:   normalized.Username,
		RemoteDir:  normalized.RemoteDir,
		LastTestAt: cur.LastTestAt,
	}
	password := normalized.Password
	if password == "" && !normalized.ClearPassword {
		password, err = w.Store.decrypt(cur.PasswordCipher)
		if err != nil {
			return WebDAVTestResult{}, fmt.Errorf("%w：%v", ErrWebDAVUnavailable, err)
		}
	}
	if cfg.URL == "" || cfg.Username == "" || password == "" {
		return WebDAVTestResult{}, fmt.Errorf("%w：连接测试需要服务器地址、用户名与密码", ErrInvalidWebDAV)
	}
	now := time.Now()
	state := WebDAVConnected
	message := "连接成功，远程目录可访问"
	testErr := w.Client.testConnection(ctx, cfg, cfg.Username, password)
	if testErr != nil {
		state = WebDAVFailed
		message = testErr.Error()
	}
	// 只有测试目标与已保存配置一致时才把结果写回当前连接状态，避免未保存表单污染状态。
	if sameWebDAVTarget(cur, cfg) {
		_ = w.Store.recordTest(ctx, testErr == nil, message, now)
	}
	return WebDAVTestResult{OK: testErr == nil, State: state, Message: message, TestedAt: ts(now)}, nil
}

func sameWebDAVTarget(cur webDAVConfig, cfg webDAVConfig) bool {
	return strings.EqualFold(strings.TrimSpace(cur.URL), strings.TrimSpace(cfg.URL)) &&
		strings.TrimSpace(cur.Username) == strings.TrimSpace(cfg.Username) &&
		strings.TrimSpace(cur.RemoteDir) == strings.TrimSpace(cfg.RemoteDir)
}
