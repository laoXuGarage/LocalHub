import type {
  AuthStatus,
  BackupOverview,
  BackupRun,
  BackupRunsResponse,
  BackupSettings,
  BackupSettingsInput,
  Bookmark,
  BookmarkInput,
  BookmarksResponse,
  DockerBookmarkLinks,
  DockerContainersInfo,
  DockerStatusInfo,
  LayoutResponse,
  NetworkConfig,
  NetworkProbeRun,
  NetworkProbeStatus,
  NetworkProbeTargets,
  NetworkTargetInput,
  RestorePreview,
  RestoreScope,
  RestoreStartInput,
  RestoreTask,
  RestoreTasksResponse,
  SystemHealth,
  UpdateCheck,
  WebDAVSettings,
  WebDAVSettingsInput,
  WebDAVTestResult,
} from './types'

export class APIError extends Error {
  status: number
  code: string

  constructor(status: number, code: string, message: string) {
    super(message)
    this.name = 'APIError'
    this.status = status
    this.code = code
  }
}

async function parseError(response: Response): Promise<APIError> {
  let payload: { error?: string; message?: string } = {}
  try {
    payload = (await response.json()) as { error?: string; message?: string }
  } catch {
    /* 非 JSON 错误响应 */
  }
  return new APIError(response.status, payload.error || 'request_failed', payload.message || '请求失败')
}

async function getJSON<T>(path: string, signal?: AbortSignal): Promise<T> {
  const response = await fetch(path, { credentials: 'same-origin', cache: 'no-store', signal })
  if (!response.ok) throw await parseError(response)
  return (await response.json()) as T
}

async function sendJSON<T>(path: string, method: 'POST' | 'PUT' | 'PATCH' | 'DELETE', body?: unknown, signal?: AbortSignal): Promise<T> {
  const response = await fetch(path, {
    method,
    credentials: 'same-origin',
    headers: body === undefined ? undefined : { 'Content-Type': 'application/json' },
    body: body === undefined ? undefined : JSON.stringify(body),
    signal,
  })
  if (!response.ok) throw await parseError(response)
  return (await response.json()) as T
}

async function postJSON<T>(path: string, body: unknown, signal?: AbortSignal): Promise<T> {
  return sendJSON<T>(path, 'POST', body, signal)
}

export function loadAuth(signal?: AbortSignal): Promise<AuthStatus> {
  return getJSON<AuthStatus>('/api/auth/status', signal)
}

export function loadBookmarks(signal?: AbortSignal): Promise<BookmarksResponse> {
  return getJSON<BookmarksResponse>('/api/bookmarks', signal)
}

export function loadLayout(signal?: AbortSignal): Promise<LayoutResponse> {
  return getJSON<LayoutResponse>('/api/bookmarks/layout', signal)
}

export function login(username: string, password: string): Promise<Record<string, unknown>> {
  return postJSON('/api/auth/login', { username, password })
}

export function logout(): Promise<Record<string, unknown>> {
  return postJSON('/api/auth/logout', {})
}

export function changePassword(currentPassword: string, newPassword: string): Promise<Record<string, unknown>> {
  return postJSON('/api/auth/password', {
    current_password: currentPassword,
    new_password: newPassword,
  })
}

export function changeUsername(currentPassword: string, newUsername: string): Promise<Record<string, unknown>> {
  return postJSON('/api/auth/username', {
    current_password: currentPassword,
    new_username: newUsername,
  })
}

export function createBookmark(input: BookmarkInput): Promise<Bookmark> {
  return postJSON<Bookmark>('/api/admin/bookmarks', input)
}

export function updateBookmark(id: number, input: BookmarkInput): Promise<Bookmark> {
  return sendJSON<Bookmark>(`/api/admin/bookmarks/${id}`, 'PUT', input)
}

export function deleteBookmark(id: number): Promise<Record<string, unknown>> {
  return sendJSON(`/api/admin/bookmarks/${id}`, 'DELETE')
}

export function saveLayout(layout: LayoutResponse): Promise<LayoutResponse> {
  return sendJSON<LayoutResponse>('/api/admin/bookmarks/layout', 'PUT', layout)
}

export function uploadBookmarkIcon(id: number, file: File): Promise<Bookmark> {
  return fetch(`/api/admin/bookmarks/${id}/icon`, {
    method: 'PUT',
    credentials: 'same-origin',
    headers: { 'Content-Type': file.type || 'application/octet-stream' },
    body: file,
  }).then(async (response) => {
    if (!response.ok) throw await parseError(response)
    return (await response.json()) as Bookmark
  })
}

export function refreshFavicon(id: number): Promise<Bookmark | Record<string, unknown>> {
  return postJSON(`/api/admin/bookmarks/${id}/favicon`, {})
}

export function loadNetworkTargets(signal?: AbortSignal): Promise<NetworkConfig> {
  return getJSON<NetworkConfig>('/api/admin/network/targets', signal)
}

export function saveNetworkTargets(targets: NetworkTargetInput[]): Promise<NetworkConfig> {
  return sendJSON<NetworkConfig>('/api/admin/network/targets', 'PUT', { targets })
}

