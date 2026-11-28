import type { BackupRun, BackupScheduleMode, BackupStatus, BackupTrigger } from './types'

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
