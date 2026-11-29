import { describe, expect, it } from 'vitest'
import { buildSettingsAlerts, dataLabel, databaseLabel, formatUptime, healthLabel, healthTone, shortCommit } from './settings'
import type { BackupOverview, DockerStatusInfo, NetworkProbeStatus, RestoreTask, SystemHealth } from './types'

function health(overrides: Partial<SystemHealth> = {}): SystemHealth {
  return {
    status: 'ok',
    version: 'v0.7.0',
    commit: '0123456789abcdef',
    build_time: '2026-11-29T10:00:00Z',
    uptime_seconds: 93784,
    tz: 'Asia/Shanghai',
    database: { status: 'ok', path: '/data/localhub.db', schema_version: 5 },
    data: { path: '/data', allowed_root: '/', writable: true, last_check: '2026-11-29T10:00:00Z' },
    process: { role: 'server', pid: 12, uid: 1000, gid: 1000, is_root: false },
    ...overrides,
  }
}

function docker(overrides: Partial<DockerStatusInfo> = {}): DockerStatusInfo {
  return {
    status: 'connected',
    api_version: '1.45',
    checked_at: '2026-11-29T10:00:00Z',
    message: '连接正常',
    read_only: true,
    ...overrides,
  }
}

function backup(overrides: Partial<BackupOverview> = {}): BackupOverview {
  return {
    settings: {
      backup_dir: '/data/backups',
      retention: 7,
      schedule_mode: 'daily',
      schedule_time: '03:00',
      schedule_weekday: 0,
      interval_minutes: 1440,
      updated_at: '2026-11-29T10:00:00Z',
    },
    directory: { path: '/data/backups', exists: true, writable: true },
    webdav: {
      enabled: false,
      url: '',
      username: '',
      remote_dir: '/localhub-backups',
      password_set: false,
      state: 'disabled',
      last_test_ok: false,
      updated_at: '2026-11-29T10:00:00Z',
    },
    timezone: 'Asia/Shanghai',
    success_count: 1,
    failed_count: 0,
    history_limit: 20,
    backup_format: 'tar.gz',
    ...overrides,
  }
}

function restore(overrides: Partial<RestoreTask> = {}): RestoreTask {
  return {
    id: 'task-1',
    backup_run_id: 'backup-1',
    scope: 'all',
    state: 'failed',
    requested: [],
    selected: [],
    current_step: 'restore',
    started_at: '2026-11-29T10:00:00Z',
    created_at: '2026-11-29T10:00:00Z',
    ...overrides,
  }
}

describe('settings health helpers', () => {
  it('maps health status to readable labels', () => {
    expect(healthTone(null)).toBe('muted')
    expect(healthTone(health())).toBe('ok')
    expect(healthTone(health({ status: 'degraded' }))).toBe('danger')
    expect(healthLabel(null)).toBe('状态未知')
    expect(healthLabel(health())).toBe('运行正常')
    expect(healthLabel(health({ status: 'degraded' }))).toBe('服务降级')
  })

  it('labels database and data directory state', () => {
    expect(databaseLabel(null)).toBe('未知')
    expect(databaseLabel(health())).toBe('正常')
    expect(databaseLabel(health({ database: { status: 'error', path: '/d', schema_version: 1 } }))).toBe('异常')
    expect(dataLabel(health())).toBe('可写')
    expect(dataLabel(health({ data: { path: '/d', allowed_root: '/', writable: false, last_check: '' } }))).toBe('不可写')
  })

  it('formats uptime without leaking negative or non-finite values', () => {
    expect(formatUptime(undefined)).toBe('—')
    expect(formatUptime(-1)).toBe('—')
    expect(formatUptime(42)).toBe('42 秒')
    expect(formatUptime(3660)).toBe('1 小时 1 分钟')
    expect(formatUptime(93784)).toBe('1 天 2 小时')
  })

  it('shortens commit and handles unknown', () => {
    expect(shortCommit('0123456789abcdef')).toBe('0123456789ab')
    expect(shortCommit('unknown')).toBe('未知')
    expect(shortCommit(undefined)).toBe('未知')
  })
})

