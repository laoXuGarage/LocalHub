import type {
  BackupRun,
  BackupScheduleMode,
  BackupStatus,
  BackupTrigger,
  RemoteStatus,
  RestoreCompatibility,
  RestoreContent,
  RestoreScope,
  RestoreState,
  WebDAVState,
} from './types'

export type BackupTone = 'ok' | 'warn' | 'danger' | 'running' | 'muted'

export function backupStatusLabel(status: BackupStatus): string {
  if (status === 'running') return '执行中'
  if (status === 'success') return '成功'
  return '失败'
}

export function backupStatusTone(status: BackupStatus): BackupTone {
  if (status === 'running') return 'running'
  if (status === 'success') return 'ok'
  return 'danger'
}

export function backupTriggerLabel(trigger: BackupTrigger): string {
  switch (trigger) {
    case 'manual':
      return '手动'
    case 'daily':
      return '每日计划'
    case 'weekly':
      return '每周计划'
    case 'interval':
      return '间隔计划'
    default:
      return trigger
  }
}

export function scheduleModeLabel(mode: BackupScheduleMode): string {
  switch (mode) {
    case 'daily':
      return '每天'
    case 'weekly':
      return '每周'
    case 'interval':
      return '自定义间隔'
    case 'manual':
      return '仅手动'
    default:
      return mode
  }
}

export function scheduleSummary(mode: BackupScheduleMode, time: string, weekday: number, intervalMinutes: number): string {
  if (mode === 'daily') return `每天 ${time}`
  if (mode === 'weekly') {
    const names = ['周日', '周一', '周二', '周三', '周四', '周五', '周六']
    return `${names[weekday % 7]} ${time}`
  }
  if (mode === 'interval') return `每 ${intervalMinutes} 分钟`
  return '仅手动备份'
}

export function formatBackupTime(iso?: string): string {
  if (!iso) return '—'
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) return iso
  return new Intl.DateTimeFormat('zh-CN', {
    timeZone: 'Asia/Shanghai',
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
    hour12: false,
  }).format(date)
}

export function formatBackupBytes(value: number): string {
  if (!Number.isFinite(value) || value <= 0) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let n = value
  let unit = 0
  while (n >= 1024 && unit < units.length - 1) {
    n /= 1024
    unit++
  }
  return `${n >= 10 || unit === 0 ? Math.round(n) : n.toFixed(1)} ${units[unit]}`
}

export function isBackupRunTerminal(run: BackupRun | undefined): boolean {
  return run?.status === 'success' || run?.status === 'failed'
}

export type RemoteTone = 'ok' | 'warn' | 'danger' | 'running' | 'muted'

export function remoteStatusLabel(status?: RemoteStatus): string {
  switch (status) {
    case 'not_configured':
      return '未配置'
    case 'pending':
      return '等待上传'
    case 'uploading':
      return '上传中'
    case 'success':
      return '上传成功'
    case 'failed':
      return '上传失败'
    default:
      return '未上传'
  }
}

export function remoteStatusTone(status?: RemoteStatus): RemoteTone {
  switch (status) {
    case 'success':
      return 'ok'
    case 'failed':
      return 'danger'
    case 'uploading':
      return 'running'
    case 'pending':
      return 'warn'
    default:
      return 'muted'
  }
}

export function remoteSummary(run: BackupRun): string {
  if (run.status !== 'success') return '本地备份失败，未上传'
  if (run.remote_status === 'failed') return '本地备份成功，异地备份失败'
  if (run.remote_status === 'success') return '本地备份成功，异地备份成功'
  if (run.remote_status === 'uploading') return '本地备份成功，正在上传异地'
  if (run.remote_status === 'pending') return '本地备份成功，等待上传'
  if (run.remote_status === 'not_configured') return '本地备份成功，WebDAV 未启用'
  return '本地备份成功，未上传'
}

export function webdavStateLabel(state?: WebDAVState): string {
  switch (state) {
    case 'disabled':
      return '未启用'
    case 'incomplete':
      return '配置不完整'
    case 'untested':
      return '待测试'
    case 'connected':
      return '连接正常'
    case 'failed':
      return '连接失败'
    case 'unavailable':
      return '配置服务不可用'
    default:
      return '未知'
  }
}

export function webdavStateTone(state?: WebDAVState): RemoteTone {
  switch (state) {
    case 'connected':
      return 'ok'
    case 'failed':
      return 'danger'
    case 'untested':
    case 'incomplete':
      return 'warn'
    case 'disabled':
    case 'unavailable':
      return 'muted'
    default:
      return 'muted'
  }
}

export function restoreStateLabel(state?: RestoreState): string {
  switch (state) {
    case 'inspecting':
      return '检查中'
    case 'ready':
      return '可以确认'
    case 'incompatible':
      return '版本不兼容'
    case 'corrupted':
      return '备份损坏'
    case 'failed':
      return '检查异常'
    default:
      return '未选择备份'
  }
}

export function restoreStateTone(state?: RestoreState): BackupTone {
  switch (state) {
    case 'ready':
      return 'ok'
    case 'inspecting':
      return 'running'
    case 'incompatible':
      return 'warn'
    case 'corrupted':
    case 'failed':
      return 'danger'
    default:
      return 'muted'
  }
}

export function restoreCompatibilityLabel(c?: RestoreCompatibility): string {
  switch (c) {
    case 'compatible':
      return '兼容'
    case 'upgradeable':
      return '可升级'
    case 'incompatible':
      return '不兼容'
    case 'corrupted':
      return '损坏'
    default:
      return '未检查'
  }
}

// restoreScopeAvailable 只按内容真实可用性判断 scope 是否可选。
// 空书签/布局不能选 bookmarks_layouts，空图标/配置同理；all 在任一项可用时可选。
export function restoreScopeAvailable(scope: RestoreScope, content: RestoreContent[]): boolean {
  const available = (key: string) => content.some((item) => item.key === key && item.available)
  switch (scope) {
    case 'bookmarks_layouts':
      return available('bookmarks') || available('layouts')
    case 'icons':
      return available('icons')
    case 'config':
      return available('config')
    case 'all':
      return content.some((item) => item.available)
    default:
      return false
  }
}

export function restoreScopeLabel(scope: RestoreScope): string {
  switch (scope) {
    case 'all':
      return '全部恢复'
    case 'bookmarks_layouts':
      return '书签与布局'
    case 'icons':
      return '图标'
    case 'config':
      return '必要配置'
    default:
      return scope
  }
}