export function loadDockerStatus(signal?: AbortSignal): Promise<DockerStatusInfo> {
  return getJSON<DockerStatusInfo>('/api/admin/docker/status', signal)
}

export function loadDockerContainers(signal?: AbortSignal): Promise<DockerContainersInfo> {
  return getJSON<DockerContainersInfo>('/api/admin/docker/containers', signal)
}

export function loadDockerBookmarkLinks(signal?: AbortSignal): Promise<DockerBookmarkLinks> {
  return getJSON<DockerBookmarkLinks>('/api/admin/docker/bookmark-links', signal)
}

export function loadNetworkStatus(signal?: AbortSignal): Promise<NetworkProbeStatus> {
  return getJSON<NetworkProbeStatus>('/api/network/status', signal)
}

// P4.3 浏览器自动判断所需的最小启用目标；公开只读，不包含地址之外的管理配置。
export function loadNetworkProbeTargets(signal?: AbortSignal): Promise<NetworkProbeTargets> {
  return getJSON<NetworkProbeTargets>('/api/network/targets', signal)
}

export function loadNetworkResults(signal?: AbortSignal): Promise<NetworkProbeStatus> {
  return getJSON<NetworkProbeStatus>('/api/admin/network/results', signal)
}

export function triggerNetworkProbe(): Promise<NetworkProbeRun> {
  return postJSON<NetworkProbeRun>('/api/admin/network/probe', {})
}

export function loadNetworkProbeRun(id: string, signal?: AbortSignal): Promise<NetworkProbeRun> {
  return getJSON<NetworkProbeRun>(`/api/admin/network/probes/${encodeURIComponent(id)}`, signal)
}

// P6.1 本地备份：全部写操作由后端 requireAdmin 校验，前端只做入口收敛。
export function loadBackupOverview(signal?: AbortSignal): Promise<BackupOverview> {
  return getJSON<BackupOverview>('/api/admin/backup/overview', signal)
}

export function loadBackupRuns(signal?: AbortSignal): Promise<BackupRunsResponse> {
  return getJSON<BackupRunsResponse>('/api/admin/backup/runs', signal)
}

export function runBackup(): Promise<BackupRun> {
  return postJSON<BackupRun>('/api/admin/backup/run', {})
}

export function saveBackupSettings(input: BackupSettingsInput): Promise<BackupSettings> {
  return sendJSON<BackupSettings>('/api/admin/backup/settings', 'PUT', input)
}

// P6.2 WebDAV：密码只提交，读取配置永远不返回密码。
export function loadBackupWebDAV(signal?: AbortSignal): Promise<WebDAVSettings> {
  return getJSON<WebDAVSettings>('/api/admin/backup/webdav', signal)
}

export function saveBackupWebDAV(input: WebDAVSettingsInput): Promise<WebDAVSettings> {
  return sendJSON<WebDAVSettings>('/api/admin/backup/webdav', 'PUT', input)
}

export function testBackupWebDAV(input: WebDAVSettingsInput): Promise<WebDAVTestResult> {
  return postJSON<WebDAVTestResult>('/api/admin/backup/webdav/test', input)
}

export function retryBackupRemote(id: string): Promise<BackupRun> {
  return postJSON<BackupRun>(`/api/admin/backup/runs/${encodeURIComponent(id)}/remote-retry`, {})
}

// P6.3.1 恢复预览只读检查，不写业务数据。
export function previewBackupRestore(id: string, scope: RestoreScope): Promise<RestorePreview> {
  return postJSON<RestorePreview>(`/api/admin/backup/runs/${encodeURIComponent(id)}/restore-preview`, { scope })
}

// P6.3.2 真实恢复：启动、轮询和刷新后查询都走后端 requireAdmin。
export function startBackupRestore(id: string, input: RestoreStartInput): Promise<RestoreTask> {
  return postJSON<RestoreTask>(`/api/admin/backup/runs/${encodeURIComponent(id)}/restore`, input)
}

export function loadBackupRestoreTasks(signal?: AbortSignal): Promise<RestoreTasksResponse> {
  return getJSON<RestoreTasksResponse>('/api/admin/backup/restores', signal)
}

export function loadBackupRestoreTask(id: string, signal?: AbortSignal): Promise<RestoreTask> {
  return getJSON<RestoreTask>(`/api/admin/backup/restores/${encodeURIComponent(id)}`, signal)
}

// P7 系统状态：/health 是公开只读接口；降级时返回 503，但响应体仍可用于展示。
export function checkUpdate(signal?: AbortSignal): Promise<UpdateCheck> {
  return getJSON<UpdateCheck>('/api/update/check', signal)
}

export async function loadSystemHealth(signal?: AbortSignal): Promise<SystemHealth> {
  const response = await fetch('/health', { credentials: 'same-origin', cache: 'no-store', signal })
  let payload: SystemHealth | null = null
  try {
    payload = (await response.json()) as SystemHealth
  } catch {
    throw new APIError(response.status, 'health_parse_failed', '系统状态响应无法解析')
  }
  if (!payload || typeof payload.version !== 'string') {
    throw new APIError(response.status, 'health_invalid', '系统状态响应缺少版本信息')
  }
  return payload
}
