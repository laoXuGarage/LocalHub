import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import {
  APIError,
  loadBackupOverview,
  loadBackupRuns,
  runBackup,
  saveBackupSettings,
} from '../api'
import {
  backupStatusLabel,
  backupStatusTone,
  backupTriggerLabel,
  formatBackupBytes,
  formatBackupTime,
  scheduleModeLabel,
  scheduleSummary,
} from '../backup'
import type {
  BackupOverview,
  BackupRunsResponse,
  BackupScheduleMode,
  BackupSettingsInput,
} from '../types'
import { ArchiveIcon, CloseIcon, RefreshIcon, ShieldIcon } from './Icons'

type Props = {
  isAdmin: boolean
  onClose: () => void
}

type FormState = {
  backupDir: string
  retention: string
  mode: BackupScheduleMode
  time: string
  weekday: string
  interval: string
}

function messageFor(error: unknown): string {
  if (error instanceof APIError) {
    if (error.status === 401 || error.status === 403) return '管理会话已失效，请重新登录后再查看'
    if (error.status === 503) return '服务暂时不可用，请稍后重试'
    return error.message || '请求失败'
  }
  return '网络异常，请稍后重试'
}

function formFromOverview(ov: BackupOverview): FormState {
  return {
    backupDir: ov.settings.backup_dir,
    retention: String(ov.settings.retention),
    mode: ov.settings.schedule_mode,
    time: ov.settings.schedule_time,
    weekday: String(ov.settings.schedule_weekday),
    interval: String(ov.settings.interval_minutes),
  }
}

function inputFromForm(form: FormState): BackupSettingsInput {
  return {
    backup_dir: form.backupDir.trim(),
    retention: Number(form.retention),
    schedule_mode: form.mode,
    schedule_time: form.time,
    schedule_weekday: Number(form.weekday),
    interval_minutes: Number(form.interval),
  }
}

function scheduleHint(form: FormState): string {
  return scheduleSummary(form.mode, form.time, Number(form.weekday), Number(form.interval))
}


