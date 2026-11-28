package backup

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/laoXuHome/LocalHub/internal/db"
)

const webDAVKeyFile = ".localhub-webdav.key"

var webDAVAAD = []byte("localhub-webdav-v1")

type webDAVConfig struct {
	Enabled        bool
	URL            string
	Username       string
	PasswordCipher string
	RemoteDir      string
	LastTestAt     string
	LastTestOK     bool
	LastTestError  string
	UpdatedAt      string
}

// WebDAVStore 管理单独一行 WebDAV 配置与 AES-GCM 密钥。
// 密钥文件保存在 DataDir，权限 0600；不写入备份归档，避免密文与密钥同包。
type WebDAVStore struct {
	DB  *db.DB
	Key []byte
}

func NewWebDAVStore(dataDir string, database *db.DB) (*WebDAVStore, error) {
	key, err := loadOrCreateWebDAVKey(dataDir)
	if err != nil {
		return nil, fmt.Errorf("初始化 WebDAV 密钥失败：%w", err)
	}
	return &WebDAVStore{DB: database, Key: key}, nil
}

func loadOrCreateWebDAVKey(dataDir string) ([]byte, error) {
	path := filepath.Join(dataDir, webDAVKeyFile)
	if err := os.MkdirAll(dataDir, 0o750); err != nil {
		return nil, err
	}
	for attempt := 0; attempt < 2; attempt++ {
		buf, err := os.ReadFile(path)
		if err == nil {
			if len(buf) != 32 {
				return nil, fmt.Errorf("密钥长度必须为 32 字节")
			}
			_ = os.Chmod(path, 0o600)
			return buf, nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		key := make([]byte, 32)
		if _, err := rand.Read(key); err != nil {
			return nil, err
		}
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			if errors.Is(err, os.ErrExist) {
				continue
			}
			return nil, err
		}
		_, writeErr := f.Write(key)
		closeErr := f.Close()
		if writeErr != nil {
			_ = os.Remove(path)
			return nil, writeErr
		}
		if closeErr != nil {
			_ = os.Remove(path)
			return nil, closeErr
		}
		return key, nil
	}
	return nil, fmt.Errorf("读取 WebDAV 密钥失败")
}

