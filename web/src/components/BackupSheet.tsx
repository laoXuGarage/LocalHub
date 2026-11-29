import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import {
  APIError,
  loadBackupOverview,
  loadBackupRestoreTask,
  loadBackupRestoreTasks,
  loadBackupRuns,
  previewBackupRestore,
  startBackupRestore,
  retryBackupRemote,
  runBackup,
  saveBackupSettings,
  saveBackupWebDAV,
  testBackupWebDAV,
} from '../api'
import {
  backupStatusLabel,
  backupStatusTone,
  backupTriggerLabel,
  formatBackupBytes,
  formatBackupTime,
  isRestoreTaskTerminal,
  restoreCompatibilityLabel,
  restoreRollbackLabel,
  restoreScopeAvailable,
  restoreScopeLabel,
  restoreStateLabel,
  restoreStateTone,
  restoreStepLabel,
  restoreTaskNeedsRescue,
  restoreTaskResultTitle,
  restoreTaskStateDescription,
  restoreTaskStateLabel,
  restoreTaskStateTone,
  remoteStatusLabel,
  remoteStatusTone,
  remoteSummary,
  scheduleModeLabel,
  scheduleSummary,
  webdavStateLabel,
  webdavStateTone,
} from '../backup'
import type {
  BackupOverview,
  BackupRunsResponse,
  BackupScheduleMode,
  BackupSettingsInput,
  RestorePreview,
  RestoreScope,
  RestoreTask,
  WebDAVSettings,
  WebDAVSettingsInput,
} from '../types'
import { ArchiveIcon, CloseIcon, RefreshIcon, ShieldIcon } from './Icons'

type Props = {
  isAdmin: boolean
  onClose: () => void
}