export function BackupSheet({ isAdmin, onClose }: Props) {
  const [overview, setOverview] = useState<BackupOverview | null>(null)
  const [runs, setRuns] = useState<BackupRunsResponse | null>(null)
  const [form, setForm] = useState<FormState>({ backupDir: '', retention: '7', mode: 'daily', time: '03:00', weekday: '7', interval: '1440' })
  const [loading, setLoading] = useState(false)
  const [saving, setSaving] = useState(false)
  const [starting, setStarting] = useState(false)
  const [error, setError] = useState('')
  const [note, setNote] = useState('')
  const firstButton = useRef<HTMLButtonElement>(null)
  const formTouched = useRef(false)
  const inFlight = useRef(false)
  const abortRef = useRef<AbortController | null>(null)

  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if (event.key === 'Escape') onClose()
    }
    document.addEventListener('keydown', onKey)
    const previousOverflow = document.body.style.overflow
    document.body.style.overflow = 'hidden'
    const timer = window.setTimeout(() => firstButton.current?.focus(), 80)
    return () => {
      document.removeEventListener('keydown', onKey)
      document.body.style.overflow = previousOverflow
      window.clearTimeout(timer)
      abortRef.current?.abort()
    }
  }, [onClose])

  const refresh = useCallback(
    async (showLoading = true) => {
      if (!isAdmin || inFlight.current) return
      inFlight.current = true
      abortRef.current?.abort()
      const controller = new AbortController()
      abortRef.current = controller
      if (showLoading) setLoading(true)
      try {
        const [ovResult, runsResult] = await Promise.allSettled([
          loadBackupOverview(controller.signal),
          loadBackupRuns(controller.signal),
        ])
        if (controller.signal.aborted) return
        if (ovResult.status === 'fulfilled') {
          setOverview(ovResult.value)
          if (!formTouched.current) setForm(formFromOverview(ovResult.value))
          if (!starting && !saving) setError('')
        } else {
          setError(messageFor(ovResult.reason))
        }
        if (runsResult.status === 'fulfilled') setRuns(runsResult.value)
      } finally {
        inFlight.current = false
        if (!controller.signal.aborted) setLoading(false)
      }
    },
    [isAdmin, starting, saving],
  )

  useEffect(() => {
    if (!isAdmin) return
    void refresh()
  }, [isAdmin, refresh])

  useEffect(() => {
    if (!isAdmin) return
    const timer = window.setInterval(() => void refresh(false), 5000)
    return () => window.clearInterval(timer)
  }, [isAdmin, refresh])

  const running = overview?.running
  const last = overview?.last_run
  const history = runs?.items || []
  const statusTone = running ? 'running' : overview?.directory.writable ? 'ok' : 'danger'
  const statusTitle = running
    ? '正在执行本地备份'
    : overview?.directory.writable
      ? '本地备份可用'
      : '备份目录需要处理'
  const statusDescription = running
    ? '数据库一致性快照、图标与清单正在打包并校验'
    : overview?.directory.writable
      ? '数据目录已通过路径校验与写入探测'
      : overview?.directory.error || '请检查本地备份目录'
  const nextRun = overview?.next_run_at ? formatBackupTime(overview.next_run_at) : '仅手动或未启用'
  const formDirty = Boolean(overview && (
    form.backupDir !== overview.settings.backup_dir ||
    Number(form.retention) !== overview.settings.retention ||
    form.mode !== overview.settings.schedule_mode ||
    form.time !== overview.settings.schedule_time ||
    Number(form.weekday) !== overview.settings.schedule_weekday ||
    Number(form.interval) !== overview.settings.interval_minutes
  ))

  const visibleRuns = useMemo(() => history.slice(0, 12), [history])

  function updateForm(patch: Partial<FormState>) {
    formTouched.current = true
    setForm((prev) => ({ ...prev, ...patch }))
  }

  async function startNow() {
    if (starting || running) return
    setStarting(true)
    setError('')
    setNote('')
    try {
      const run = await runBackup()
      setOverview((previous) => previous ? { ...previous, running: run, last_run: run } : previous)
      setNote('已提交手动备份，正在执行')
      await refresh(false)
    } catch (err) {
      setError(messageFor(err))
    } finally {
      setStarting(false)
    }
  }

  async function saveSettings() {
    if (saving) return
    setSaving(true)
    setError('')
    setNote('')
    try {
      const saved = await saveBackupSettings(inputFromForm(form))
      formTouched.current = false
      setForm({
        backupDir: saved.backup_dir,
        retention: String(saved.retention),
        mode: saved.schedule_mode,
        time: saved.schedule_time,
        weekday: String(saved.schedule_weekday),
        interval: String(saved.interval_minutes),
      })
      setNote('备份设置已保存')
      await refresh(false)
    } catch (err) {
      setError(messageFor(err))
    } finally {
      setSaving(false)
    }
  }

  return (
    <div className="sheet-layer" role="presentation" onMouseDown={(event) => event.target === event.currentTarget && onClose()}>
      <div className="account-sheet backup-sheet" role="dialog" aria-modal="true" aria-labelledby="backup-title">
        <div className="sheet-handle" aria-hidden="true" />
        <header className="sheet-head">
          <div>
            <p className="eyebrow">LOCALHUB BACKUP</p>
            <h2 id="backup-title">本地备份</h2>
          </div>
          <button type="button" className="sheet-close" onClick={onClose} aria-label="关闭本地备份面板">
            <CloseIcon size={18} />
          </button>
        </header>

        {!isAdmin ? (
          <section className="backup-empty" aria-label="备份数据需要管理员权限">
            <span className="backup-empty-icon" aria-hidden="true">
              <ShieldIcon size={22} />
            </span>
            <strong>仅管理员可查看</strong>
            <p>本地备份涉及数据库与业务文件，请使用管理员账户登录后管理。</p>
          </section>
        ) : (
          <>
            <section className="backup-state-card" data-tone={statusTone} aria-live="polite">
              <span className="backup-state-icon" aria-hidden="true">
                <ArchiveIcon size={22} />
              </span>
              <div className="backup-state-copy">
                <span className="backup-state-kicker">
                  <span className="backup-state-dot" data-tone={statusTone} aria-hidden="true" />
                  {statusTitle}
                </span>
                <strong>{statusDescription}</strong>
                <span className="backup-state-path" title={overview?.settings.backup_dir || ''}>
                  {overview?.settings.backup_dir || '正在读取备份目录'}
                </span>
              </div>
              <div className="backup-state-side">
                <span className="backup-count"><b>{overview?.success_count ?? 0}</b> 个成功版本</span>
                {(overview?.failed_count ?? 0) > 0 && <span className="backup-count backup-count--failed">{overview?.failed_count} 个失败记录</span>}
              </div>
            </section>

            {(error || note) && (
              <div className={error ? 'network-targets-error' : 'backup-note'} role={error ? 'alert' : 'status'}>
                {error ? <strong>操作未完成</strong> : null}
                <p>{error || note}</p>
              </div>
            )}

            {running && (
              <div className="backup-running" role="status">
                <span className="backup-running-spinner" aria-hidden="true" />
                <div>
                  <strong>正在执行备份</strong>
                  <p>版本 {running.id} 已开始，完成后会校验归档并更新历史。</p>
                </div>
              </div>
            )}

            <div className="backup-toolbar">
              <div className="backup-summary">
                <span>最近备份：<strong>{last ? formatBackupTime(last.finished_at || last.started_at) : '暂无'}</strong></span>
                <span>下次计划：<strong>{nextRun}</strong></span>
                <span className="backup-tz">Asia/Shanghai</span>
              </div>
              <div className="backup-actions">
                <button ref={firstButton} type="button" className="ghost-button" onClick={() => void refresh()} disabled={loading || saving}>
                  <RefreshIcon size={15} /> {loading ? '刷新中…' : '刷新'}
                </button>
                <button type="button" className="primary-button backup-run-button" onClick={() => void startNow()} disabled={starting || Boolean(running)}>
                  {starting ? '提交中…' : '立即备份'}
                </button>
              </div>
            </div>

            {loading && !overview && (
              <div className="backup-skeleton" aria-busy="true" aria-label="正在加载备份状态">
                <span /><span /><span />
              </div>
            )}

            {overview && (
              <div className="backup-grid">
                <section className="backup-panel" aria-labelledby="backup-plan-title">
                  <div className="backup-panel-head">
                    <div>
                      <span className="eyebrow">SCHEDULE</span>
                      <h3 id="backup-plan-title">自动备份计划</h3>
                    </div>
                    <span className="backup-plan-chip">{scheduleHint(form)}</span>
                  </div>
                  <label className="backup-field">
                    <span>本地备份目录</span>
                    <input
                      value={form.backupDir}
                      onChange={(event) => updateForm({ backupDir: event.target.value })}
                      placeholder="/data/backups"
                      spellCheck={false}
                    />
                    <small>必须位于容器数据目录范围内，不得填写宿主机 NAS 路径。</small>
                  </label>
                  <div className="backup-field-row">
                    <label className="backup-field">
                      <span>计划模式</span>
                      <select
                        value={form.mode}
                        onChange={(event) => updateForm({ mode: event.target.value as BackupScheduleMode })}
                      >
                        <option value="daily">{scheduleModeLabel('daily')}</option>
                        <option value="weekly">{scheduleModeLabel('weekly')}</option>
                        <option value="interval">{scheduleModeLabel('interval')}</option>
                        <option value="manual">{scheduleModeLabel('manual')}</option>
                      </select>
                    </label>
                    <label className="backup-field">
                      <span>备份时间</span>
                      <input
                        type="time"
                        value={form.time}
                        disabled={form.mode !== 'daily' && form.mode !== 'weekly'}
                        onChange={(event) => updateForm({ time: event.target.value })}
                      />
                    </label>
                    <label className="backup-field">
                      <span>每周星期</span>
                      <select
                        value={form.weekday}
                        disabled={form.mode !== 'weekly'}
                        onChange={(event) => updateForm({ weekday: event.target.value })}
                      >
                        <option value="1">周一</option>
                        <option value="2">周二</option>
                        <option value="3">周三</option>
                        <option value="4">周四</option>
                        <option value="5">周五</option>
                        <option value="6">周六</option>
                        <option value="7">周日</option>
                      </select>
                    </label>
                    <label className="backup-field">
                      <span>间隔（分钟）</span>
                      <input
                        type="number"
                        min="1"
                        max="10080"
                        value={form.interval}
                        disabled={form.mode !== 'interval'}
                        onChange={(event) => updateForm({ interval: event.target.value })}
                      />
                    </label>
                    <label className="backup-field">
                      <span>保留成功版本</span>
                      <input
                        type="number"
                        min="1"
                        max="365"
                        value={form.retention}
                        onChange={(event) => updateForm({ retention: event.target.value })}
                      />
                    </label>
                  </div>
                  <div className="backup-panel-foot">
                    <span>默认每日 03:00；时间按 Asia/Shanghai 计算，失败版本不占保留名额。</span>
                    <button type="button" className="primary-button" onClick={() => void saveSettings()} disabled={saving || !formDirty}>
                      {saving ? '保存中…' : '保存设置'}
                    </button>
                  </div>
                </section>

                <section className="backup-panel backup-history" aria-labelledby="backup-history-title">
                  <div className="backup-panel-head">
                    <div>
                      <span className="eyebrow">VERSIONS</span>
                      <h3 id="backup-history-title">备份历史</h3>
                    </div>
                    <span className="backup-history-count">{runs?.total ?? 0} 条记录</span>
                  </div>
                  {visibleRuns.length === 0 ? (
                    <div className="backup-history-empty">
                      <strong>还没有备份版本</strong>
                      <p>点击「立即备份」创建第一个本地版本。</p>
                    </div>
                  ) : (
                    <div className="backup-history-list" aria-label="本地备份版本列表">
                      {visibleRuns.map((run) => {
                        const tone = backupStatusTone(run.status)
                        return (
                          <article className="backup-run" key={run.id} data-tone={tone}>
                            <span className="backup-run-dot" data-tone={tone} aria-hidden="true" />
                            <div className="backup-run-main">
                              <strong>{run.status === 'success' ? formatBackupBytes(run.size_bytes) : backupStatusLabel(run.status)}</strong>
                              <span>{backupTriggerLabel(run.trigger)} · {formatBackupTime(run.finished_at || run.started_at)}</span>
                              {run.error && <small>{run.error}</small>}
                            </div>
                            <div className="backup-run-side">
                              <span className="backup-run-status" data-tone={tone}>{backupStatusLabel(run.status)}</span>
                              {run.status === 'success' && <small>{run.schema_version ? `schema v${run.schema_version}` : run.id}</small>}
                            </div>
                          </article>
                        )
                      })}
                    </div>
                  )}
                  <p className="backup-panel-note">
                    保留策略只统计成功版本；最新有效备份不会被旧版本清理影响。
                  </p>
                </section>
              </div>
            )}
          </>
        )}
      </div>
    </div>
  )
}
