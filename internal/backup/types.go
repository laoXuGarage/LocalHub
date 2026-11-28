package backup

import "errors"

// ErrBusy 表示已有备份正在执行。手动与自动备份共用同一把进程内锁。
var ErrBusy = errors.New("backup already running")

// ErrInvalidSettings 表示备份设置不合法（目录、计划或保留数量）。
var ErrInvalidSettings = errors.New("invalid backup settings")

// Status 是备份版本状态。running 表示执行中，success/failed 是终态。
type Status string

const (
	StatusRunning Status = "running"
	StatusSuccess Status = "success"
	StatusFailed  Status = "failed"
)

// Trigger 是备份触发方式。手动和自动最终走同一个执行器。
type Trigger string

const (
	TriggerManual   Trigger = "manual"
	TriggerDaily    Trigger = "daily"
	TriggerWeekly   Trigger = "weekly"
	TriggerInterval Trigger = "interval"
)

// ScheduleMode 是自动计划类型；manual 表示只允许手动备份。
type ScheduleMode string

const (
	ModeDaily    ScheduleMode = "daily"
	ModeWeekly   ScheduleMode = "weekly"
	ModeInterval ScheduleMode = "interval"
	ModeManual   ScheduleMode = "manual"
)

// Settings 是持久化的本地备份设置。备份目录、计划与保留策略均保存在数据库。
type Settings struct {
	BackupDir       string       `json:"backup_dir"`
	Retention       int          `json:"retention"`
	ScheduleMode    ScheduleMode `json:"schedule_mode"`
	ScheduleTime    string       `json:"schedule_time"`
	ScheduleWeekday int          `json:"schedule_weekday"`
	IntervalMinutes int          `json:"interval_minutes"`
	LastAutoAt      string       `json:"last_auto_at,omitempty"`
	UpdatedAt       string       `json:"updated_at"`
}

// SettingsInput 是管理界面提交的完整设置。所有字段都会校验，不接受未知字段。
type SettingsInput struct {
	BackupDir       string       `json:"backup_dir"`
	Retention       int          `json:"retention"`
	ScheduleMode    ScheduleMode `json:"schedule_mode"`
	ScheduleTime    string       `json:"schedule_time"`
	ScheduleWeekday int          `json:"schedule_weekday"`
	IntervalMinutes int          `json:"interval_minutes"`
}

// Run 是一次备份执行记录，也是备份版本元数据。
type Run struct {
	ID            string  `json:"id"`
	Status        Status  `json:"status"`
	Trigger       Trigger `json:"trigger"`
	StartedAt     string  `json:"started_at"`
	FinishedAt    string  `json:"finished_at,omitempty"`
	FileName      string  `json:"file_name,omitempty"`
	SizeBytes     int64   `json:"size_bytes"`
	SHA256        string  `json:"sha256,omitempty"`
	SchemaVersion int     `json:"schema_version"`
	AppVersion    string  `json:"app_version,omitempty"`
	Error         string  `json:"error,omitempty"`
}

// DirectoryStatus 是当前备份目录的可写状态。路径来自设置，不是写死的宿主机路径。
type DirectoryStatus struct {
	Path     string `json:"path"`
	Exists   bool   `json:"exists"`
	Writable bool   `json:"writable"`
	Error    string `json:"error,omitempty"`
}

// Overview 是 Backup 模块首屏数据。不包含密码、会话或任何密钥。
type Overview struct {
	Settings     Settings        `json:"settings"`
	Directory    DirectoryStatus `json:"directory"`
	LastRun      *Run            `json:"last_run,omitempty"`
	Running      *Run            `json:"running,omitempty"`
	NextRunAt    string          `json:"next_run_at,omitempty"`
	Timezone     string          `json:"timezone"`
	SuccessCount int             `json:"success_count"`
	FailedCount  int             `json:"failed_count"`
	HistoryLimit int             `json:"history_limit"`
	BackupFormat string          `json:"backup_format"`
}
