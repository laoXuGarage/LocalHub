import type {
  BackupOverview,
  DockerStatusInfo,
  NetworkProbeStatus,
  RestoreTask,
  SystemHealth,
} from './types'
import { dockerStatusDescription, dockerStatusLabel } from './docker'
import { probeStateLabel } from './probe'
import { formatBackupTime, restoreTaskResultTitle, restoreTaskStateDescription } from './backup'

export type SettingsTone = 'ok' | 'warn' | 'danger' | 'muted'

export type SettingsAlert = {
  key: string
  severity: 'danger' | 'warning' | 'info'
  title: string
  detail: string
  source: string
}

export function healthTone(health?: SystemHealth | null): SettingsTone {
  if (!health) return 'muted'
  if (health.status === 'ok') return 'ok'
  return 'danger'
}

export function healthLabel(health?: SystemHealth | null): string {
  if (!health) return '状态未知'
  if (health.status === 'ok') return '运行正常'
  return '服务降级'
}

export function databaseLabel(health?: SystemHealth | null): string {
  if (!health) return '未知'
  return health.database.status === 'ok' ? '正常' : '异常'
}

export function dataLabel(health?: SystemHealth | null): string {
  if (!health) return '未知'
  return health.data.writable ? '可写' : '不可写'
}

export function formatUptime(seconds?: number): string {
  if (!Number.isFinite(seconds) || (seconds ?? 0) < 0) return '—'
  const total = Math.floor(seconds ?? 0)
  const days = Math.floor(total / 86400)
  const hours = Math.floor((total % 86400) / 3600)
  const minutes = Math.floor((total % 3600) / 60)
  if (days > 0) return `${days} 天 ${hours} 小时`
  if (hours > 0) return `${hours} 小时 ${minutes} 分钟`
  if (minutes > 0) return `${minutes} 分钟`
  return `${total} 秒`
}

export function shortCommit(commit?: string): string {
  return commit && commit !== 'unknown' ? commit.slice(0, 12) : '未知'
}

// 只聚合现有状态，不创建第二套恢复机制。恢复任务文案直接复用 P6 helper。
export function buildSettingsAlerts(input: {
  health?: SystemHealth | null
  docker?: DockerStatusInfo | null
  network?: NetworkProbeStatus | null
  backup?: BackupOverview | null
  restore?: RestoreTask | null
  offline?: boolean
}): SettingsAlert[] {
  const alerts: SettingsAlert[] = []
  const { health, docker, network, backup, restore, offline } = input

  if (offline) {
    alerts.push({
      key: 'offline',
      severity: 'danger',
      title: '当前处于离线状态',
      detail: '浏览器报告网络已断开，依赖远端服务的操作可能失败。',
      source: '浏览器网络',
    })
  }

  if (health) {
    if (health.database.status !== 'ok') {
      alerts.push({
        key: 'database',
        severity: 'danger',
        title: '数据库状态异常',
        detail: health.database.error || `数据库返回 ${health.database.status}`,
        source: '数据库',
      })
    }
    if (!health.data.writable) {
      alerts.push({
        key: 'data-write',
        severity: 'danger',
        title: '数据目录不可写',
        detail: health.data.error || `${health.data.path} 写入检查未通过`,
        source: '数据目录',
      })
    }
    if (health.status !== 'ok' && health.database.status === 'ok' && health.data.writable) {
      alerts.push({
        key: 'degraded',
        severity: 'warning',
        title: '服务处于降级状态',
        detail: '健康检查返回 degraded，但数据库与数据目录未报告具体错误。',
        source: '系统',
      })
    }
  }

  if (docker && docker.status !== 'connected') {
    alerts.push({
      key: 'docker',
      severity: docker.status === 'unknown' ? 'warning' : 'danger',
      title: `Docker ${dockerStatusLabel(docker.status)}`,
      detail: docker.message || dockerStatusDescription(docker.status),
      source: 'Docker',
    })
  }

  if (network) {
    const failures = network.targets.filter((item) => item.status !== 'success' && item.status !== 'disabled' && item.status !== 'not_probed')
    if (failures.length > 0) {
      alerts.push({
        key: 'network',
        severity: failures.length === network.targets.filter((item) => item.enabled).length ? 'warning' : 'info',
        title: `网络探测有 ${failures.length} 个目标异常`,
        detail: failures.map((item) => `${item.label}：${probeStateLabel(item.status)}${item.failure_reason ? `（${item.failure_reason}）` : ''}`).join('；'),
        source: '网络',
      })
    }
  }

  if (backup) {
    if (backup.running) {
      alerts.push({
        key: 'backup-running',
        severity: 'info',
        title: '备份正在执行',
        detail: `开始于 ${formatBackupTime(backup.running.started_at)}，完成前不要重复启动。`,
        source: '备份',
      })
    }
    if (!backup.directory.writable) {
      alerts.push({
        key: 'backup-directory',
        severity: 'danger',
        title: '备份目录不可写',
        detail: backup.directory.error || backup.directory.path,
        source: '备份',
      })
    }
    if (backup.last_run?.status === 'failed') {
      alerts.push({
        key: 'backup-failed',
        severity: 'danger',
        title: '最近一次备份失败',
        detail: backup.last_run.error || '后端未返回失败原因',
        source: '备份',
      })
    }
  }

  if (restore) {
    if (restore.state === 'rollback_failed') {
      alerts.push({
        key: 'restore-severe',
        severity: 'danger',
        title: restoreTaskResultTitle(restore),
        detail: restoreTaskStateDescription(restore),
        source: '恢复',
      })
    } else if (restore.state === 'failed') {
      alerts.push({
        key: 'restore-failed',
        severity: 'warning',
        title: restoreTaskResultTitle(restore),
        detail: restore.error || restoreTaskStateDescription(restore),
        source: '恢复',
      })
    } else if (!['succeeded', 'idle'].includes(restore.state)) {
      alerts.push({
        key: 'restore-running',
        severity: 'info',
        title: restoreTaskResultTitle(restore),
        detail: restoreTaskStateDescription(restore),
        source: '恢复',
      })
    }
  }

  return alerts
}
