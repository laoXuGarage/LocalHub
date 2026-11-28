import { describe, expect, it } from 'vitest'
import { backupStatusLabel, backupStatusTone, formatBackupBytes, formatBackupTime, scheduleSummary } from './backup'

describe('backup presentation', () => {
  it('maps status labels and tones', () => {
    expect(backupStatusLabel('running')).toBe('执行中')
    expect(backupStatusLabel('success')).toBe('成功')
    expect(backupStatusLabel('failed')).toBe('失败')
    expect(backupStatusTone('success')).toBe('ok')
    expect(backupStatusTone('failed')).toBe('danger')
  })

  it('formats retention-safe summary in Shanghai time', () => {
    expect(scheduleSummary('daily', '03:00', 7, 1440)).toBe('每天 03:00')
    expect(scheduleSummary('weekly', '03:00', 1, 1440)).toBe('周一 03:00')
    expect(scheduleSummary('interval', '03:00', 7, 90)).toBe('每 90 分钟')
    expect(formatBackupTime('2026-11-28T19:00:00Z')).toContain('2026/11/29')
  })

  it('formats bytes without losing units', () => {
    expect(formatBackupBytes(0)).toBe('0 B')
    expect(formatBackupBytes(1536)).toBe('1.5 KB')
  })
})

import { remoteStatusLabel, remoteStatusTone, remoteSummary, webdavStateLabel } from './backup'

describe('P6.2 remote backup presentation', () => {
  it('labels all five remote states', () => {
    expect(remoteStatusLabel('not_configured')).toBe('未配置')
    expect(remoteStatusLabel('pending')).toBe('等待上传')
    expect(remoteStatusLabel('uploading')).toBe('上传中')
    expect(remoteStatusLabel('success')).toBe('上传成功')
    expect(remoteStatusLabel('failed')).toBe('上传失败')
    expect(remoteStatusLabel(undefined)).toBe('未上传')
  })

  it('keeps local success visible when remote failed', () => {
    const failedRemote = { status: 'success', remote_status: 'failed' } as const
    expect(remoteSummary(failedRemote as never)).toBe('本地备份成功，异地备份失败')
    expect(remoteStatusTone('failed')).toBe('danger')
  })

  it('labels WebDAV connection states', () => {
    expect(webdavStateLabel('connected')).toBe('连接正常')
    expect(webdavStateLabel('disabled')).toBe('未启用')
  })
})

import { restoreCompatibilityLabel, restoreScopeLabel, restoreStateLabel, restoreStateTone } from './backup'

describe('P6.3.1 restore preview presentation', () => {
  it('labels all preview states without presenting failure as corruption', () => {
    expect(restoreStateLabel('idle')).toBe('未选择备份')
    expect(restoreStateLabel('inspecting')).toBe('检查中')
    expect(restoreStateLabel('ready')).toBe('可以确认')
    expect(restoreStateLabel('incompatible')).toBe('版本不兼容')
    expect(restoreStateLabel('corrupted')).toBe('备份损坏')
    expect(restoreStateLabel('failed')).toBe('检查异常')
  })

  it('maps tones and compatibility labels', () => {
    expect(restoreStateTone('ready')).toBe('ok')
    expect(restoreStateTone('corrupted')).toBe('danger')
    expect(restoreStateTone('failed')).toBe('danger')
    expect(restoreCompatibilityLabel('compatible')).toBe('兼容')
    expect(restoreCompatibilityLabel('upgradeable')).toBe('可升级')
    expect(restoreCompatibilityLabel('incompatible')).toBe('不兼容')
    expect(restoreCompatibilityLabel('corrupted')).toBe('损坏')
  })

  it('labels scopes', () => {
    expect(restoreScopeLabel('all')).toBe('全部恢复')
    expect(restoreScopeLabel('bookmarks_layouts')).toBe('书签与布局')
    expect(restoreScopeLabel('icons')).toBe('图标')
    expect(restoreScopeLabel('config')).toBe('必要配置')
  })
})