type WebDAVFormState = {
  enabled: boolean
  url: string
  username: string
  password: string
  remoteDir: string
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

function webdavFormFromSettings(settings?: WebDAVSettings): WebDAVFormState {
  return {
    enabled: Boolean(settings?.enabled),
    url: settings?.url || '',
    username: settings?.username || '',
    password: '',
    remoteDir: settings?.remote_dir || '/localhub-backups',
  }
}

function webdavInput(form: WebDAVFormState): WebDAVSettingsInput {
  return {
    enabled: form.enabled,
    url: form.url.trim(),
    username: form.username.trim(),
    password: form.password,
    remote_dir: form.remoteDir.trim(),
  }
}


export function BackupSheet({ isAdmin, onClose }: Props) {
  const [overview, setOverview] = useState<BackupOverview | null>(null)
  const [runs, setRuns] = useState<BackupRunsResponse | null>(null)
  const [form, setForm] = useState<FormState>({ backupDir: '', retention: '7', mode: 'daily', time: '03:00', weekday: '7', interval: '1440' })
  const [webdavForm, setWebdavForm] = useState<WebDAVFormState>(webdavFormFromSettings())
  const [loading, setLoading] = useState(false)
  const [saving, setSaving] = useState(false)
  const [starting, setStarting] = useState(false)
  const [webdavSaving, setWebdavSaving] = useState(false)
  const [webdavTesting, setWebdavTesting] = useState(false)
  const [retrying, setRetrying] = useState('')
  const [restoreRunID, setRestoreRunID] = useState('')
  const [restoreScope, setRestoreScope] = useState<RestoreScope>('all')
  const [restorePreview, setRestorePreview] = useState<RestorePreview | null>(null)
  const [restoreBusy, setRestoreBusy] = useState(false)
  const [restoreError, setRestoreError] = useState('')
  const [restoreTask, setRestoreTask] = useState<RestoreTask | null>(null)
  const [restoreTasks, setRestoreTasks] = useState<RestoreTask[]>([])
  const [restoreConfirm, setRestoreConfirm] = useState(false)
  const [restoreConfirmed, setRestoreConfirmed] = useState(false)
  const [restoreStarting, setRestoreStarting] = useState(false)
  const [restoreActionError, setRestoreActionError] = useState('')
  const [error, setError] = useState('')
  const [note, setNote] = useState('')
  const [webdavError, setWebdavError] = useState('')
  const [webdavNote, setWebdavNote] = useState('')
  const firstButton = useRef<HTMLButtonElement>(null)
  const formTouched = useRef(false)
  const webdavTouched = useRef(false)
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
        const [ovResult, runsResult, restoreResult] = await Promise.allSettled([
          loadBackupOverview(controller.signal),
          loadBackupRuns(controller.signal),
          loadBackupRestoreTasks(controller.signal),
        ])
        if (controller.signal.aborted) return
        if (ovResult.status === 'fulfilled') {
          setOverview(ovResult.value)
          if (!formTouched.current) setForm(formFromOverview(ovResult.value))
          if (!webdavTouched.current) setWebdavForm(webdavFormFromSettings(ovResult.value.webdav))
          if (!starting && !saving) setError('')
        } else {
          setError(messageFor(ovResult.reason))
        }
        if (runsResult.status === 'fulfilled') setRuns(runsResult.value)
        if (restoreResult.status === 'fulfilled') {
          setRestoreTasks(restoreResult.value.items)
          setRestoreTask((previous) => {
            if (previous) {
              const match = restoreResult.value.items.find((item) => item.id === previous.id)
              return match || previous
            }
            return restoreResult.value.items.find((item) => !isRestoreTaskTerminal(item.state)) || restoreResult.value.items[0] || null
          })
        }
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

  // 恢复任务状态来自后端持久化记录；页面只在任务未结束时轮询。
  useEffect(() => {
    if (!isAdmin || !restoreTask || isRestoreTaskTerminal(restoreTask.state)) return
    let cancelled = false
    const controller = new AbortController()
    const poll = async () => {
      try {
        const next = await loadBackupRestoreTask(restoreTask.id, controller.signal)
        if (cancelled) return
        setRestoreTask(next)
        setRestoreTasks((previous) => [next, ...previous.filter((item) => item.id !== next.id)])
        if (isRestoreTaskTerminal(next.state)) {
          void refresh(false)
        }
      } catch {
        if (!cancelled) setRestoreActionError('恢复任务状态查询失败，页面会继续尝试')
      }
    }
    const timer = window.setInterval(() => void poll(), 2000)
    void poll()
    return () => {
      cancelled = true
      controller.abort()
      window.clearInterval(timer)
    }
  }, [isAdmin, restoreTask, refresh])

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

  const webdavDirty = Boolean(overview && (
    webdavForm.enabled !== overview.webdav.enabled ||
    webdavForm.url.trim() !== overview.webdav.url ||
    webdavForm.username.trim() !== overview.webdav.username ||
    webdavForm.remoteDir.trim() !== overview.webdav.remote_dir ||
    webdavForm.password !== ''
  ))
  const webdavState = overview?.webdav.state
  const webdavStatusTone = webdavStateTone(webdavState)
  const webdavStatusText = webdavStateLabel(webdavState)
  const restoreTone = restoreStateTone(restorePreview?.state)
  const restoreStatusText = restoreBusy ? '检查中' : restoreStateLabel(restorePreview?.state)

  const visibleRuns = useMemo(() => history.slice(0, 12), [history])

  function updateForm(patch: Partial<FormState>) {
    formTouched.current = true
    setForm((prev) => ({ ...prev, ...patch }))
  }

  function updateWebDAV(patch: Partial<WebDAVFormState>) {
    webdavTouched.current = true
    setWebdavForm((prev) => ({ ...prev, ...patch }))
  }

  async function startNow() {
    if (starting || running) return
    if (restoreTask && !isRestoreTaskTerminal(restoreTask.state)) {
      setError('恢复任务执行中，暂不能启动新的备份')
      return
    }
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

  async function saveWebDAVConfig() {
    if (webdavSaving) return
    setWebdavSaving(true)
    setWebdavError('')
    setWebdavNote('')
    try {
      const saved = await saveBackupWebDAV(webdavInput(webdavForm))
      webdavTouched.current = false
      setWebdavForm(webdavFormFromSettings(saved))
      setWebdavNote('WebDAV 配置已保存；留空的密码不会被覆盖')
      await refresh(false)
    } catch (err) {
      setWebdavError(messageFor(err))
    } finally {
      setWebdavSaving(false)
    }
  }

  async function testWebDAVConfig() {
    if (webdavTesting) return
    setWebdavTesting(true)
    setWebdavError('')
    setWebdavNote('')
    try {
      const result = await testBackupWebDAV(webdavInput(webdavForm))
      if (result.ok) setWebdavNote(result.message)
      else setWebdavError(result.message)
      await refresh(false)
    } catch (err) {
      setWebdavError(messageFor(err))
    } finally {
      setWebdavTesting(false)
    }
  }

  async function retryRemote(runId: string) {
    if (retrying) return
    setRetrying(runId)
    setError('')
    setNote('')
    try {
      await retryBackupRemote(runId)
      setNote('已提交异地备份重试，使用原本地备份文件')
      await refresh(false)
    } catch (err) {
      setError(messageFor(err))
    } finally {
      setRetrying('')
    }
  }

  async function inspectRestore(runId: string, scope: RestoreScope = 'all') {
    if (restoreBusy) return
    if (restoreTask && !isRestoreTaskTerminal(restoreTask.state)) {
      setRestoreError('恢复任务执行中，结束后才能检查新的恢复')
      return
    }
    setRestoreRunID(runId)
    setRestoreScope(scope)
    setRestorePreview(null)
    setRestoreError('')
    setRestoreActionError('')
    setRestoreConfirm(false)
    setRestoreConfirmed(false)
    setRestoreBusy(true)
    try {
      const result = await previewBackupRestore(runId, scope)
      setRestorePreview(result)
    } catch (err) {
      setRestoreError(messageFor(err))
    } finally {
      setRestoreBusy(false)
    }
  }

  function askRestoreConfirm() {
    if (!restorePreview || restorePreview.state !== 'ready' || restoreStarting) return
    setRestoreActionError('')
    setRestoreConfirmed(false)
    setRestoreConfirm(true)
  }

  async function executeRestore() {
    if (!restorePreview || restorePreview.state !== 'ready' || !restoreConfirmed || restoreStarting) return
    if (restoreTask && !isRestoreTaskTerminal(restoreTask.state)) return
    setRestoreStarting(true)
    setRestoreActionError('')
    try {
      const task = await startBackupRestore(restoreRunID, {
        scope: restoreScope,
        confirm: true,
        expected_sha256: restorePreview.sha256,
      })
      setRestoreTask(task)
      setRestoreTasks((previous) => [task, ...previous.filter((item) => item.id !== task.id)])
      setRestoreConfirm(false)
      setRestoreConfirmed(false)
      setNote('已创建恢复任务；后台正在校验并创建恢复前快照')
    } catch (err) {
      setRestoreActionError(messageFor(err))
    } finally {
      setRestoreStarting(false)
    }
  }

  const restoreTaskTone = restoreTaskStateTone(restoreTask?.state)
  const restoreActive = Boolean(restoreTask && !isRestoreTaskTerminal(restoreTask.state))
  const taskLabel = (key: string) => restorePreview?.content.find((item) => item.key === key)?.label || key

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
                <button type="button" className="primary-button backup-run-button" onClick={() => void startNow()} disabled={starting || Boolean(running) || restoreActive}>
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
                              <small className="backup-run-id">版本 {run.id}</small>
                              {run.status === 'success' && (
                                <div className="backup-run-remote">
                                  <span className="backup-remote-badge" data-tone={remoteStatusTone(run.remote_status)}>
                                    {remoteStatusLabel(run.remote_status)}
                                  </span>
                                  {run.remote_status === 'failed' && <em>{remoteSummary(run)}</em>}
                                  {run.remote_status === 'success' && run.remote_path && (
                                    <small className="backup-run-remote-path" title={run.remote_path}>{run.remote_path}</small>
                                  )}
                                </div>
                              )}
                              {run.remote_error && <small className="backup-remote-error">{run.remote_error}</small>}
                              {run.error && <small>{run.error}</small>}
                            </div>
                            <div className="backup-run-side">
                              <span className="backup-run-status" data-tone={tone}>{backupStatusLabel(run.status)}</span>
                              {run.status === 'success' && run.remote_status === 'failed' && (
                                <button
                                  type="button"
                                  className="ghost-button backup-retry-button"
                                  onClick={() => void retryRemote(run.id)}
                                  disabled={Boolean(retrying)}
                                >
                                  {retrying === run.id ? '重试中…' : '重试上传'}
                                </button>
                              )}
                              {run.status === 'success' && (
                                <button
                                  type="button"
                                  className="ghost-button backup-restore-button"
                                  onClick={() => void inspectRestore(run.id)}
                                  disabled={restoreBusy || restoreActive}
                                >
                                  {restoreBusy && restoreRunID === run.id ? '检查中…' : '恢复'}
                                </button>
                              )}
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

            {restoreRunID && (
              <section className="backup-panel backup-restore-panel" aria-labelledby="backup-restore-title" aria-busy={restoreBusy}>
                <div className="backup-panel-head backup-restore-head">
                  <div>
                    <span className="eyebrow">RESTORE MANAGEMENT</span>
                    <h3 id="backup-restore-title">恢复校验与执行</h3>
                    <small className="backup-restore-version">{restoreRunID}</small>
                  </div>
                  <div className="backup-restore-head-side">
                    <span className="backup-restore-state" data-tone={restoreTone}>
                      <span className="backup-state-dot" data-tone={restoreTone} aria-hidden="true" />
                      {restoreStatusText}
                    </span>
                    <button
                      type="button"
                      className="ghost-button"
                      onClick={() => {
                        setRestoreRunID('')
                        setRestorePreview(null)
                        setRestoreError('')
                      }}
                      disabled={restoreBusy}
                    >
                      关闭预览
                    </button>
                  </div>
                </div>

                {restoreBusy && (
                  <div className="backup-restore-loading" role="status">
                    <span className="backup-running-spinner" aria-hidden="true" />
                    <p>正在临时目录检查归档、数据库与版本兼容性；不会解压到业务目录。</p>
                  </div>
                )}

                {restoreError && (
                  <div className="network-targets-error" role="alert">
                    <strong>恢复预览未完成</strong>
                    <p>{restoreError}</p>
                  </div>
                )}

                {restorePreview && (
                  <>
                    <div className="backup-restore-summary">
                      <div>
                        <span>备份版本</span>
                        <strong title={restorePreview.run_id}>{restorePreview.run_id}</strong>
                      </div>
                      <div>
                        <span>备份时间</span>
                        <strong>{formatBackupTime(restorePreview.backup_time)}</strong>
                      </div>
                      <div>
                        <span>文件大小</span>
                        <strong>{formatBackupBytes(restorePreview.size_bytes)}</strong>
                      </div>
                      <div>
                        <span>SHA-256</span>
                        <strong data-tone={restorePreview.sha256_ok ? 'ok' : 'danger'}>
                          {restorePreview.sha256_ok ? '与记录一致' : '不一致'}
                        </strong>
                        <small title={restorePreview.sha256}>{restorePreview.sha256 ? `${restorePreview.sha256.slice(0, 16)}…` : '—'}</small>
                      </div>
                      <div>
                        <span>备份格式与 schema</span>
                        <strong>{restorePreview.format || '未知'} / v{restorePreview.schema_version}</strong>
                        <small>当前程序 v{restorePreview.current_schema_version}</small>
                      </div>
                      <div>
                        <span>版本兼容性</span>
                        <strong data-tone={restorePreview.compatibility === 'compatible' || restorePreview.compatibility === 'upgradeable' ? 'ok' : 'danger'}>
                          {restoreCompatibilityLabel(restorePreview.compatibility)}
                        </strong>
                      </div>
                      <div>
                        <span>书签 / 图标</span>
                        <strong>{restorePreview.bookmark_count} / {restorePreview.icon_count}</strong>
                      </div>
                      <div>
                        <span>布局</span>
                        <strong>桌面 {restorePreview.layouts.desktop} · 移动 {restorePreview.layouts.mobile}</strong>
                      </div>
                    </div>

                    {restorePreview.state !== 'ready' && (
                      <div className="backup-restore-stop" data-tone={restoreTone} role="alert">
                        <strong>{restoreStateLabel(restorePreview.state)}</strong>
                        <p>{restorePreview.message || '检查未通过，不能进入恢复确认'}</p>
                      </div>
                    )}

                    <div className="backup-restore-columns">
                      <section className="backup-restore-block" aria-labelledby="restore-checks-title">
                        <h4 id="restore-checks-title">检查结果</h4>
                        <ul className="backup-restore-checks">
                          {restorePreview.checks.map((check) => (
                            <li key={check.key} data-status={check.status}>
                              <span aria-hidden="true">{check.status === 'pass' ? '✓' : '✕'}</span>
                              <div>
                                <strong>{check.label}</strong>
                                <small>{check.detail}</small>
                              </div>
                            </li>
                          ))}
                        </ul>
                      </section>

                      <section className="backup-restore-block" aria-labelledby="restore-content-title">
                        <h4 id="restore-content-title">可恢复内容</h4>
                        <ul className="backup-restore-content">
                          {restorePreview.content.map((item) => (
                            <li key={item.key} data-available={item.available}>
                              <div>
                                <strong>{item.label}</strong>
                                <small>{item.detail}</small>
                                {item.requires && item.requires.length > 0 && (
                                  <em>依赖：{item.requires.map((v) => restorePreview.content.find((c) => c.key === v)?.label || v).join('、')}；不能独立恢复</em>
                                )}
                              </div>
                              <span>{item.available ? item.count : '不可用'}</span>
                            </li>
                          ))}
                        </ul>
                      </section>
                    </div>

                    {restorePreview.state === 'ready' && (
                      <section className="backup-restore-select" aria-labelledby="restore-select-title">
                        <div>
                          <span className="eyebrow">SELECTION</span>
                          <h4 id="restore-select-title">恢复内容选择</h4>
                          <p>切换范围会重新检查归档；确认执行前不会写入任何业务数据。</p>
                        </div>
                        <div className="backup-restore-scopes">
                          {(['all', 'bookmarks_layouts', 'icons', 'config'] as RestoreScope[]).map((scope) => {
                            const disabled = !restoreScopeAvailable(scope, restorePreview.content)
                            const reason = scope === 'icons'
                              ? '备份不含图标'
                              : scope === 'bookmarks_layouts'
                                ? '无书签或布局'
                                : scope === 'config'
                                  ? '无必要配置'
                                  : '无可用内容'
                            return (
                              <label key={scope} className="backup-restore-scope" data-disabled={disabled}>
                                <input
                                  type="radio"
                                  name="restore-scope"
                                  value={scope}
                                  checked={restoreScope === scope}
                                  disabled={disabled || restoreBusy || restoreActive}
                                  onChange={() => void inspectRestore(restoreRunID, scope)}
                                />
                                <span>{restoreScopeLabel(scope)}</span>
                                {disabled && <small>{reason}</small>}
                              </label>
                            )
                          })}
                        </div>
                        <div className="backup-restore-selected">
                          <p>
                            <span>主动选择</span>
                            <strong>
                              {restorePreview.requested.length === 0
                                ? '无可用内容'
                                : restorePreview.requested.map((key) => restorePreview.content.find((item) => item.key === key)?.label || key).join('、')}
                            </strong>
                          </p>
                          <p>
                            <span>实际纳入</span>
                            <strong>
                              {restorePreview.selected.length === 0
                                ? '无可用内容'
                                : restorePreview.selected.map((key) => restorePreview.content.find((item) => item.key === key)?.label || key).join('、')}
                            </strong>
                          </p>
                          {restorePreview.selected.includes('database') && !restorePreview.requested.includes('database') && (
                            <small>已自动包含 SQLite 数据库依赖；数据库是书签、布局和必要配置的恢复前提。</small>
                          )}
                          <small>最终检查状态：{restoreStateLabel(restorePreview.state)}</small>
                        </div>

                        {!restoreConfirm ? (
                          <div className="backup-restore-execute">
                            <div>
                              <strong>{restoreScopeLabel(restoreScope)}</strong>
                              <p>执行前自动创建当前数据快照；未选择的数据保持原样，失败时自动回滚。</p>
                              {restoreActive && <small>已有恢复任务正在执行，结束后才能提交新任务。</small>}
                            </div>
                            <button
                              type="button"
                              className="primary-button"
                              onClick={askRestoreConfirm}
                              disabled={restoreStarting || restoreActive}
                            >
                              确认执行恢复
                            </button>
                          </div>
                        ) : (
                          <div className="backup-restore-confirm" role="group" aria-labelledby="restore-confirm-title">
                            <div className="backup-restore-confirm-head">
                              <span className="backup-restore-confirm-icon" aria-hidden="true">
                                <ShieldIcon size={18} />
                              </span>
                              <div>
                                <strong id="restore-confirm-title">二次确认：将写入当前业务数据</strong>
                                <p>范围：{restoreScopeLabel(restoreScope)}。实际纳入：{restorePreview.selected.map(taskLabel).join('、')}。</p>
                              </div>
                            </div>
                            <ul>
                              <li>系统会先创建恢复前快照，并再次校验备份和快照。</li>
                              <li>只替换所选内容及其依赖，未选择的数据不能被覆盖。</li>
                              <li>恢复失败会自动回滚；回滚失败时保留快照和证据。</li>
                              <li>不会恢复管理员密码、历史会话、会话秘密或明文 WebDAV 密码。</li>
                            </ul>
                            <label className="backup-restore-confirm-check">
                              <input
                                type="checkbox"
                                checked={restoreConfirmed}
                                onChange={(event) => setRestoreConfirmed(event.target.checked)}
                                disabled={restoreStarting}
                              />
                              <span>我已核对备份版本、恢复范围与依赖，确认执行恢复。</span>
                            </label>
                            {restoreActionError && (
                              <div className="network-targets-error" role="alert">
                                <strong>恢复任务未启动</strong>
                                <p>{restoreActionError}</p>
                              </div>
                            )}
                            <div className="backup-restore-confirm-actions">
                              <button
                                type="button"
                                className="ghost-button"
                                onClick={() => {
                                  setRestoreConfirm(false)
                                  setRestoreConfirmed(false)
                                  setRestoreActionError('')
                                }}
                                disabled={restoreStarting}
                              >
                                取消
                              </button>
                              <button
                                type="button"
                                className="primary-button"
                                onClick={() => void executeRestore()}
                                disabled={!restoreConfirmed || restoreStarting || restoreActive}
                              >
                                {restoreStarting ? '正在创建任务…' : '创建快照并开始恢复'}
                              </button>
                            </div>
                          </div>
                        )}
                      </section>
                    )}

                    <div className="backup-restore-excluded">
                      <h4>不包含的敏感信息</h4>
                      <ul>
                        {restorePreview.excluded.map((item) => (
                          <li key={item.key}>
                            <strong>{item.label}</strong>
                            <span>{item.reason}</span>
                          </li>
                        ))}
                      </ul>
                    </div>

                    <p className="backup-panel-note">
                      预览只读取归档与临时数据库。实际恢复必须经过二次确认、恢复前快照和恢复后完整性检查。
                    </p>
                  </>
                )}
              </section>
            )}

            {restoreTask && (
              <section className="backup-panel backup-restore-task-panel" data-tone={restoreTaskTone} aria-labelledby="restore-task-title" aria-live="polite">
                <div className="backup-panel-head backup-restore-task-head">
                  <div>
                    <span className="eyebrow">RESTORE EXECUTION</span>
                    <h3 id="restore-task-title">恢复任务</h3>
                    <small>{restoreTask.id} · 最近 {restoreTasks.length} 个任务</small>
                  </div>
                  <div className="backup-restore-task-head-side">
                    <span className="backup-restore-state" data-tone={restoreTaskTone}>
                      <span className="backup-state-dot" data-tone={restoreTaskTone} aria-hidden="true" />
                      {restoreTaskStateLabel(restoreTask.state)}
                    </span>
                    <button
                      type="button"
                      className="ghost-button"
                      disabled={restoreTask.snapshot?.state === 'creating'}
                      onClick={() => {
                        void loadBackupRestoreTask(restoreTask.id)
                          .then((next) => setRestoreTask(next))
                          .catch((err) => setRestoreActionError(messageFor(err)))
                      }}
                    >
                      刷新状态
                    </button>
                  </div>
                </div>

                {restoreTasks.length > 1 && (
                  <div className="backup-restore-tasks" aria-label="最近恢复任务">
                    {restoreTasks.map((item) => {
                      const itemTone = restoreTaskStateTone(item.state)
                      return (
                        <button
                          key={item.id}
                          type="button"
                          className="backup-restore-task-item"
                          data-active={item.id === restoreTask.id}
                          data-tone={itemTone}
                          aria-pressed={item.id === restoreTask.id}
                          disabled={restoreActive}
                          title={restoreActive ? '恢复任务执行中，结束后才能切换查看其他任务' : undefined}
                          onClick={() => {
                            setRestoreActionError('')
                            void loadBackupRestoreTask(item.id)
                              .then((next) => setRestoreTask(next))
                              .catch((err) => setRestoreActionError(messageFor(err)))
                          }}
                        >
                          <span className="backup-restore-task-item-state" data-tone={itemTone}>{restoreTaskStateLabel(item.state)}</span>
                          <strong>{restoreScopeLabel(item.scope)} · {item.backup_run_id}</strong>
                          <small>{formatBackupTime(item.finished_at || item.started_at)}</small>
                        </button>
                      )
                    })}
                  </div>
                )}

                <div className="backup-restore-summary backup-restore-task-summary">
                  <div>
                    <span>备份版本</span>
                    <strong title={restoreTask.backup_run_id}>{restoreTask.backup_run_id}</strong>
                  </div>
                  <div>
                    <span>恢复范围</span>
                    <strong>{restoreScopeLabel(restoreTask.scope)}</strong>
                  </div>
                  <div>
                    <span>当前步骤</span>
                    <strong>{restoreStepLabel(restoreTask.current_step)}</strong>
                  </div>
                  <div>
                    <span>开始时间</span>
                    <strong>{formatBackupTime(restoreTask.started_at)}</strong>
                  </div>
                  <div>
                    <span>完成时间</span>
                    <strong>{restoreTask.finished_at ? formatBackupTime(restoreTask.finished_at) : '—'}</strong>
                  </div>
                  <div>
                    <span>恢复前快照</span>
                    <strong title={restoreTask.snapshot_id}>{restoreTask.snapshot_id || '—'}</strong>
                    {restoreTask.snapshot && (
                      <small>
                        {restoreTask.snapshot.state === 'ready' ? '完整性已通过' : restoreTask.snapshot.state === 'failed' ? '快照失败' : '正在创建'} · {formatBackupBytes(restoreTask.snapshot.size_bytes)}
                      </small>
                    )}
                  </div>
                </div>

                {restoreTask.snapshot?.sha256 && (
                  <div className="backup-restore-snapshot">
                    <div>
                      <span>快照 SHA-256</span>
                      <strong title={restoreTask.snapshot.sha256}>{restoreTask.snapshot.sha256.slice(0, 22)}…</strong>
                    </div>
                    <div>
                      <span>快照文件</span>
                      <strong>{restoreTask.snapshot.file_count} 个</strong>
                    </div>
                    <div>
                      <span>快照状态</span>
                      <strong data-tone={restoreTask.snapshot.state === 'ready' ? 'ok' : restoreTask.snapshot.state === 'failed' ? 'danger' : 'running'}>
                        {restoreTask.snapshot.state}
                      </strong>
                    </div>
                  </div>
                )}

                <div className="backup-restore-task-plan">
                  <p>
                    <span>主动选择</span>
                    <strong>{restoreTask.requested.length ? restoreTask.requested.map(taskLabel).join('、') : '无'}</strong>
                  </p>
                  <p>
                    <span>实际纳入</span>
                    <strong>{restoreTask.selected.length ? restoreTask.selected.map(taskLabel).join('、') : '无'}</strong>
                  </p>
                </div>

                <div
                  className="backup-restore-result backup-restore-state-note"
                  data-tone={restoreActive ? 'running' : restoreTaskTone}
                  data-severe={restoreTaskNeedsRescue(restoreTask)}
                  role={restoreTaskNeedsRescue(restoreTask) ? 'alert' : 'status'}
                >
                  {restoreActive && <span className="backup-running-spinner" aria-hidden="true" />}
                  <div>
                    <strong>{restoreTaskResultTitle(restoreTask)}</strong>
                    <p>{restoreTaskStateDescription(restoreTask)}</p>
                    {restoreTask.error && <p className="backup-restore-task-error">任务错误：{restoreTask.error}</p>}
                    {(restoreTask.state === 'failed' || restoreTask.state === 'rollback_failed') && (
                      <p>
                        回滚结果：{restoreRollbackLabel(restoreTask.rollback_status)}
                        {restoreTask.rollback_error ? `；${restoreTask.rollback_error}` : ''}
                      </p>
                    )}
                    {(restoreTask.state === 'failed' || restoreTask.state === 'rollback_failed' || restoreTask.state === 'succeeded') && (
                      <small>
                        {restoreTask.state === 'rollback_failed'
                          ? `恢复前快照 ${restoreTask.snapshot_id || '—'} 与恢复工作区已保留，禁止删除或覆盖现场。`
                          : `恢复前快照 ${restoreTask.snapshot_id || '—'} 已保留，未删除可能用于人工核对的数据。`}
                      </small>
                    )}
                    {restoreActive && <small>任务已持久化，关闭页面或刷新不会中断；执行期间新的备份与恢复会被后端拒绝。</small>}
                  </div>
                </div>

                {restoreActionError && (
                  <div className="network-targets-error" role="alert">
                    <strong>恢复任务状态</strong>
                    <p>{restoreActionError}</p>
                  </div>
                )}
              </section>
            )}

            {overview && (
              <section className="backup-panel backup-webdav-panel" aria-labelledby="backup-webdav-title">
                <div className="backup-panel-head backup-webdav-head">
                  <div>
                    <span className="eyebrow">REMOTE COPY</span>
                    <h3 id="backup-webdav-title">WebDAV 异地备份</h3>
                  </div>
                  <div className="backup-webdav-head-side">
                    <span className="backup-webdav-state" data-tone={webdavStatusTone}>
                      <span className="backup-state-dot" data-tone={webdavStatusTone === 'ok' ? 'ok' : webdavStatusTone === 'danger' ? 'danger' : webdavStatusTone === 'running' ? 'running' : 'muted'} aria-hidden="true" />
                      {webdavStatusText}
                    </span>
                    <label className="backup-webdav-switch">
                      <input
                        type="checkbox"
                        checked={webdavForm.enabled}
                        onChange={(event) => updateWebDAV({ enabled: event.target.checked })}
                      />
                      <span>启用</span>
                    </label>
                  </div>
                </div>

                <p className="backup-webdav-intro">
                  可选能力，默认关闭。启用后只有本地备份成功并通过完整性校验，才会自动上传；远程失败不会改变本地备份状态。
                </p>

                <div className="backup-webdav-fields">
                  <label className="backup-field backup-webdav-url">
                    <span>服务器地址</span>
                    <input
                      value={webdavForm.url}
                      onChange={(event) => updateWebDAV({ url: event.target.value })}
                      placeholder="http://192.168.1.10:5005/dav"
                      spellCheck={false}
                      autoComplete="off"
                    />
                    <small>只允许 http/https；会拒绝内嵌凭据、查询参数、云元数据与链路本地地址。</small>
                  </label>
                  <label className="backup-field">
                    <span>用户名</span>
                    <input
                      value={webdavForm.username}
                      onChange={(event) => updateWebDAV({ username: event.target.value })}
                      placeholder="WebDAV 用户名"
                      autoComplete="username"
                      spellCheck={false}
                    />
                  </label>
                  <label className="backup-field">
                    <span>密码</span>
                    <input
                      type="password"
                      value={webdavForm.password}
                      onChange={(event) => updateWebDAV({ password: event.target.value })}
                      placeholder={overview.webdav.password_set ? '已设置，留空不修改' : '输入 WebDAV 密码'}
                      autoComplete="new-password"
                    />
                    <small>{overview.webdav.password_set ? '密码已加密保存，接口不会返回明文。' : '密码仅用于 WebDAV 请求，保存时加密。'}</small>
                  </label>
                  <label className="backup-field">
                    <span>远程备份目录</span>
                    <input
                      value={webdavForm.remoteDir}
                      onChange={(event) => updateWebDAV({ remoteDir: event.target.value })}
                      placeholder="/localhub-backups"
                      spellCheck={false}
                    />
                    <small>相对于服务器地址的路径；不存在时会尝试创建。</small>
                  </label>
                </div>

                {(webdavError || webdavNote) && (
                  <div className={webdavError ? 'network-targets-error' : 'backup-note'} role={webdavError ? 'alert' : 'status'}>
                    {webdavError ? <strong>WebDAV 操作未完成</strong> : null}
                    <p>{webdavError || webdavNote}</p>
                  </div>
                )}

                <div className="backup-webdav-status-row">
                  <div>
                    <strong>{webdavStatusText}</strong>
                    <span>
                      {overview.webdav.last_test_at
                        ? `最近测试：${formatBackupTime(overview.webdav.last_test_at)}`
                        : '尚未执行连接测试'}
                      {overview.webdav.last_test_error ? ` · ${overview.webdav.last_test_error}` : ''}
                    </span>
                  </div>
                  <div className="backup-webdav-actions">
                    <button
                      type="button"
                      className="ghost-button"
                      onClick={() => void testWebDAVConfig()}
                      disabled={webdavTesting || !webdavForm.url.trim() || !webdavForm.username.trim() || (!webdavForm.password && !overview.webdav.password_set)}
                    >
                      {webdavTesting ? '测试中…' : '测试连接'}
                    </button>
                    <button
                      type="button"
                      className="primary-button"
                      onClick={() => void saveWebDAVConfig()}
                      disabled={webdavSaving || !webdavDirty}
                    >
                      {webdavSaving ? '保存中…' : '保存配置'}
                    </button>
                  </div>
                </div>
                <p className="backup-panel-note">
                  远程状态独立记录在本地版本：未配置、等待上传、上传中、上传成功、上传失败。失败版本可单版本重试，不会重新创建本地备份。
                </p>
              </section>
            )}
          </>
        )}
      </div>
    </div>
  )
}
