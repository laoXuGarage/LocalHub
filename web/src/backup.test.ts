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
