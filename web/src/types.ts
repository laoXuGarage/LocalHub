export type Role = 'guest' | 'admin'

export type AuthStatus = {
  authenticated: boolean
  role: Role
  needs_setup: boolean
  username?: string
  session_expires_at?: string
  session_ttl_seconds?: number
  error?: string
}

export type Bookmark = {
  id: number
  name: string
  lan_url: string
  wan_url: string
  description: string
  icon_type: string
  icon_value: string
  icon_url?: string
  icon_mime?: string
  has_icon: boolean
  enabled: boolean
  visibility: string
  effective_visibility: string
  open_mode: string
  docker_container?: string
  folder_path: string[]
  sort_order: number
}

export type BookmarksResponse = {
  items: Bookmark[]
  total: number
  role: Role
}

export type ThemeMode = 'auto' | 'light' | 'dark'
export type ResolvedTheme = 'light' | 'dark'

export type CardSize = 'large' | 'medium' | 'small'
export type LayoutDevice = 'desktop' | 'mobile'

export type LayoutItem = {
  id: number
  position?: number
  size: CardSize
}

export type LayoutResponse = {
  desktop: LayoutItem[]
  mobile: LayoutItem[]
}

export type BookmarkInput = {
  name?: string
  lan_url?: string
  wan_url?: string
  description?: string
  icon_type?: string
  icon_value?: string
  enabled?: boolean
  visibility?: string
  open_mode?: string
  docker_container?: string
  folder_path?: string[]
  sort_order?: number
}

export type NetworkMode = 'auto' | 'lan' | 'wan'
export type NetworkTargetKey = 'router' | 'bypass_router' | 'nas'

export type NetworkTarget = {
  key: NetworkTargetKey
  label: string
  address: string
  enabled: boolean
}

export type NetworkConfig = {
  targets: NetworkTarget[]
  updated_at?: string
}

// 浏览器自动判断只获取启用目标的最小信息，不包含标签、禁用项或任何失败详情。
export type NetworkProbeTarget = Pick<NetworkTarget, 'key' | 'address'>

export type NetworkProbeTargets = {
  targets: NetworkProbeTarget[]
}

export type AutoNetworkStatus = 'lan' | 'wan' | 'unknown'

export type NetworkTargetInput = Pick<NetworkTarget, 'key' | 'address' | 'enabled'>

export type NetworkProbeState =
  | 'success'
  | 'http_error'
  | 'timeout'
  | 'connection_failed'
  | 'probe_error'
  | 'not_probed'
  | 'disabled'

export type NetworkProbeResult = {
  key: NetworkTargetKey
  label: string
  address?: string
  enabled: boolean
  status: NetworkProbeState
  http_status: number
  latency_ms: number
  checked_at?: string
  failure_reason?: string
}

export type NetworkProbeStatus = {
  targets: NetworkProbeResult[]
  updated_at?: string
}

export type NetworkProbeRun = {
  id: string
  status: 'running' | 'completed'
  started_at: string
  finished_at?: string
  results: NetworkProbeResult[]
}

// P5.1 Docker 只读连接状态。仅包含脱敏状态，不包含连接地址或 Socket 路径。
export type DockerConnectionStatus =
  | 'connected'
  | 'not_connected'
  | 'connection_failed'
  | 'permission_denied'
  | 'service_unavailable'
  | 'unknown'

export type DockerStatusInfo = {
  status: DockerConnectionStatus
  api_version?: string
  checked_at: string
  message: string
  read_only: boolean
}

// P5.2 容器自动发现。Labels 仅作为普通数据保留，不参与 UI 执行。
export type DockerContainerStatus = 'running' | 'stopped' | 'error' | 'unknown'

export type DockerContainerInfo = {
  id: string
  name: string
  image: string
  status: DockerContainerStatus
  created_at?: string
  started_at?: string
  ports: string[]
  labels: Record<string, string>
}

export type DockerContainerCounts = {
  total: number
  running: number
  stopped: number
  error: number
  unknown: number
}

export type DockerContainersInfo = {
  status: DockerConnectionStatus
  checked_at: string
  message: string
  read_only: boolean
  refresh_interval_seconds: number
  containers: DockerContainerInfo[]
  counts: DockerContainerCounts
  skipped?: number
  truncated?: boolean
}

export type DockerBookmarkRef = { id: number; name: string }
export type DockerContainerLink = {
  id: string
  name: string
  status: DockerContainerStatus
  bookmarks: DockerBookmarkRef[]
}
export type DockerMissingLink = {
  bookmark_id: number
  bookmark_name: string
  container_id: string
}
export type DockerBookmarkLinks = {
  status: DockerConnectionStatus
  checked_at: string
  message: string
  read_only: boolean
  containers: DockerContainerLink[]
  missing: DockerMissingLink[]
  unlinked: number
}

// P6.1 本地备份。状态与版本信息来自 backup_runs；不包含密码或会话。
export type BackupStatus = 'running' | 'success' | 'failed'
export type BackupTrigger = 'manual' | 'daily' | 'weekly' | 'interval'
export type BackupScheduleMode = BackupTrigger | 'manual'

export type BackupSettings = {
  backup_dir: string
  retention: number
  schedule_mode: BackupScheduleMode
  schedule_time: string
  schedule_weekday: number
  interval_minutes: number
  last_auto_at?: string
  updated_at: string
}