func (s *WebDAVStore) encrypt(plain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	block, err := aes.NewCipher(s.Key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	out := gcm.Seal(nonce, nonce, []byte(plain), webDAVAAD)
	return base64.RawURLEncoding.EncodeToString(out), nil
}

func (s *WebDAVStore) decrypt(ciphertext string) (string, error) {
	if strings.TrimSpace(ciphertext) == "" {
		return "", nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(ciphertext)
	if err != nil {
		return "", fmt.Errorf("密码密文格式无效")
	}
	block, err := aes.NewCipher(s.Key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", fmt.Errorf("密码密文长度无效")
	}
	nonce, body := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, body, webDAVAAD)
	if err != nil {
		return "", fmt.Errorf("密码密文无法解密")
	}
	return string(plain), nil
}

func (s *WebDAVStore) GetConfig(ctx context.Context) (webDAVConfig, error) {
	var c webDAVConfig
	var enabled, testOK int
	err := s.DB.SQL.QueryRowContext(ctx, `
		SELECT enabled, url, username, password_cipher, remote_dir,
		       last_test_at, last_test_ok, last_test_error, updated_at
		FROM backup_webdav_settings WHERE id = 1`).Scan(
		&enabled, &c.URL, &c.Username, &c.PasswordCipher, &c.RemoteDir,
		&c.LastTestAt, &testOK, &c.LastTestError, &c.UpdatedAt)
	if err != nil {
		return webDAVConfig{}, fmt.Errorf("读取 WebDAV 配置失败：%w", err)
	}
	c.Enabled = enabled == 1
	c.LastTestOK = testOK == 1
	return c, nil
}

// SaveConfig 校验并保存配置。Password 为空时保留密文，ClearPassword 优先清除。
func (s *WebDAVStore) SaveConfig(ctx context.Context, in WebDAVSettingsInput, now time.Time) (WebDAVSettings, error) {
	normalized, err := normalizeWebDAVInput(in)
	if err != nil {
		return WebDAVSettings{}, err
	}
	cur, err := s.GetConfig(ctx)
	if err != nil {
		return WebDAVSettings{}, err
	}
	cipherText := cur.PasswordCipher
	if normalized.ClearPassword {
		cipherText = ""
	} else if normalized.Password != "" {
		cipherText, err = s.encrypt(normalized.Password)
		if err != nil {
			return WebDAVSettings{}, fmt.Errorf("保存 WebDAV 密码失败")
		}
	}
	if normalized.Enabled && cipherText == "" {
		return WebDAVSettings{}, fmt.Errorf("%w：启用 WebDAV 前必须设置密码", ErrInvalidWebDAV)
	}
	if _, err := s.DB.SQL.ExecContext(ctx, `
		UPDATE backup_webdav_settings SET enabled = ?, url = ?, username = ?,
			password_cipher = ?, remote_dir = ?, updated_at = ?
		WHERE id = 1`,
		boolInt(normalized.Enabled), normalized.URL, normalized.Username,
		cipherText, normalized.RemoteDir, ts(now)); err != nil {
		return WebDAVSettings{}, fmt.Errorf("保存 WebDAV 配置失败：%w", err)
	}
	cfg, err := s.GetConfig(ctx)
	if err != nil {
		return WebDAVSettings{}, err
	}
	return s.publicSettings(cfg)
}

func (s *WebDAVStore) publicSettings(c webDAVConfig) (WebDAVSettings, error) {
	state := WebDAVDisabled
	if c.Enabled {
		switch {
		case strings.TrimSpace(c.URL) == "" || strings.TrimSpace(c.Username) == "" || c.PasswordCipher == "":
			state = WebDAVIncomplete
		case c.LastTestAt == "":
			state = WebDAVUntested
		case c.LastTestOK:
			state = WebDAVConnected
		default:
			state = WebDAVFailed
		}
	}
	return WebDAVSettings{
		Enabled:       c.Enabled,
		URL:           c.URL,
		Username:      c.Username,
		RemoteDir:     c.RemoteDir,
		PasswordSet:   c.PasswordCipher != "",
		State:         state,
		LastTestAt:    c.LastTestAt,
		LastTestOK:    c.LastTestOK,
		LastTestError: c.LastTestError,
		UpdatedAt:     c.UpdatedAt,
	}, nil
}

func (s *WebDAVStore) recordTest(ctx context.Context, ok bool, message string, now time.Time) error {
	if _, err := s.DB.SQL.ExecContext(ctx, `
		UPDATE backup_webdav_settings SET last_test_at = ?, last_test_ok = ?, last_test_error = ?, updated_at = ?
		WHERE id = 1`, ts(now), boolInt(ok), message, ts(now)); err != nil {
		return fmt.Errorf("记录 WebDAV 测试结果失败：%w", err)
	}
	return nil
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func normalizeWebDAVInput(in WebDAVSettingsInput) (WebDAVSettingsInput, error) {
	in.URL = strings.TrimSpace(in.URL)
	in.Username = strings.TrimSpace(in.Username)
	in.RemoteDir = strings.TrimSpace(in.RemoteDir)
	if len(in.URL) > 2048 || len(in.Username) > 256 || len(in.Password) > 512 || len(in.RemoteDir) > 1024 {
		return WebDAVSettingsInput{}, fmt.Errorf("%w：配置字段过长", ErrInvalidWebDAV)
	}
	if strings.ContainsRune(in.URL, 0) || strings.ContainsRune(in.Username, 0) || strings.ContainsRune(in.RemoteDir, 0) {
		return WebDAVSettingsInput{}, fmt.Errorf("%w：配置包含非法字符", ErrInvalidWebDAV)
	}
	if in.Enabled && in.URL == "" {
		return WebDAVSettingsInput{}, fmt.Errorf("%w：启用 WebDAV 时必须填写服务器地址", ErrInvalidWebDAV)
	}
	if in.Enabled && in.Username == "" {
		return WebDAVSettingsInput{}, fmt.Errorf("%w：启用 WebDAV 时必须填写用户名", ErrInvalidWebDAV)
	}
	if in.URL != "" {
		u, err := parseWebDAVURL(in.URL)
		if err != nil {
			return WebDAVSettingsInput{}, err
		}
		in.URL = u.String()
	}
	dir, err := normalizeRemoteDir(in.RemoteDir)
	if err != nil {
		return WebDAVSettingsInput{}, err
	}
	in.RemoteDir = dir
	return in, nil
}

func normalizeRemoteDir(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "/localhub-backups", nil
	}
	if strings.Contains(raw, "\\") || strings.Contains(raw, "?") || strings.Contains(raw, "#") {
		return "", fmt.Errorf("%w：远程目录必须是纯路径", ErrInvalidWebDAV)
	}
	if !strings.HasPrefix(raw, "/") {
		raw = "/" + raw
	}
	clean := strings.TrimSpace(raw)
	for _, part := range strings.Split(clean, "/") {
		if part == ".." {
			return "", fmt.Errorf("%w：远程目录不得包含 ..", ErrInvalidWebDAV)
		}
	}
	clean = "/" + strings.TrimPrefix(clean, "/")
	clean = strings.ReplaceAll(clean, "//", "/")
	if len(clean) > 1 {
		clean = strings.TrimSuffix(clean, "/")
	}
	return clean, nil
}

func scanRemote(run *Run, sc interface{ Scan(...any) error }) error {
	return sc.Scan(&run.RemoteStatus, &run.RemotePath, &run.RemoteStartedAt, &run.RemoteFinishedAt,
		&run.RemoteSizeBytes, &run.RemoteSHA256, &run.RemoteError, &run.RemoteAttemptAt, &run.RemoteAttempts)
}
