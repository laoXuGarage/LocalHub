package approle

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/laoXuHome/LocalHub/internal/backup"
)

// handleAdminBackupOverview 返回 Backup 模块首屏状态，仅管理员可访问。
func (s *server) handleAdminBackupOverview(w http.ResponseWriter, r *http.Request) {
	if s.backup == nil {
		writeError(w, http.StatusServiceUnavailable, "backup_unavailable", "备份子系统不可用")
		return
	}
	ov, err := s.backup.Overview(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "backup_overview_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, ov)
}

// handleAdminBackupRuns 返回历史版本列表。失败与执行中记录也会列出，便于诊断。
func (s *server) handleAdminBackupRuns(w http.ResponseWriter, r *http.Request) {
	if s.backup == nil {
		writeError(w, http.StatusServiceUnavailable, "backup_unavailable", "备份子系统不可用")
		return
	}
	items, err := s.backup.History(r.Context(), 100)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "backup_history_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items": items,
		"total": len(items),
		"limit": 100,
	})
}

// handleAdminBackupSettings 读取或更新完整备份设置。目录必须位于允许数据根内。
func (s *server) handleAdminBackupSettings(w http.ResponseWriter, r *http.Request) {
	if s.backup == nil {
		writeError(w, http.StatusServiceUnavailable, "backup_unavailable", "备份子系统不可用")
		return
	}
	switch r.Method {
	case http.MethodGet:
		st, err := s.backup.Settings(r.Context())
		if err != nil {
			writeError(w, http.StatusInternalServerError, "backup_settings_failed", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, st)
	case http.MethodPut:
		var in backup.SettingsInput
		if !decodeJSON(w, r, &in) {
			return
		}
		st, err := s.backup.SaveSettings(r.Context(), in)
		if err != nil {
			if errors.Is(err, backup.ErrInvalidSettings) {
				writeError(w, http.StatusBadRequest, "invalid_backup_settings", err.Error())
				return
			}
			writeError(w, http.StatusInternalServerError, "backup_settings_failed", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, st)
	default:
		w.Header().Set("Allow", "GET, PUT")
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "只支持 GET/PUT")
	}
}

// handleAdminBackupRun 手动立即备份。返回 202 与执行中文档；进度通过 overview/history 轮询。
func (s *server) handleAdminBackupRun(w http.ResponseWriter, r *http.Request) {
	if s.backup == nil {
		writeError(w, http.StatusServiceUnavailable, "backup_unavailable", "备份子系统不可用")
		return
	}
	run, err := s.backup.Start(r.Context(), backup.TriggerManual)
	if err != nil {
		if errors.Is(err, backup.ErrBusy) {
			writeError(w, http.StatusConflict, "backup_busy", "已有备份正在执行，请稍后再试")
			return
		}
		writeError(w, http.StatusInternalServerError, "backup_start_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, run)
}

// handleAdminBackupWebDAV 读取或保存 WebDAV 配置，响应永远不含密码明文/密文。
func (s *server) handleAdminBackupWebDAV(w http.ResponseWriter, r *http.Request) {
	if s.backup == nil || s.backup.WebDAV == nil {
		writeError(w, http.StatusServiceUnavailable, "webdav_unavailable", "WebDAV 配置服务不可用")
		return
	}
	switch r.Method {
	case http.MethodGet:
		st, err := s.backup.WebDAV.Settings(r.Context())
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "webdav_unavailable", "WebDAV 配置服务不可用")
			return
		}
		writeJSON(w, http.StatusOK, st)
	case http.MethodPut:
		var in backup.WebDAVSettingsInput
		if !decodeJSON(w, r, &in) {
			return
		}
		st, err := s.backup.WebDAV.Save(r.Context(), in)
		if err != nil {
			if errors.Is(err, backup.ErrInvalidWebDAV) {
				writeError(w, http.StatusBadRequest, "invalid_webdav_settings", err.Error())
				return
			}
			if errors.Is(err, backup.ErrWebDAVUnavailable) {
				writeError(w, http.StatusServiceUnavailable, "webdav_unavailable", "WebDAV 配置服务不可用")
				return
			}
			writeError(w, http.StatusInternalServerError, "webdav_save_failed", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, st)
	default:
		w.Header().Set("Allow", "GET, PUT")
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "只支持 GET/PUT")
	}
}

// handleAdminBackupWebDAVTest 测试表单或已保存配置。连接失败仍返回 200，由 ok 字段区分。
func (s *server) handleAdminBackupWebDAVTest(w http.ResponseWriter, r *http.Request) {
	if s.backup == nil || s.backup.WebDAV == nil {
		writeError(w, http.StatusServiceUnavailable, "webdav_unavailable", "WebDAV 配置服务不可用")
		return
	}
	var in backup.WebDAVSettingsInput
	if !decodeJSON(w, r, &in) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	result, err := s.backup.WebDAV.Test(ctx, in)
	if err != nil {
		if errors.Is(err, backup.ErrInvalidWebDAV) {
			writeError(w, http.StatusBadRequest, "invalid_webdav_settings", err.Error())
			return
		}
		writeError(w, http.StatusServiceUnavailable, "webdav_test_unavailable", "WebDAV 连接测试暂时不可用")
		return
	}
	writeJSON(w, http.StatusOK, result)
}

// handleAdminBackupRemoteRetry 对单个失败版本重试；只使用已有本地文件。
func (s *server) handleAdminBackupRemoteRetry(w http.ResponseWriter, r *http.Request) {
	if s.backup == nil {
		writeError(w, http.StatusServiceUnavailable, "backup_unavailable", "备份子系统不可用")
		return
	}
	run, err := s.backup.RetryRemote(r.Context(), r.PathValue("id"))
	if err != nil {
		switch {
		case errors.Is(err, backup.ErrWebDAVDisabled):
			writeError(w, http.StatusConflict, "webdav_disabled", "WebDAV 未启用，不能上传")
		case errors.Is(err, backup.ErrRemoteBusy):
			writeError(w, http.StatusConflict, "remote_busy", "该备份正在上传，请稍后再试")
		case errors.Is(err, backup.ErrRemoteAlreadySuccess):
			writeError(w, http.StatusConflict, "remote_already_success", "该版本已上传成功，无需重试")
		case errors.Is(err, backup.ErrRunNotFound):
			writeError(w, http.StatusNotFound, "backup_run_not_found", "备份版本不存在")
		case errors.Is(err, backup.ErrBackupFileMissing):
			writeError(w, http.StatusNotFound, "backup_file_missing", "本地备份文件不存在，不能上传")
		case errors.Is(err, backup.ErrBackupIntegrity):
			writeError(w, http.StatusConflict, "backup_integrity_failed", "本地备份完整性校验失败，不能上传")
		case errors.Is(err, backup.ErrWebDAVUnavailable):
			writeError(w, http.StatusServiceUnavailable, "webdav_unavailable", "WebDAV 配置不可用")
		default:
			writeError(w, http.StatusInternalServerError, "remote_retry_failed", "远程重试启动失败")
		}
		return
	}
	writeJSON(w, http.StatusAccepted, run)
}

// handleAdminBackupRestorePreview 只读检查备份并生成恢复预览，不执行恢复、不写业务数据。
func (s *server) handleAdminBackupRestorePreview(w http.ResponseWriter, r *http.Request) {
	if s.backup == nil {
		writeError(w, http.StatusServiceUnavailable, "backup_unavailable", "备份子系统不可用")
		return
	}
	var in backup.RestorePreviewInput
	if !decodeJSON(w, r, &in) {
		return
	}
	scope := in.Scope
	if scope == "" {
		scope = backup.RestoreScopeAll
	}
	preview, err := s.backup.PreviewRestore(r.Context(), r.PathValue("id"), scope)
	if err != nil {
		switch {
		case errors.Is(err, backup.ErrRunNotFound):
			writeError(w, http.StatusNotFound, "backup_run_not_found", "备份版本不存在")
		case errors.Is(err, backup.ErrRestoreNotRestorable):
			writeError(w, http.StatusConflict, "backup_not_restorable", "只有成功的本地备份可以进入恢复预览")
		case errors.Is(err, backup.ErrRestoreBusy):
			writeError(w, http.StatusConflict, "restore_busy", "已有恢复预览正在检查，请稍后再试")
		case errors.Is(err, backup.ErrInvalidRestoreScope):
			writeError(w, http.StatusBadRequest, "invalid_restore_scope", "恢复内容选择不合法")
		default:
			writeError(w, http.StatusInternalServerError, "restore_preview_failed", "恢复预览检查异常")
		}
		return
	}
	writeJSON(w, http.StatusOK, preview)
}
