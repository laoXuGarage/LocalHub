package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"

	"golang.org/x/crypto/bcrypt"
)

// 口令策略：不设最小长度，任意非空口令均可；上限 72 字节是 bcrypt 的硬限制。
const (
	MinPasswordLen = 1
	MaxPasswordLen = 72
)

// BootstrapAdminPassword 是首次初始化允许使用的固定默认口令。
const BootstrapAdminPassword = "admin"

// ErrPasswordPolicy 表示口令不满足策略。
var ErrPasswordPolicy = errors.New("口令不符合策略")

// HashPassword 使用 bcrypt（自带随机盐）生成口令哈希，禁止明文落库。
func HashPassword(plain string) (string, error) {
	if err := ValidatePassword(plain); err != nil {
		return "", err
	}
	return hashPassword(plain)
}

// HashInitialPassword 仅放行固定默认口令 admin；其余口令仍执行常规策略。
func HashInitialPassword(plain string) (string, error) {
	if plain != BootstrapAdminPassword {
		return HashPassword(plain)
	}
	return hashPassword(plain)
}

func hashPassword(plain string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(plain), 12)
	if err != nil {
		return "", fmt.Errorf("生成口令哈希失败：%w", err)
	}
	return string(b), nil
}

// ComparePassword 校验口令；哈希格式非法时只返回不匹配，不向调用方暴露细节。
func ComparePassword(hash, plain string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(plain)) == nil
}

// ValidatePassword 校验口令：只拒绝空口令和超过 72 字节（bcrypt 上限）的输入，其余不受限制。
func ValidatePassword(plain string) error {
	if plain == "" {
		return fmt.Errorf("%w：口令不能为空", ErrPasswordPolicy)
	}
	if n := len([]byte(plain)); n > MaxPasswordLen {
		return fmt.Errorf("%w：口令不能超过 %d 字节（当前 %d 字节）", ErrPasswordPolicy, MaxPasswordLen, n)
	}
	return nil
}

// HashToken 生成随机会话令牌：返回明文（仅写 Cookie）与 SHA-256 十六进制（仅落库）。
func HashToken() (plain string, hashed string, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", "", fmt.Errorf("生成会话令牌失败：%w", err)
	}
	plain = hex.EncodeToString(b)
	return plain, HashTokenString(plain), nil
}

// HashTokenString 计算令牌哈希。
func HashTokenString(plain string) string {
	sum := sha256.Sum256([]byte(plain))
	return hex.EncodeToString(sum[:])
}
