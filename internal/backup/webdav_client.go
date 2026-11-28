package backup

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"
	"time"
)

const (
	webDAVMaxErrorBody = 64 << 10
	webDAVPropfindBody = `<?xml version="1.0" encoding="utf-8"?><d:propfind xmlns:d="DAV:"><d:prop><d:resourcetype/></d:prop></d:propfind>`
)

type webDAVClient struct {
	client  *http.Client
	resolve func(ctx context.Context, host string) ([]net.IP, error)
}

func newWebDAVClient() *webDAVClient {
	c := &webDAVClient{
		resolve: func(ctx context.Context, host string) ([]net.IP, error) {
			addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
			if err != nil {
				return nil, err
			}
			ips := make([]net.IP, 0, len(addrs))
			for _, a := range addrs {
				ips = append(ips, a.IP)
			}
			return ips, nil
		},
	}
	c.client = &http.Client{
		Transport: &http.Transport{
			Proxy:                 nil,
			DialContext:           c.safeDial,
			TLSHandshakeTimeout:   8 * time.Second,
			ResponseHeaderTimeout: 30 * time.Second,
			ExpectContinueTimeout: 2 * time.Second,
		},
		Timeout: 0,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return errors.New("WebDAV 不允许重定向")
		},
	}
	return c
}

func parseWebDAVURL(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, fmt.Errorf("%w：服务器地址不能为空", ErrInvalidWebDAV)
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("%w：服务器地址格式无效", ErrInvalidWebDAV)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, fmt.Errorf("%w：只支持 http/https", ErrInvalidWebDAV)
	}
	if u.Hostname() == "" {
		return nil, fmt.Errorf("%w：服务器地址缺少主机名", ErrInvalidWebDAV)
	}
	if u.User != nil {
		return nil, fmt.Errorf("%w：地址不得内嵌用户名或密码", ErrInvalidWebDAV)
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return nil, fmt.Errorf("%w：服务器地址不得包含查询参数或片段", ErrInvalidWebDAV)
	}
	if u.Opaque != "" {
		return nil, fmt.Errorf("%w：服务器地址格式无效", ErrInvalidWebDAV)
	}
	for _, part := range strings.Split(u.Path, "/") {
		if part == ".." {
			return nil, fmt.Errorf("%w：服务器地址不得包含 ..", ErrInvalidWebDAV)
		}
	}
	if u.Path == "" {
		u.Path = "/"
	}
	u.Path = path.Clean(u.Path)
	if !strings.HasPrefix(u.Path, "/") {
		u.Path = "/" + u.Path
	}
	return u, nil
}

func (c *webDAVClient) checkHost(ctx context.Context, host string) error {
	_, err := c.validatedIPs(ctx, host)
	return err
}

func (c *webDAVClient) validatedIPs(ctx context.Context, host string) ([]net.IP, error) {
	var ips []net.IP
	if ip := net.ParseIP(host); ip != nil {
		ips = []net.IP{ip}
	} else {
		var err error
		ips, err = c.resolve(ctx, host)
		if err != nil {
			return nil, fmt.Errorf("WebDAV 域名解析失败：%w", err)
		}
	}
	if len(ips) == 0 {
		return nil, fmt.Errorf("WebDAV 域名解析无结果")
	}
	for _, ip := range ips {
		if reason := webDAVBlockedReason(ip); reason != "" {
			return nil, fmt.Errorf("%w：%s", ErrInvalidWebDAV, reason)
		}
	}
	return ips, nil
}

func (c *webDAVClient) safeDial(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, fmt.Errorf("WebDAV 地址格式非法")
	}
	ips, err := c.validatedIPs(ctx, host)
	if err != nil {
		return nil, err
	}
	d := &net.Dialer{Timeout: 10 * time.Second}
	// 直接连接已校验的 IP，避免校验与拨号之间再次解析造成 DNS rebinding。
	return d.DialContext(ctx, network, net.JoinHostPort(ips[0].String(), port))
}