describe('buildSettingsAlerts', () => {
  it('returns no alerts for a healthy setup', () => {
    expect(buildSettingsAlerts({ health: health(), docker: docker(), backup: backup() })).toEqual([])
  })

  it('reports offline first and includes database write failures', () => {
    const alerts = buildSettingsAlerts({
      offline: true,
      health: health({
        database: { status: 'error', path: '/data/db', schema_version: 1, error: 'disk I/O error' },
        data: { path: '/data', allowed_root: '/', writable: false, last_check: '', error: 'read-only filesystem' },
      }),
    })
    expect(alerts.map((item) => item.key)).toEqual(['offline', 'database', 'data-write'])
    expect(alerts[0].severity).toBe('danger')
    expect(alerts.find((item) => item.key === 'database')?.detail).toContain('disk I/O error')
    expect(alerts.find((item) => item.key === 'data-write')?.detail).toContain('read-only filesystem')
  })

  it('marks degraded health without duplicate infra alerts', () => {
    const alerts = buildSettingsAlerts({ health: health({ status: 'degraded' }) })
    expect(alerts.map((item) => item.key)).toEqual(['degraded'])
    expect(alerts[0].severity).toBe('warning')
  })

  it('surfaces docker connection failure with backend message', () => {
    const alerts = buildSettingsAlerts({ docker: docker({ status: 'connection_failed', message: 'dial unix: no such file' }) })
    expect(alerts).toHaveLength(1)
    expect(alerts[0].key).toBe('docker')
    expect(alerts[0].severity).toBe('danger')
    expect(alerts[0].detail).toContain('no such file')
  })

  it('keeps network failures readable with target labels', () => {
    const network: NetworkProbeStatus = {
      targets: [
        { key: 'router', label: '路由器', enabled: true, status: 'success', http_status: 200, latency_ms: 5 },
        { key: 'nas', label: 'NAS', enabled: true, status: 'timeout', http_status: 0, latency_ms: 0, failure_reason: '超过 3000ms' },
        { key: 'bypass_router', label: '旁路由', enabled: false, status: 'disabled', http_status: 0, latency_ms: 0 },
      ],
    }
    const alerts = buildSettingsAlerts({ network })
    expect(alerts).toHaveLength(1)
    expect(alerts[0].detail).toContain('NAS：超时')
    expect(alerts[0].detail).toContain('超过 3000ms')
  })

  it('reports running and failed backups with reasons', () => {
    const alerts = buildSettingsAlerts({
      backup: backup({
        running: { id: 'b-running', status: 'running', trigger: 'manual', started_at: '2026-11-29T10:00:00Z', size_bytes: 0, schema_version: 5 },
        last_run: { id: 'b-1', status: 'failed', trigger: 'daily', started_at: '2026-11-29T09:00:00Z', finished_at: '2026-11-29T09:01:00Z', size_bytes: 0, schema_version: 5, error: 'tar exited 1' },
      }),
    })
    expect(alerts.map((item) => item.key)).toEqual(['backup-running', 'backup-failed'])
    expect(alerts[1].detail).toBe('tar exited 1')
  })

  it('keeps rollback_failed severe and reuses P6 copy', () => {
    const alerts = buildSettingsAlerts({ restore: restore({ state: 'rollback_failed', rollback_status: 'failed', error: 'restore verify failed' }) })
    expect(alerts).toHaveLength(1)
    expect(alerts[0].key).toBe('restore-severe')
    expect(alerts[0].severity).toBe('danger')
    expect(alerts[0].title).toContain('回滚失败')
  })

  it('does not alert for terminal success or idle restore tasks', () => {
    expect(buildSettingsAlerts({ restore: restore({ state: 'succeeded' }) })).toEqual([])
    expect(buildSettingsAlerts({ restore: restore({ state: 'idle' }) })).toEqual([])
  })
})
