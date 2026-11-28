package backup

import "errors"

// ErrBusy 表示已有备份正在执行。手动与自动备份共用同一把进程内锁。
var ErrBusy = errors.New("backup already running")

// ErrInvalidSettings 表示备份设置不合法（目录、计划或保留数量）。
var ErrInvalidSettings = errors.New("invalid backup settings")
var (
	// ErrInvalidWebDAV 表示 WebDAV 配置缺失或地址不安全。
	ErrInvalidWebDAV = errors.New("invalid webdav settings")
	// ErrWebDAVDisabled 表示 WebDAV 未启用，不能发起远程操作。
	ErrWebDAVDisabled = errors.New("webdav disabled")
	// ErrWebDAVUnavailable 表示 WebDAV 密钥或服务初始化失败。
	ErrWebDAVUnavailable = errors.New("webdav unavailable")
	// ErrRemoteBusy 表示已有远程上传正在执行。
	ErrRemoteBusy = errors.New("remote upload already running")
	// ErrRemoteAlreadySuccess 表示该版本已经上传成功。
	ErrRemoteAlreadySuccess = errors.New("remote already uploaded")
	// ErrRunNotFound 表示备份版本不存在。
	ErrRunNotFound = errors.New("backup run not found")
	// ErrBackupFileMissing 表示本地备份文件不存在。
	ErrBackupFileMissing = errors.New("backup file missing")
	// ErrBackupIntegrity 表示本地归档或运行元数据校验失败。
	ErrBackupIntegrity = errors.New("backup integrity check failed")
)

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

// RemoteStatus 是单个本地版本的独立远程同步状态。
// 空字符串只用于本地失败或旧版本：本地失败不会启动上传，也不伪造远程状态。
type RemoteStatus string

const (
	RemoteNotConfigured RemoteStatus = "not_configured"
	RemotePending       RemoteStatus = "pending"
	RemoteUploading     RemoteStatus = "uploading"
	RemoteSuccess       RemoteStatus = "success"
	RemoteFailed        RemoteStatus = "failed"
)

// Run 是一次备份执行记录，也是备份版本元数据。
// 本地状态与远程状态分列保存，远程失败不会覆盖本地 success。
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

	RemoteStatus     RemoteStatus `json:"remote_status,omitempty"`
	RemotePath       string       `json:"remote_path,omitempty"`
	RemoteStartedAt  string       `json:"remote_started_at,omitempty"`
	RemoteFinishedAt string       `json:"remote_finished_at,omitempty"`
	RemoteSizeBytes  int64        `json:"remote_size_bytes"`
	RemoteSHA256     string       `json:"remote_sha256,omitempty"`
	RemoteError      string       `json:"remote_error,omitempty"`
	RemoteAttemptAt  string       `json:"remote_attempt_at,omitempty"`
	RemoteAttempts   int          `json:"remote_attempts"`
}

// WebDAVState 是界面显示的当前连接状态，不包含任何密码或认证头。
type WebDAVState string

const (
	WebDAVDisabled    WebDAVState = "disabled"
	WebDAVIncomplete  WebDAVState = "incomplete"
	WebDAVUntested    WebDAVState = "untested"
	WebDAVConnected   WebDAVState = "connected"
	WebDAVFailed      WebDAVState = "failed"
	WebDAVUnavailable WebDAVState = "unavailable"
)

// WebDAVSettings 是管理接口可返回的 WebDAV 配置。
// 密码只返回 password_set 标记，绝不返回明文或密文。
type WebDAVSettings struct {
	Enabled       bool        `json:"enabled"`
	URL           string      `json:"url"`
	Username      string      `json:"username"`
	RemoteDir     string      `json:"remote_dir"`
	PasswordSet   bool        `json:"password_set"`
	State         WebDAVState `json:"state"`
	LastTestAt    string      `json:"last_test_at,omitempty"`
	LastTestOK    bool        `json:"last_test_ok"`
	LastTestError string      `json:"last_test_error,omitempty"`
	UpdatedAt     string      `json:"updated_at"`
}

// WebDAVSettingsInput 是管理员提交的完整 WebDAV 配置。
// Password 为空表示保留原密码；ClearPassword 用于显式清除凭据。
type WebDAVSettingsInput struct {
	Enabled       bool   `json:"enabled"`
	URL           string `json:"url"`
	Username      string `json:"username"`
	Password      string `json:"password"`
	ClearPassword bool   `json:"clear_password"`
	RemoteDir     string `json:"remote_dir"`
}

// WebDAVTestResult 是连接测试的结果。失败也是正常测试结果，不暴露密码。
type WebDAVTestResult struct {
	OK       bool        `json:"ok"`
	State    WebDAVState `json:"state"`
	Message  string      `json:"message"`
	TestedAt string      `json:"tested_at"`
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
	WebDAV       WebDAVSettings  `json:"webdav"`
	LastRun      *Run            `json:"last_run,omitempty"`
	Running      *Run            `json:"running,omitempty"`
	NextRunAt    string          `json:"next_run_at,omitempty"`
	Timezone     string          `json:"timezone"`
	SuccessCount int             `json:"success_count"`
	FailedCount  int             `json:"failed_count"`
	HistoryLimit int             `json:"history_limit"`
	BackupFormat string          `json:"backup_format"`
}