// webDAVBlockedReason 允许管理员访问局域网 NAS，但阻断云元数据、链路本地、未指定与组播地址。
func webDAVBlockedReason(ip net.IP) string {
	if ip == nil {
		return "无效地址"
	}
	if ip.IsUnspecified() {
		return "未指定地址"
	}
	if ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsInterfaceLocalMulticast() || ip.IsMulticast() {
		return "链路本地或组播地址"
	}
	if v4 := ip.To4(); v4 != nil {
		switch {
		case v4.Equal(net.IPv4(100, 100, 100, 200)):
			return "云元数据地址"
		case v4[0] == 0:
			return "保留地址"
		case v4[0] == 169 && v4[1] == 254:
			return "链路本地/云元数据地址"
		case v4[0] == 198 && (v4[1] == 18 || v4[1] == 19):
			return "基准测试保留地址"
		case v4[0] == 240 || v4[0] == 255:
			return "保留地址"
		}
	}
	if ip.Equal(net.ParseIP("fd00:ec2::254")) {
		return "云元数据地址"
	}
	return ""
}

func webDAVBaseURL(cfg webDAVConfig) (*url.URL, error) {
	return parseWebDAVURL(cfg.URL)
}

func webDAVRemoteURL(cfg webDAVConfig, fileName string) (string, error) {
	base, err := webDAVBaseURL(cfg)
	if err != nil {
		return "", err
	}
	dir, err := normalizeRemoteDir(cfg.RemoteDir)
	if err != nil {
		return "", err
	}
	u := *base
	p := path.Join("/", strings.TrimPrefix(base.Path, "/"), strings.TrimPrefix(dir, "/"))
	if fileName != "" {
		if path.Base(fileName) != fileName {
			return "", fmt.Errorf("%w：远程文件名非法", ErrInvalidWebDAV)
		}
		p = path.Join(p, fileName)
	}
	u.Path = p
	u.RawPath = ""
	u.RawQuery = ""
	u.Fragment = ""
	return u.String(), nil
}

func (c *webDAVClient) newRequest(ctx context.Context, method, target string, body io.Reader, length int64, username, password string) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return nil, fmt.Errorf("构造 WebDAV 请求失败")
	}
	if length >= 0 {
		req.ContentLength = length
	}
	req.Header.Set("User-Agent", "LocalHub-WebDAV/1.0")
	req.SetBasicAuth(username, password)
	return req, nil
}

func (c *webDAVClient) do(req *http.Request) (*http.Response, error) {
	if _, err := parseWebDAVURL(req.URL.String()); err != nil {
		return nil, err
	}
	if err := c.checkHost(req.Context(), req.URL.Hostname()); err != nil {
		return nil, err
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("WebDAV 请求失败：%w", err)
	}
	return resp, nil
}

func closeBody(resp *http.Response) {
	if resp != nil && resp.Body != nil {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, webDAVMaxErrorBody))
		_ = resp.Body.Close()
	}
}

func webDAVStatusError(operation string, status int) error {
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden:
		return fmt.Errorf("%s失败：认证或权限不足（HTTP %d）", operation, status)
	case http.StatusNotFound:
		return fmt.Errorf("%s失败：远程路径不存在（HTTP %d）", operation, status)
	default:
		return fmt.Errorf("%s失败：服务器返回 HTTP %d", operation, status)
	}
}

func (c *webDAVClient) propfind(ctx context.Context, target, username, password string) error {
	req, err := c.newRequest(ctx, "PROPFIND", target, bytes.NewReader([]byte(webDAVPropfindBody)), int64(len(webDAVPropfindBody)), username, password)
	if err != nil {
		return err
	}
	req.Header.Set("Depth", "0")
	req.Header.Set("Content-Type", "application/xml; charset=utf-8")
	resp, err := c.do(req)
	if err != nil {
		return err
	}
	defer closeBody(resp)
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusMultiStatus {
		return webDAVStatusError("连接测试", resp.StatusCode)
	}
	return nil
}

func (c *webDAVClient) mkcol(ctx context.Context, target, username, password string) error {
	req, err := c.newRequest(ctx, "MKCOL", target, nil, 0, username, password)
	if err != nil {
		return err
	}
	resp, err := c.do(req)
	if err != nil {
		return err
	}
	defer closeBody(resp)
	switch resp.StatusCode {
	case http.StatusCreated, http.StatusNoContent, http.StatusOK, http.StatusMethodNotAllowed:
		// 405 通常表示目录已存在；随后由 PROPFIND 确认。
		return nil
	default:
		return webDAVStatusError("创建远程目录", resp.StatusCode)
	}
}

