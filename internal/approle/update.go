package approle

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/laoXuHome/LocalHub/internal/buildinfo"
)

const (
	releaseAPIURL   = "https://api.github.com/repos/laoXuGarage/LocalHub/releases/latest"
	updateCacheTTL  = 30 * time.Minute
	updateFailCache = 5 * time.Minute
)

type updateCheckResponse struct {
	Current        string `json:"current"`
	Latest         string `json:"latest"`
	HasUpdate      bool   `json:"has_update"`
	ReleaseURL     string `json:"release_url"`
	OfflinePackage string `json:"offline_package"`
	CheckedAt      string `json:"checked_at"`
	Error          string `json:"error,omitempty"`
}

type updateCache struct {
	mu   sync.Mutex
	at   time.Time
	resp updateCheckResponse
}

var latestReleaseCache updateCache

// handleUpdateCheck 读取 GitHub 最新 Release 的版本号与离线包，与应用当前版本比较。
// 只读公开信息，不需要登录；结果缓存，避免频繁触发外网请求。
func (s *server) handleUpdateCheck(w http.ResponseWriter, r *http.Request) {
	resp := latestRelease()
	resp.Current = strings.TrimPrefix(buildinfo.Version, "v")
	if resp.Latest != "" {
		resp.HasUpdate = compareVersions(resp.Latest, resp.Current) > 0
	}
	writeJSON(w, http.StatusOK, resp)
}

func latestRelease() updateCheckResponse {
	latestReleaseCache.mu.Lock()
	defer latestReleaseCache.mu.Unlock()
	if !latestReleaseCache.at.IsZero() {
		ttl := updateCacheTTL
		if latestReleaseCache.resp.Error != "" {
			ttl = updateFailCache
		}
		if time.Since(latestReleaseCache.at) < ttl {
			resp := latestReleaseCache.resp
			resp.CheckedAt = latestReleaseCache.at.Format(time.RFC3339)
			return resp
		}
	}

	resp := fetchLatestRelease()
	latestReleaseCache.at = time.Now()
	latestReleaseCache.resp = resp
	resp.CheckedAt = latestReleaseCache.at.Format(time.RFC3339)
	return resp
}

func fetchLatestRelease() updateCheckResponse {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, releaseAPIURL, nil)
	if err != nil {
		return updateCheckResponse{Error: "构建更新请求失败"}
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "LocalHub-UpdateCheck")
	client := &http.Client{Timeout: 8 * time.Second}
	res, err := client.Do(req)
	if err != nil {
		return updateCheckResponse{Error: "无法访问 GitHub 发布页，请检查 NAS 外网或代理"}
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return updateCheckResponse{Error: fmt.Sprintf("GitHub 返回 HTTP %d", res.StatusCode)}
	}
	var payload struct {
		TagName string `json:"tag_name"`
		HTMLURL string `json:"html_url"`
		Assets  []struct {
			Name string `json:"name"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(res.Body).Decode(&payload); err != nil {
		return updateCheckResponse{Error: "发布信息解析失败"}
	}
	resp := updateCheckResponse{
		Latest:     strings.TrimPrefix(payload.TagName, "v"),
		ReleaseURL: payload.HTMLURL,
	}
	for _, a := range payload.Assets {
		if strings.Contains(a.Name, "offline") && strings.HasSuffix(a.Name, ".tar.gz") {
			resp.OfflinePackage = a.Name
			break
		}
	}
	return resp
}

// compareVersions 按 vX.Y.Z 数值比较，返回 -1 / 0 / 1；无法解析的段按 0 处理。
func compareVersions(a, b string) int {
	pa := versionParts(a)
	pb := versionParts(b)
	for i := 0; i < 3; i++ {
		if pa[i] != pb[i] {
			if pa[i] > pb[i] {
				return 1
			}
			return -1
		}
	}
	return 0
}

func versionParts(v string) [3]int {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	var out [3]int
	segs := strings.SplitN(v, ".", 3)
	for i := 0; i < len(segs) && i < 3; i++ {
		num := segs[i]
		for j, ch := range num {
			if ch < '0' || ch > '9' {
				num = num[:j]
				break
			}
		}
		n, err := strconv.Atoi(num)
		if err != nil {
			n = 0
		}
		out[i] = n
	}
	return out
}
