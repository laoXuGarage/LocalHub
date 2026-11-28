package backup

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/laoXuHome/LocalHub/internal/buildinfo"
	"github.com/laoXuHome/LocalHub/internal/db"
)

const (
	backupFormat    = "localhub-backup-v1"
	manifestName    = "manifest.json"
	databaseName    = "database/localhub.db"
	secretsNote     = "管理员密码仅以 bcrypt 哈希保存；sessions 与 login_attempts 已从数据库快照删除。"
	archiveFileMode = 0o600
)

type archiveFile struct {
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

type archiveManifest struct {
	Format         string        `json:"format"`
	VersionID      string        `json:"version_id"`
	FileName       string        `json:"file_name"`
	CreatedAt      string        `json:"created_at"`
	Trigger        Trigger       `json:"trigger"`
	AppVersion     string        `json:"app_version"`
	Commit         string        `json:"commit"`
	SchemaVersion  int           `json:"schema_version"`
	Database       archiveFile   `json:"database"`
	Icons          []archiveFile `json:"icons"`
	ExcludedTables []string      `json:"excluded_tables"`
	Note           string        `json:"note"`
	TotalBytes     int64         `json:"total_bytes"`
}

type iconEntry struct {
	name string
	data []byte
	rec  archiveFile
}

func hashBytes(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func hashFile(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

// writeBackupArchive 在数据库在线时生成一致性快照，并写入临时归档。
// 返回的 manifest 可用于记录版本；归档完成后由 verifyBackupArchive 再校验。
func writeBackupArchive(ctx context.Context, database *db.DB, dataDir, partialPath, versionID string, trigger Trigger, started time.Time) (archiveManifest, error) {
	dir := filepath.Dir(partialPath)
	snapshot := filepath.Join(dir, ".snapshot-"+versionID+".db")
	_ = os.Remove(snapshot)
	defer func() {
		_ = os.Remove(snapshot)
		_ = os.Remove(snapshot + "-wal")
		_ = os.Remove(snapshot + "-shm")
	}()

	if err := ctx.Err(); err != nil {
		return archiveManifest{}, err
	}
	// VACUUM INTO 读取已提交的一致快照，不会直接复制正在写入的 WAL 文件。
	vacuum := fmt.Sprintf("VACUUM INTO '%s'", strings.ReplaceAll(snapshot, "'", "''"))
	if _, err := database.SQL.ExecContext(ctx, vacuum); err != nil {
		return archiveManifest{}, fmt.Errorf("生成数据库一致快照失败：%w", err)
	}
	if err := sanitizeSnapshot(ctx, snapshot); err != nil {
		return archiveManifest{}, err
	}
	dbHash, dbSize, err := hashFile(snapshot)
	if err != nil {
		return archiveManifest{}, fmt.Errorf("读取数据库快照失败：%w", err)
	}
	dbBytes, err := os.ReadFile(snapshot)
	if err != nil {
		return archiveManifest{}, fmt.Errorf("读取数据库快照失败：%w", err)
	}
	schemaVersion, err := snapshotSchemaVersion(snapshot)
	if err != nil {
		return archiveManifest{}, err
	}
	icons, err := collectIcons(dataDir)
	if err != nil {
		return archiveManifest{}, err
	}

	created := time.Now().UTC()
	m := archiveManifest{
		Format:         backupFormat,
		VersionID:      versionID,
		FileName:       backupFileName(versionID),
		CreatedAt:      created.Format(time.RFC3339),
		Trigger:        trigger,
		AppVersion:     buildinfo.Version,
		Commit:         buildinfo.Commit,
		SchemaVersion:  schemaVersion,
		Database:       archiveFile{Path: databaseName, Size: dbSize, SHA256: dbHash},
		Icons:          make([]archiveFile, 0, len(icons)),
		ExcludedTables: []string{"sessions", "login_attempts"},
		Note:           secretsNote,
		TotalBytes:     dbSize,
	}
	for _, ic := range icons {
		m.Icons = append(m.Icons, ic.rec)
		m.TotalBytes += ic.rec.Size
	}
	mb, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return archiveManifest{}, fmt.Errorf("编码备份清单失败：%w", err)
	}

	f, err := os.OpenFile(partialPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, archiveFileMode)
	if err != nil {
		return archiveManifest{}, fmt.Errorf("创建备份临时文件失败：%w", err)
	}
	defer f.Close()
	gz := gzip.NewWriter(f)
	gz.Name = manifestName
	gz.ModTime = created
	tw := tar.NewWriter(gz)
	fail := func(err error) (archiveManifest, error) {
		_ = tw.Close()
		_ = gz.Close()
		return archiveManifest{}, err
	}
	if err := writeTarBytes(tw, manifestName, mb, 0o600, started); err != nil {
		return fail(fmt.Errorf("写入备份清单失败：%w", err))
	}
	if err := writeTarBytes(tw, databaseName, dbBytes, 0o600, started); err != nil {
		return fail(fmt.Errorf("写入数据库快照失败：%w", err))
	}
	for _, ic := range icons {
		if err := writeTarBytes(tw, ic.name, ic.data, 0o644, started); err != nil {
			return fail(fmt.Errorf("写入图标 %s 失败：%w", ic.name, err))
		}
	}
	if err := tw.Close(); err != nil {
		_ = gz.Close()
		return archiveManifest{}, fmt.Errorf("关闭备份归档失败：%w", err)
	}
	if err := gz.Close(); err != nil {
		return archiveManifest{}, fmt.Errorf("关闭备份压缩流失败：%w", err)
	}
	if err := f.Sync(); err != nil {
		return archiveManifest{}, fmt.Errorf("同步备份文件失败：%w", err)
	}
	if err := f.Close(); err != nil {
		return archiveManifest{}, fmt.Errorf("关闭备份文件失败：%w", err)
	}
	return m, nil
}

func writeTarBytes(tw *tar.Writer, name string, data []byte, mode int64, mod time.Time) error {
	h := &tar.Header{
		Name:    filepath.ToSlash(name),
		Mode:    mode,
		Size:    int64(len(data)),
		ModTime: mod,
		Format:  tar.FormatPAX,
	}
	if err := tw.WriteHeader(h); err != nil {
		return err
	}
	_, err := tw.Write(data)
	return err
}

func sanitizeSnapshot(ctx context.Context, path string) error {
	dsn := "file:" + path + "?_pragma=journal_mode(DELETE)&_pragma=busy_timeout(5000)"
	s, err := sql.Open("sqlite", dsn)
	if err != nil {
		return fmt.Errorf("打开数据库快照失败：%w", err)
	}
	defer s.Close()
	s.SetMaxOpenConns(1)
	if err := s.PingContext(ctx); err != nil {
		return fmt.Errorf("连接数据库快照失败：%w", err)
	}
	for _, q := range []string{
		"PRAGMA secure_delete=ON",
		"DELETE FROM sessions",
		"DELETE FROM login_attempts",
		"VACUUM",
	} {
		if _, err := s.ExecContext(ctx, q); err != nil {
			return fmt.Errorf("清理数据库快照失败：%w", err)
		}
	}
	var integrity string
	if err := s.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&integrity); err != nil {
		return fmt.Errorf("校验数据库快照失败：%w", err)
	}
	if strings.TrimSpace(integrity) != "ok" {
		return fmt.Errorf("数据库快照完整性校验未通过：%s", integrity)
	}
	return nil
}

func snapshotSchemaVersion(path string) (int, error) {
	s, err := sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(5000)")
	if err != nil {
		return 0, fmt.Errorf("打开数据库快照失败：%w", err)
	}
	defer s.Close()
	s.SetMaxOpenConns(1)
	var version int
	if err := s.QueryRow(`SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&version); err != nil {
		return 0, fmt.Errorf("读取快照迁移版本失败：%w", err)
	}
	return version, nil
}

func collectIcons(dataDir string) ([]iconEntry, error) {
	dir := filepath.Join(dataDir, "icons")
	if _, err := os.Stat(dir); err != nil {
		if os.IsNotExist(err) {
			return []iconEntry{}, nil
		}
		return nil, fmt.Errorf("读取图标目录失败：%w", err)
	}
	var out []iconEntry
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 || !d.Type().IsRegular() {
			return nil
		}
		base := d.Name()
		if strings.HasPrefix(base, ".") || strings.HasSuffix(base, ".tmp") {
			return nil
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		if rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
			return fmt.Errorf("图标路径越界：%s", rel)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return fmt.Errorf("读取图标 %s 失败：%w", rel, err)
		}
		name := "icons/" + filepath.ToSlash(rel)
		out = append(out, iconEntry{
			name: name,
			data: b,
			rec:  archiveFile{Path: name, Size: int64(len(b)), SHA256: hashBytes(b)},
		})
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("打包图标失败：%w", err)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].name < out[j].name })
	return out, nil
}

// verifyBackupArchive 解压读取整个归档，核对 tar 可读性、gzip CRC、每个条目的 SHA-256 与清单。
func verifyBackupArchive(path, versionID string) (archiveManifest, error) {
	f, err := os.Open(path)
	if err != nil {
		return archiveManifest{}, fmt.Errorf("打开备份归档失败：%w", err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return archiveManifest{}, fmt.Errorf("备份归档不是合法 gzip：%w", err)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	var manifest archiveManifest
	var haveManifest bool
	expected := map[string]archiveFile{}
	seen := map[string]bool{}
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return archiveManifest{}, fmt.Errorf("读取备份归档失败：%w", err)
		}
		name := filepath.ToSlash(strings.TrimPrefix(h.Name, "./"))
		if name == "" || filepath.IsAbs(name) || strings.HasPrefix(name, "../") || strings.Contains(name, "/../") {
			return archiveManifest{}, fmt.Errorf("备份归档包含非法路径：%q", h.Name)
		}
		if h.Typeflag != tar.TypeReg {
			return archiveManifest{}, fmt.Errorf("备份归档包含非普通文件：%q", h.Name)
		}
		if name == manifestName && !haveManifest {
			b, err := io.ReadAll(io.LimitReader(tr, 2<<20))
			if err != nil {
				return archiveManifest{}, fmt.Errorf("读取备份清单失败：%w", err)
			}
			if err := json.Unmarshal(b, &manifest); err != nil {
				return archiveManifest{}, fmt.Errorf("解析备份清单失败：%w", err)
			}
			if manifest.Format != backupFormat || manifest.VersionID != versionID {
				return archiveManifest{}, fmt.Errorf("备份清单格式或版本标识不匹配")
			}
			haveManifest = true
			expected[manifest.Database.Path] = manifest.Database
			for _, ic := range manifest.Icons {
				expected[ic.Path] = ic
			}
			seen[name] = true
			continue
		}
		if !haveManifest {
			return archiveManifest{}, fmt.Errorf("备份清单不是首个条目")
		}
		want, ok := expected[name]
		if !ok {
			return archiveManifest{}, fmt.Errorf("备份归档包含清单外条目：%q", name)
		}
		hsh := sha256.New()
		n, err := io.Copy(hsh, tr)
		if err != nil {
			return archiveManifest{}, fmt.Errorf("读取归档条目 %s 失败：%w", name, err)
		}
		if n != want.Size {
			return archiveManifest{}, fmt.Errorf("归档条目 %s 大小不一致", name)
		}
		if hex.EncodeToString(hsh.Sum(nil)) != want.SHA256 {
			return archiveManifest{}, fmt.Errorf("归档条目 %s 哈希不一致", name)
		}
		seen[name] = true
	}
	if !haveManifest {
		return archiveManifest{}, fmt.Errorf("备份归档缺少清单")
	}
	for p := range expected {
		if !seen[p] {
			return archiveManifest{}, fmt.Errorf("备份归档缺少条目 %q", p)
		}
	}
	return manifest, nil
}

// 读取用于测试与证据展示的清单文本，不包含数据库内容。
func readManifestForCheck(path string) (archiveManifest, error) {
	f, err := os.Open(path)
	if err != nil {
		return archiveManifest{}, err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return archiveManifest{}, err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	h, err := tr.Next()
	if err != nil {
		return archiveManifest{}, err
	}
	if filepath.ToSlash(h.Name) != manifestName {
		return archiveManifest{}, fmt.Errorf("首个条目不是 manifest.json")
	}
	var m archiveManifest
	if err := json.NewDecoder(io.LimitReader(tr, 2<<20)).Decode(&m); err != nil {
		return archiveManifest{}, err
	}
	return m, nil
}