func (c *webDAVClient) ensureRemoteDir(ctx context.Context, cfg webDAVConfig, username, password string) error {
	base, err := webDAVBaseURL(cfg)
	if err != nil {
		return err
	}
	dir, err := normalizeRemoteDir(cfg.RemoteDir)
	if err != nil {
		return err
	}
	parts := strings.Split(strings.Trim(dir, "/"), "/")
	accumulated := strings.TrimSuffix(base.Path, "/")
	for _, part := range parts {
		if part == "" {
			continue
		}
		accumulated = path.Join(accumulated, part)
		u := *base
		u.Path = accumulated
		u.RawPath = ""
		u.RawQuery = ""
		u.Fragment = ""
		if err := c.mkcol(ctx, u.String(), username, password); err != nil {
			return err
		}
	}
	// 目录已存在或刚创建，均以 PROPFIND 作为最终确认。
	target, err := webDAVRemoteURL(cfg, "")
	if err != nil {
		return err
	}
	return c.propfind(ctx, target, username, password)
}

// testConnection 验证认证、远程目录创建/存在与 PROPFIND 读写入口。
func (c *webDAVClient) testConnection(ctx context.Context, cfg webDAVConfig, username, password string) error {
	return c.ensureRemoteDir(ctx, cfg, username, password)
}

func (c *webDAVClient) getRemoteHash(ctx context.Context, target, username, password string) (int64, string, int, error) {
	req, err := c.newRequest(ctx, http.MethodGet, target, nil, -1, username, password)
	if err != nil {
		return 0, "", 0, err
	}
	resp, err := c.do(req)
	if err != nil {
		return 0, "", 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, webDAVMaxErrorBody))
		return 0, "", resp.StatusCode, nil
	}
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, webDAVMaxErrorBody))
		return 0, "", resp.StatusCode, webDAVStatusError("读取远程文件", resp.StatusCode)
	}
	h := sha256.New()
	n, err := io.Copy(h, resp.Body)
	if err != nil {
		return 0, "", resp.StatusCode, fmt.Errorf("读取远程文件失败：%w", err)
	}
	return n, hex.EncodeToString(h.Sum(nil)), resp.StatusCode, nil
}

func (c *webDAVClient) upload(ctx context.Context, cfg webDAVConfig, username, password, localPath, fileName, localSHA string, localSize int64) (string, int64, string, error) {
	target, err := webDAVRemoteURL(cfg, fileName)
	if err != nil {
		return "", 0, "", err
	}
	if err := c.ensureRemoteDir(ctx, cfg, username, password); err != nil {
		return "", 0, "", err
	}
	// 先读取远端同名文件：若内容与本地一致，重试直接成功，不重复 PUT。
	if n, hash, status, err := c.getRemoteHash(ctx, target, username, password); err != nil {
		return "", 0, "", err
	} else if status == http.StatusOK && n == localSize && strings.EqualFold(hash, localSHA) {
		return target, n, hash, nil
	}
	file, err := os.Open(localPath)
	if err != nil {
		return "", 0, "", fmt.Errorf("%w：%v", ErrBackupFileMissing, err)
	}
	defer file.Close()
	req, err := c.newRequest(ctx, http.MethodPut, target, file, localSize, username, password)
	if err != nil {
		return "", 0, "", err
	}
	req.Header.Set("Content-Type", "application/gzip")
	resp, err := c.do(req)
	if err != nil {
		return "", 0, "", err
	}
	defer closeBody(resp)
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusNoContent {
		return "", 0, "", webDAVStatusError("上传", resp.StatusCode)
	}
	// 上传后重新读取并计算 SHA-256，只有大小与内容一致才允许记录成功。
	n, hash, status, err := c.getRemoteHash(ctx, target, username, password)
	if err != nil {
		return "", 0, "", err
	}
	if status != http.StatusOK {
		return "", 0, "", fmt.Errorf("上传后校验失败：远程文件不可读取（HTTP %d）", status)
	}
	if n != localSize || !strings.EqualFold(hash, localSHA) {
		return "", 0, "", fmt.Errorf("上传后校验失败：远程文件大小或 SHA-256 不一致")
	}
	return target, n, hash, nil
}