export type RemoteStatus = '' | 'not_configured' | 'pending' | 'uploading' | 'success' | 'failed'

export type BackupRun = {
  id: string
  status: BackupStatus
  trigger: BackupTrigger
  started_at: string
  finished_at?: string
  file_name?: string
  size_bytes: number
  sha256?: string
  schema_version: number
  app_version?: string
  error?: string
  remote_status?: RemoteStatus
  remote_path?: string
  remote_started_at?: string
  remote_finished_at?: string
  remote_size_bytes?: number
  remote_sha256?: string
  remote_error?: string
  remote_attempt_at?: string
  remote_attempts?: number
}

export type WebDAVState = 'disabled' | 'incomplete' | 'untested' | 'connected' | 'failed' | 'unavailable'

export type WebDAVSettings = {
  enabled: boolean
  url: string
  username: string
  remote_dir: string
  password_set: boolean
  state: WebDAVState
  last_test_at?: string
  last_test_ok: boolean
  last_test_error?: string
  updated_at: string
}

export type WebDAVSettingsInput = {
  enabled: boolean
  url: string
  username: string
  password: string
  clear_password?: boolean
  remote_dir: string
}

export type WebDAVTestResult = {
  ok: boolean
  state: WebDAVState
  message: string
  tested_at: string
}

export type BackupDirectoryStatus = {
  path: string
  exists: boolean
  writable: boolean
  error?: string
}

export type BackupOverview = {
  settings: BackupSettings
  directory: BackupDirectoryStatus
  webdav: WebDAVSettings
  last_run?: BackupRun
  running?: BackupRun
  next_run_at?: string
  timezone: string
  success_count: number
  failed_count: number
  history_limit: number
  backup_format: string
}

export type BackupRunsResponse = {
  items: BackupRun[]
  total: number
  limit: number
}

export type BackupSettingsInput = Pick<
  BackupSettings,
  'backup_dir' | 'retention' | 'schedule_mode' | 'schedule_time' | 'schedule_weekday' | 'interval_minutes'
>

export type RestoreScope = 'all' | 'bookmarks_layouts' | 'icons' | 'config'
export type RestoreState = 'idle' | 'inspecting' | 'ready' | 'incompatible' | 'corrupted' | 'failed'
export type RestoreCompatibility = 'compatible' | 'upgradeable' | 'incompatible' | 'corrupted'

export type RestoreCheck = {
  key: string
  label: string
  status: 'pass' | 'fail'
  detail: string
}

export type RestoreContent = {
  key: string
  label: string
  available: boolean
  count: number
  detail: string
  requires?: string[]
  independent: boolean
}

export type RestoreExcluded = {
  key: string
  label: string
  reason: string
}

export type RestoreLayouts = {
  desktop: number
  mobile: number
  total: number
}

export type RestorePreview = {
  state: RestoreState
  scope: RestoreScope
  run_id: string
  file_name: string
  backup_time: string
  size_bytes: number
  sha256: string
  sha256_ok: boolean
  archive_ok: boolean
  database_ok: boolean
  format: string
  schema_version: number
  current_schema_version: number
  compatibility: RestoreCompatibility
  bookmark_count: number
  icon_count: number
  layouts: RestoreLayouts
  content: RestoreContent[]
  requested: string[]
  selected: string[]
  excluded: RestoreExcluded[]
  checks: RestoreCheck[]
  message: string
  inspected_at: string
}

// P6.3.2 真实恢复任务。状态由后端持久化，刷新后按任务 ID 查询。
export type RestoreTaskState =
  | 'idle'
  | 'validating'
  | 'snapshotting'
  | 'ready'
  | 'restoring'
  | 'verifying'
  | 'rolling_back'
  | 'succeeded'
  | 'failed'
  | 'rollback_failed'

export type RestoreRollbackStatus = '' | 'not_needed' | 'success' | 'failed'

export type RestoreTaskSnapshot = {
  id: string
  task_id: string
  state: string
  created_at: string
  verified_at?: string
  size_bytes: number
  sha256?: string
  file_count: number
  error?: string
}

export type RestoreTask = {
  id: string
  backup_run_id: string
  scope: RestoreScope
  state: RestoreTaskState
  requested: string[]
  selected: string[]
  current_step: string
  error?: string
  rollback_status?: RestoreRollbackStatus
  rollback_error?: string
  snapshot_id?: string
  started_at: string
  finished_at?: string
  created_at: string
  snapshot?: RestoreTaskSnapshot
}

export type RestoreTasksResponse = {
  items: RestoreTask[]
  total: number
  limit: number
}

export type RestoreStartInput = {
  scope: RestoreScope
  confirm: true
  expected_sha256: string
}

// P7 系统状态直接读取 /health，保留服务降级时的 503 响应体。
export type SystemHealth = {
  status: 'ok' | 'degraded' | string
  version: string
  commit: string
  build_time: string
  uptime_seconds: number
  tz: string
  database: {
    status: string
    path: string
    schema_version: number
    error?: string
  }
  data: {
    path: string
    allowed_root: string
    writable: boolean
    last_check: string
    error?: string
  }
  process: {
    role: string
    pid: number
    uid: number
    gid: number
    is_root: boolean
  }
}

export type UpdateCheck = {
  current: string
  latest: string
  has_update: boolean
  release_url: string
  offline_package: string
  checked_at: string
  error?: string
}
