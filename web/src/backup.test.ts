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

import { restoreCompatibilityLabel, restoreScopeAvailable, restoreScopeLabel, restoreStateLabel, restoreStateTone } from './backup'

describe('P6.3.1 restore preview presentation', () => {
  it('labels all preview states without presenting failure as corruption', () => {
    expect(restoreStateLabel('idle')).toBe('未选择备份')
    expect(restoreStateLabel('inspecting')).toBe('检查中')
    expect(restoreStateLabel('ready')).toBe('可恢复')
    expect(restoreStateLabel('incompatible')).toBe('版本不兼容')
    expect(restoreStateLabel('corrupted')).toBe('备份损坏')
    expect(restoreStateLabel('failed')).toBe('检查失败')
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


describe('P6.3.1-R1 restore scope availability', () => {
  const content = [
    { key: 'database', label: 'SQLite 数据库', available: true, count: 1, detail: '', independent: true },
    { key: 'bookmarks', label: '书签数据', available: false, count: 0, detail: '0 个书签', requires: ['database'], independent: false },
    { key: 'layouts', label: '桌面与移动布局', available: false, count: 0, detail: '桌面 0 项，移动 0 项', requires: ['database'], independent: false },
    { key: 'icons', label: '图标文件', available: false, count: 0, detail: '0 个图标文件', independent: true },
    { key: 'config', label: '必要业务配置', available: false, count: 0, detail: '0 个网络探测目标等业务配置', requires: ['database'], independent: false },
  ]

  it('does not allow empty scopes to be selected', () => {
    expect(restoreScopeAvailable('bookmarks_layouts', content)).toBe(false)
    expect(restoreScopeAvailable('icons', content)).toBe(false)
    expect(restoreScopeAvailable('config', content)).toBe(false)
    expect(restoreScopeAvailable('all', content)).toBe(true)
  })

  it('allows only scopes with real available content', () => {
    const withIcons = content.map((item) => item.key === 'icons' ? { ...item, available: true, count: 2 } : item)
    expect(restoreScopeAvailable('icons', withIcons)).toBe(true)
    expect(restoreScopeAvailable('bookmarks_layouts', withIcons)).toBe(false)

    const withBookmarks = content.map((item) => item.key === 'bookmarks' ? { ...item, available: true, count: 1 } : item)
    expect(restoreScopeAvailable('bookmarks_layouts', withBookmarks)).toBe(true)
    expect(restoreScopeAvailable('config', withBookmarks)).toBe(false)
  })
})

import {
  isRestoreTaskTerminal,
  restoreRollbackLabel,
  restoreStepLabel,
  restoreTaskResultTitle,
  restoreTaskStateDescription,
  restoreTaskStateLabel,
  restoreTaskStateTone,
  restoreTaskNeedsRescue,
} from './backup'

describe('P6.3.2 restore execution presentation', () => {
  it('labels every persisted task state and its tone', () => {
    expect(restoreTaskStateLabel('validating')).toBe('校验中')
    expect(restoreTaskStateLabel('snapshotting')).toBe('创建快照')
    expect(restoreTaskStateLabel('ready')).toBe('快照就绪')
    expect(restoreTaskStateLabel('restoring')).toBe('恢复中')
    expect(restoreTaskStateLabel('verifying')).toBe('完整性检查')
    expect(restoreTaskStateLabel('rolling_back')).toBe('回滚中')
    expect(restoreTaskStateLabel('succeeded')).toBe('恢复成功')
    expect(restoreTaskStateLabel('failed')).toBe('恢复失败')
    expect(restoreTaskStateLabel('rollback_failed')).toBe('回滚失败')
    expect(restoreTaskStateTone('succeeded')).toBe('ok')
    expect(restoreTaskStateTone('rollback_failed')).toBe('danger')
    expect(restoreTaskStateTone('restoring')).toBe('running')
  })

  it('distinguishes terminal states from in-flight states', () => {
    expect(isRestoreTaskTerminal('succeeded')).toBe(true)
    expect(isRestoreTaskTerminal('failed')).toBe(true)
    expect(isRestoreTaskTerminal('rollback_failed')).toBe(true)
    expect(isRestoreTaskTerminal('restoring')).toBe(false)
    expect(isRestoreTaskTerminal('ready')).toBe(false)
  })

  it('labels steps and rollback outcomes without hiding rollback failure', () => {
    expect(restoreStepLabel('snapshot')).toBe('创建恢复前快照')
    expect(restoreStepLabel('database')).toBe('选择性写入 SQLite 业务表')
    expect(restoreRollbackLabel('not_needed')).toBe('无需回滚')
    expect(restoreRollbackLabel('success')).toBe('已自动回滚')
    expect(restoreRollbackLabel('failed')).toBe('回滚失败')
  })
})


describe('P6.3.3 restore management presentation', () => {
  it('describes every running and terminal restore state', () => {
    expect(restoreTaskStateDescription({ state: 'validating' })).toContain('尚未写入业务数据')
    expect(restoreTaskStateDescription({ state: 'snapshotting' })).toContain('快照未完成')
    expect(restoreTaskStateDescription({ state: 'ready' })).toContain('尚未开始正式写入')
    expect(restoreTaskStateDescription({ state: 'restoring' })).toContain('可能已经修改业务数据')
    expect(restoreTaskStateDescription({ state: 'verifying' })).toContain('表指纹')
    expect(restoreTaskStateDescription({ state: 'rolling_back' })).toContain('回滚')
    expect(restoreTaskStateDescription({ state: 'succeeded' })).toContain('恢复前快照已保留')
    expect(restoreTaskStateDescription({ state: 'rollback_failed' })).toContain('人工抢救')
  })

  it('distinguishes failed without writes from failed with successful rollback', () => {
    expect(restoreTaskResultTitle({ state: 'failed', rollback_status: 'not_needed' })).toBe('恢复失败，未写入业务数据')
    expect(restoreTaskResultTitle({ state: 'failed', rollback_status: 'success' })).toBe('恢复失败，已自动回滚')
    expect(restoreTaskResultTitle({ state: 'rollback_failed', rollback_status: 'failed' })).toBe('严重：恢复失败且回滚失败')
    expect(restoreTaskStateDescription({ state: 'failed', rollback_status: 'not_needed' })).toContain('没有修改业务数据')
    expect(restoreTaskStateDescription({ state: 'failed', rollback_status: 'success' })).toContain('已回到恢复前状态')
    expect(restoreTaskNeedsRescue({ state: 'rollback_failed' })).toBe(true)
    expect(restoreTaskNeedsRescue({ state: 'failed' })).toBe(false)
  })

  it('shows in-flight states as running rather than success', () => {
    expect(restoreTaskResultTitle({ state: 'verifying' })).toBe('任务执行中：完整性检查')
    expect(restoreTaskStateDescription({ state: 'ready' })).not.toContain('恢复成功')
  })
})
