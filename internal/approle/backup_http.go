package approle

import (
	"errors"
	"net/http"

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
