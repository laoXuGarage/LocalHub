import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import {
  changePassword,
  changeUsername,
  checkUpdate,
  loadBackupOverview,
  loadBackupRestoreTasks,
  loadDockerContainers,
  loadDockerStatus,
  loadNetworkProbeRun,
  loadNetworkResults,
  loadNetworkStatus,
  loadNetworkTargets,
  loadSystemHealth,
  logout,
  runBackup,
  saveBackupSettings,
  saveBackupWebDAV,
  saveNetworkTargets,
  testBackupWebDAV,
  triggerNetworkProbe,
} from '../api'
import type {
  AuthStatus,
  BackupOverview,
  BackupScheduleMode,
  DockerContainersInfo,
  DockerStatusInfo,
  NetworkConfig,
  NetworkMode,
  NetworkProbeRun,
  NetworkProbeStatus,
  NetworkTarget,
  NetworkTargetKey,
  RestoreTask,
  SystemHealth,
  ThemeMode,
  UpdateCheck,
} from '../types'
import type { AutoDetectionResult } from '../autodetect'
import {
  backupStatusLabel,
  backupStatusTone,
  formatBackupBytes,
  formatBackupTime,
  restoreRollbackLabel,
  restoreTaskNeedsRescue,
  restoreTaskResultTitle,
  restoreTaskStateDescription,
  scheduleModeLabel,
  scheduleSummary,
  webdavStateLabel,
  webdavStateTone,
} from '../backup'
import { dockerStatusLabel, formatDockerCheckedAt } from '../docker'
import { explainError } from '../errors'
import { autoReasonText, autoStatusText, bookmarkAddressMode, bookmarkAddressShortLabel, networkEntryState, networkModeDescription, networkModeLabel, networkModes } from '../network'
import { probeHTTPLabel, probeStateLabel, probeStateTone } from '../probe'
import { buildSettingsAlerts, databaseLabel, dataLabel, formatUptime, healthLabel, healthTone, shortCommit } from '../settings'
import { ThemeSwitcher } from './ThemeSwitcher'
import {
  ArchiveIcon,
  CloseIcon,
  GithubIcon,
  KeyIcon,
  LogoutIcon,
  NetworkIcon,
  PencilIcon,
  RefreshIcon,
  ServerIcon,
  SettingsIcon,
  ShieldIcon,
  UserIcon,
} from './Icons'

export type SettingsTab = 'appearance' | 'network' | 'docker' | 'backup' | 'account' | 'system'

type Props = {
  isAdmin: boolean
  auth: AuthStatus | null
  themeMode: ThemeMode
  networkMode: NetworkMode
  autoPhase: 'idle' | 'probing' | 'checked'
  autoResult: AutoDetectionResult | null
  onThemeChange: (mode: ThemeMode) => void
  onNetworkModeChange: (mode: NetworkMode) => boolean
  onRecheck: () => Promise<void> | void
  onClose: () => void
  onOpenNetwork: () => void
  onOpenDocker: () => void
  onOpenBackup: () => void
  onOpenAccount: () => void
  onRefreshApp: (message: string) => void
  onBeginEditing: () => void
  initialTab?: SettingsTab
  checkUpdateOnOpen?: boolean
}

type BackupForm = {
  backupDir: string
  retention: string
  mode: BackupScheduleMode
  time: string
  weekday: string
  interval: string
}

type WebDAVForm = {
  enabled: boolean
  url: string
  username: string
  password: string
  remoteDir: string
}

const tabs: Array<{ id: SettingsTab; label: string; hint: string; icon: typeof NetworkIcon; adminOnly: boolean }> = [
  { id: 'appearance', label: '外观', hint: '主题与显示', icon: SettingsIcon, adminOnly: false },
  { id: 'network', label: '网络', hint: '模式与目标', icon: NetworkIcon, adminOnly: false },
  { id: 'docker', label: '服务', hint: 'Docker 只读连接', icon: ServerIcon, adminOnly: true },
  { id: 'backup', label: '备份', hint: '计划与 WebDAV', icon: ArchiveIcon, adminOnly: true },
  { id: 'account', label: '账户', hint: '登录与密码', icon: UserIcon, adminOnly: false },
  { id: 'system', label: '系统状态', hint: '版本与服务', icon: ShieldIcon, adminOnly: false },
]

function backupFormFromOverview(ov?: BackupOverview | null): BackupForm {
  return {
    backupDir: ov?.settings.backup_dir || '',
    retention: String(ov?.settings.retention ?? 7),
    mode: ov?.settings.schedule_mode || 'daily',
    time: ov?.settings.schedule_time || '03:00',
    weekday: String(ov?.settings.schedule_weekday ?? 0),
    interval: String(ov?.settings.interval_minutes ?? 1440),
  }
}

function webdavFormFromOverview(ov?: BackupOverview | null): WebDAVForm {
  return {
    enabled: Boolean(ov?.webdav.enabled),
    url: ov?.webdav.url || '',
    username: ov?.webdav.username || '',
    password: '',
    remoteDir: ov?.webdav.remote_dir || '/localhub-backups',
  }
}

function backupDirty(form: BackupForm, ov: BackupOverview | null): boolean {
  if (!ov) return false
  return (
    form.backupDir.trim() !== ov.settings.backup_dir ||
    Number(form.retention) !== ov.settings.retention ||
    form.mode !== ov.settings.schedule_mode ||
    form.time !== ov.settings.schedule_time ||
    Number(form.weekday) !== ov.settings.schedule_weekday ||
    Number(form.interval) !== ov.settings.interval_minutes
  )
}

function webdavDirty(form: WebDAVForm, ov: BackupOverview | null): boolean {
  if (!ov) return false
  return (
    form.enabled !== ov.webdav.enabled ||
    form.url.trim() !== ov.webdav.url ||
    form.username.trim() !== ov.webdav.username ||
    form.remoteDir.trim() !== ov.webdav.remote_dir ||
    form.password !== ''
  )
}

function timestamp(value?: string): string {
  if (!value) return '—'
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value
  return date.toLocaleString('zh-CN', { month: 'numeric', day: 'numeric', hour: '2-digit', minute: '2-digit', second: '2-digit' })
}

function errorText(error: unknown, fallback: string): string {
  return explainError(error, fallback).message
}

export function SettingsSheet({
  isAdmin,
  auth,
  themeMode,
  networkMode,
  autoPhase,
  autoResult,
  onThemeChange,
  onNetworkModeChange,
  onRecheck,
  onClose,
  onOpenNetwork,
  onOpenDocker,
  onOpenBackup,
  onOpenAccount,
  onRefreshApp,
  onBeginEditing,
  initialTab = 'appearance',
  checkUpdateOnOpen = false,
}: Props) {
  const [tab, setTab] = useState<SettingsTab>(initialTab)
  const [health, setHealth] = useState<SystemHealth | null>(null)
  const [network, setNetwork] = useState<NetworkProbeStatus | null>(null)
  const [targets, setTargets] = useState<NetworkConfig | null>(null)
  const [docker, setDocker] = useState<DockerStatusInfo | null>(null)
  const [containers, setContainers] = useState<DockerContainersInfo | null>(null)
  const [backup, setBackup] = useState<BackupOverview | null>(null)
  const [restore, setRestore] = useState<RestoreTask | null>(null)
  const [backupForm, setBackupForm] = useState<BackupForm>(() => backupFormFromOverview())
  const [webdavForm, setWebdavForm] = useState<WebDAVForm>(() => webdavFormFromOverview())
  const [loading, setLoading] = useState(true)
  const [busy, setBusy] = useState('')
  const [notice, setNotice] = useState('')
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [offline, setOffline] = useState(() => typeof navigator !== 'undefined' && navigator.onLine === false)
  const [probeRun, setProbeRun] = useState<NetworkProbeRun | null>(null)
  const [passwordNotice, setPasswordNotice] = useState('')
  const [passwordError, setPasswordError] = useState('')
  const [usernameNotice, setUsernameNotice] = useState('')
  const [usernameError, setUsernameError] = useState('')
  const [update, setUpdate] = useState<UpdateCheck | null>(null)
  const [updateBusy, setUpdateBusy] = useState(false)
  const [updateError, setUpdateError] = useState('')
  const [backupNotice, setBackupNotice] = useState('')
  const [backupError, setBackupError] = useState('')
  const [webdavNotice, setWebdavNotice] = useState('')
  const [webdavError, setWebdavError] = useState('')
  const firstTab = useRef<HTMLButtonElement>(null)
  const backupTouched = useRef(false)
  const webdavTouched = useRef(false)
  const backupWasRunning = useRef(false)

  const setPanelError = useCallback((key: string, message: string) => {
    setErrors((current) => ({ ...current, [key]: message }))
  }, [])

  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if (event.key === 'Escape') onClose()
    }
    document.addEventListener('keydown', onKey)
    const previousOverflow = document.body.style.overflow
    document.body.style.overflow = 'hidden'
    const timer = window.setTimeout(() => firstTab.current?.focus(), 80)
    return () => {
      document.removeEventListener('keydown', onKey)
      document.body.style.overflow = previousOverflow
      window.clearTimeout(timer)
    }
  }, [onClose])

  useEffect(() => {
    const onOnline = () => setOffline(false)
    const onOffline = () => setOffline(true)
    window.addEventListener('online', onOnline)
    window.addEventListener('offline', onOffline)
    return () => {
      window.removeEventListener('online', onOnline)
      window.removeEventListener('offline', onOffline)
    }
  }, [])

  const visibleTabs = tabs.filter((item) => !item.adminOnly || isAdmin)
  const activeTab = visibleTabs.some((item) => item.id === tab) ? tab : visibleTabs[0]?.id || 'appearance'

  const refreshAll = useCallback(
    async (showLoading = true, signal?: AbortSignal) => {
      if (showLoading) setLoading(true)
      const nextErrors: Record<string, string> = {}
      const requests: Promise<void>[] = [
        loadSystemHealth(signal)
          .then((value) => {
            if (!signal?.aborted) setHealth(value)
          })
          .catch((error: unknown) => {
            if (!signal?.aborted) nextErrors.health = errorText(error, '无法读取系统状态')
          }),
        (isAdmin ? loadNetworkResults(signal) : loadNetworkStatus(signal))
          .then((value) => {
            if (!signal?.aborted) setNetwork(value)
          })
          .catch((error: unknown) => {
            if (!signal?.aborted) nextErrors.network = errorText(error, '无法读取网络状态')
          }),
      ]
      if (isAdmin) {
        requests.push(
          loadNetworkTargets(signal)
            .then((value) => {
              if (!signal?.aborted) setTargets(value)
            })
            .catch((error: unknown) => {
              if (!signal?.aborted) nextErrors.targets = errorText(error, '无法读取网络目标')
            }),
          Promise.allSettled([loadDockerStatus(signal), loadDockerContainers(signal)])
            .then(([statusResult, listResult]) => {
              if (signal?.aborted) return
              if (statusResult.status === 'fulfilled') setDocker(statusResult.value)
              else nextErrors.docker = errorText(statusResult.reason, '无法读取 Docker 状态')
              if (listResult.status === 'fulfilled') setContainers(listResult.value)
              else if (!nextErrors.docker) nextErrors.docker = errorText(listResult.reason, '无法读取容器')
            }),
          loadBackupOverview(signal)
            .then((value) => {
              if (signal?.aborted) return
              setBackup(value)
              if (!backupTouched.current) setBackupForm(backupFormFromOverview(value))
              if (!webdavTouched.current) setWebdavForm(webdavFormFromOverview(value))
            })
            .catch((error: unknown) => {
              if (!signal?.aborted) nextErrors.backup = errorText(error, '无法读取备份状态')
            }),
          loadBackupRestoreTasks(signal)
            .then((value) => {
              if (!signal?.aborted) setRestore(value.items[0] || null)
            })
            .catch(() => {
              /* 恢复任务状态是辅助信息，不阻塞设置页。 */
            }),
        )
      }
      await Promise.allSettled(requests)
      if (signal?.aborted) return
      setErrors(nextErrors)
      setLoading(false)
    },
    [isAdmin],
  )

  useEffect(() => {
    const controller = new AbortController()
    void refreshAll(true, controller.signal)
    return () => controller.abort()
  }, [refreshAll])

  const alerts = useMemo(
    () => buildSettingsAlerts({ health, docker, network, backup, restore, offline }),
    [health, docker, network, backup, restore, offline],
  )

  // 手动或计划备份执行期间保持最近状态更新，结束后自动停止轮询。
  useEffect(() => {
    if (!isAdmin || !backup?.running) return
    let cancelled = false
    const timer = window.setInterval(() => {
      if (!cancelled) void refreshAll(false)
    }, 1500)
    return () => {
      cancelled = true
      window.clearInterval(timer)
    }
  }, [isAdmin, backup?.running, refreshAll])

  // 执行结束后用结果替换“正在执行”提示，避免状态与提示互相矛盾。
  useEffect(() => {
    if (backup?.running) {
      backupWasRunning.current = true
      return
    }
    if (!backupWasRunning.current) return
    backupWasRunning.current = false
    if (backup?.last_run?.status === 'failed') {
      setBackupNotice('')
      setBackupError(backup.last_run.error || '备份失败')
    } else if (backup?.last_run) {
      setBackupError('')
      setBackupNotice(`备份已完成：${backup.last_run.id}`)
    }
  }, [backup?.running, backup?.last_run?.id, backup?.last_run?.status, backup?.last_run?.error])

  const backupChanged = backupDirty(backupForm, backup)
  const webdavChanged = webdavDirty(webdavForm, backup)

  function switchTab(next: SettingsTab) {
    setTab(next)
    setNotice('')
  }

  function chooseNetworkMode(next: NetworkMode) {
    const stored = onNetworkModeChange(next)
    setNotice(stored ? `已切换为 ${networkModeLabel(next)}，仅保存在当前浏览器` : '浏览器存储不可用，模式仅在本次会话有效')
  }

  async function saveTargets(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!targets || busy) return
    const enabled = targets.targets.filter((item) => item.enabled)
    if (enabled.length === 0) {
      setPanelError('targets', '至少需要启用一个探测目标')
      return
    }
    const missing = enabled.find((item) => item.address.trim() === '')
    if (missing) {
      setPanelError('targets', `请填写「${missing.label}」地址，或关闭该目标`)
      return
    }
    setBusy('targets')
    setPanelError('targets', '')
    try {
      const saved = await saveNetworkTargets(
        targets.targets.map((item) => ({ key: item.key, address: item.address.trim(), enabled: item.enabled })),
      )
      setTargets(saved)
      setNotice('网络目标已保存')
      if (networkMode === 'auto') void onRecheck()
      await refreshAll(false)
    } catch (error) {
      setPanelError('targets', errorText(error, '保存网络目标失败'))
    } finally {
      setBusy('')
    }
  }

  function updateTarget(key: NetworkTargetKey, patch: Partial<NetworkTarget>) {
    setTargets((current) => {
      if (!current) return current
      return { ...current, targets: current.targets.map((item) => (item.key === key ? { ...item, ...patch } : item)) }
    })
  }

  async function refreshNetwork() {
    setBusy('network-refresh')
    setPanelError('network', '')
    try {
      const value = isAdmin ? await loadNetworkResults() : await loadNetworkStatus()
      setNetwork(value)
      setNotice('网络状态已刷新')
    } catch (error) {
      setPanelError('network', errorText(error, '刷新网络状态失败'))
    } finally {
      setBusy('')
    }
  }

  async function startProbe() {
    if (!isAdmin || busy) return
    setBusy('probe')
    setPanelError('probe', '')
    try {
      const run = await triggerNetworkProbe()
      setProbeRun(run)
    } catch (error) {
      setPanelError('probe', errorText(error, '启动网络探测失败'))
      setBusy('')
    }
  }

  useEffect(() => {
    if (!probeRun || probeRun.status !== 'running') return
    let cancelled = false
    const controller = new AbortController()
    let timer = 0
    const started = Date.now()
    const poll = async () => {
      if (Date.now() - started > 15000) {
        if (!cancelled) {
          setPanelError('probe', '探测状态读取超时，请重新刷新')
          setBusy('')
          setProbeRun(null)
        }
        return
      }
      try {
        const next = await loadNetworkProbeRun(probeRun.id, controller.signal)
        if (cancelled) return
        setProbeRun(next)
        if (next.status === 'completed') {
          setNotice(`探测完成：${next.results.filter((item) => item.status === 'success').length}/${next.results.length} 个目标成功`)
          setBusy('')
          void refreshAll(false)
          return
        }
        timer = window.setTimeout(poll, 700)
      } catch (error) {
        if (cancelled) return
        setPanelError('probe', errorText(error, '读取探测结果失败'))
        setBusy('')
        setProbeRun(null)
      }
    }
    timer = window.setTimeout(poll, 300)
    return () => {
      cancelled = true
      controller.abort()
      window.clearTimeout(timer)
    }
  }, [probeRun, refreshAll, setPanelError])

  async function refreshDocker() {
    if (!isAdmin) return
    setBusy('docker')
    setPanelError('docker', '')
    try {
      const [status, list] = await Promise.all([loadDockerStatus(), loadDockerContainers()])
      setDocker(status)
      setContainers(list)
      setNotice('Docker 状态已刷新')
    } catch (error) {
      setPanelError('docker', errorText(error, '刷新 Docker 状态失败'))
    } finally {
      setBusy('')
    }
  }

  function updateBackup(patch: Partial<BackupForm>) {
    backupTouched.current = true
    setBackupForm((current) => ({ ...current, ...patch }))
    setBackupNotice('')
    setBackupError('')
  }

  async function saveBackupPlan() {
    if (busy) return
    setBusy('backup-save')
    setBackupError('')
    setBackupNotice('')
    try {
      const saved = await saveBackupSettings({
        backup_dir: backupForm.backupDir.trim(),
        retention: Number(backupForm.retention),
        schedule_mode: backupForm.mode,
        schedule_time: backupForm.time,
        schedule_weekday: Number(backupForm.weekday),
        interval_minutes: Number(backupForm.interval),
      })
      backupTouched.current = false
      setBackupForm({
        backupDir: saved.backup_dir,
        retention: String(saved.retention),
        mode: saved.schedule_mode,
        time: saved.schedule_time,
        weekday: String(saved.schedule_weekday),
        interval: String(saved.interval_minutes),
      })
      setBackupNotice('备份计划已保存')
      await refreshAll(false)
    } catch (error) {
      setBackupError(errorText(error, '保存备份计划失败'))
    } finally {
      setBusy('')
    }
  }

  async function startManualBackup() {
    if (busy || backup?.running) return
    setBusy('backup-run')
    setBackupError('')
    setBackupNotice('')
    try {
      const run = await runBackup()
      if (run.status === 'success') {
        setBackupNotice(`备份已完成：${run.id}`)
      } else if (run.status === 'failed') {
        setBackupError(run.error || '备份失败')
      } else {
        setBackupNotice('已启动手动备份，正在执行')
      }
      await refreshAll(false)
      window.setTimeout(() => void refreshAll(false, undefined), 1200)
    } catch (error) {
      setBackupError(errorText(error, '启动备份失败'))
    } finally {
      setBusy('')
    }
  }

  function updateWebDAV(patch: Partial<WebDAVForm>) {
    webdavTouched.current = true
    setWebdavForm((current) => ({ ...current, ...patch }))
    setWebdavNotice('')
    setWebdavError('')
  }

  async function saveWebDAV() {
    if (busy) return
    setBusy('webdav-save')
    setWebdavError('')
    setWebdavNotice('')
    try {
      const saved = await saveBackupWebDAV({
        enabled: webdavForm.enabled,
        url: webdavForm.url.trim(),
        username: webdavForm.username.trim(),
        password: webdavForm.password,
        remote_dir: webdavForm.remoteDir.trim(),
      })
      webdavTouched.current = false
      setWebdavForm((current) => ({
        ...current,
        enabled: saved.enabled,
        url: saved.url,
        username: saved.username,
        password: '',
        remoteDir: saved.remote_dir,
      }))
      setWebdavNotice('WebDAV 配置已保存；空密码不会覆盖已保存密码')
      await refreshAll(false)
    } catch (error) {
      setWebdavError(errorText(error, '保存 WebDAV 配置失败'))
    } finally {
      setBusy('')
    }
  }

  async function testWebDAV() {
    if (busy) return
    setBusy('webdav-test')
    setWebdavError('')
    setWebdavNotice('')
    try {
      const result = await testBackupWebDAV({
        enabled: webdavForm.enabled,
        url: webdavForm.url.trim(),
        username: webdavForm.username.trim(),
        password: webdavForm.password,
        remote_dir: webdavForm.remoteDir.trim(),
      })
      if (result.ok) setWebdavNotice(result.message)
      else setWebdavError(result.message || 'WebDAV 连接测试失败')
      await refreshAll(false)
    } catch (error) {
      setWebdavError(errorText(error, 'WebDAV 连接测试失败'))
    } finally {
      setBusy('')
    }
  }

  async function submitUsername(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (busy) return
    const form = event.currentTarget
    const data = new FormData(form)
    setBusy('username')
    setUsernameError('')
    setUsernameNotice('')
    try {
      await changeUsername(String(data.get('username_current_password') || ''), String(data.get('new_username') || ''))
      form.reset()
      setUsernameNotice('账号已修改')
      onRefreshApp('账号已修改')
    } catch (error) {
      setUsernameError(errorText(error, '修改账号失败'))
    } finally {
      setBusy('')
    }
  }

  const runUpdateCheck = useCallback(async () => {
    if (updateBusy) return
    setUpdateBusy(true)
    setUpdateError('')
    try {
      const result = await checkUpdate()
      setUpdate(result)
      if (result.error) setUpdateError(result.error)
    } catch (error) {
      setUpdateError(errorText(error, '检查更新失败'))
    } finally {
      setUpdateBusy(false)
    }
  }, [updateBusy])

  useEffect(() => {
    setTab(initialTab)
  }, [initialTab])

  useEffect(() => {
    if (checkUpdateOnOpen) void runUpdateCheck()
  }, [checkUpdateOnOpen, runUpdateCheck])

  async function submitPassword(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (busy) return
    const form = event.currentTarget
    const data = new FormData(form)
    setBusy('password')
    setPasswordError('')
    setPasswordNotice('')
    try {
      await changePassword(String(data.get('current_password') || ''), String(data.get('new_password') || ''))
      form.reset()
      setPasswordNotice('密码已修改，其他设备需要重新登录')
      onRefreshApp('密码已修改')
    } catch (error) {
      setPasswordError(errorText(error, '修改密码失败'))
    } finally {
      setBusy('')
    }
  }

  async function doLogout() {
    if (busy) return
    setBusy('logout')
    setPasswordError('')
    try {
      await logout()
      onRefreshApp('已退出登录，仅显示公开书签')
      onClose()
    } catch (error) {
      setPasswordError(errorText(error, '退出登录失败'))
    } finally {
      setBusy('')
    }
  }

  const currentNetworkEntry = networkEntryState(networkMode, autoResult?.status ?? null, autoPhase === 'probing')
  const networkTone = currentNetworkEntry.tone === 'unknown' || currentNetworkEntry.tone === 'probing' ? 'warn' : 'ok'
  const addressMode = bookmarkAddressMode(networkMode, autoResult?.status ?? null, autoPhase === 'probing')
  const dockerTone = docker?.status === 'connected' ? 'ok' : docker?.status === 'unknown' ? 'warn' : docker ? 'danger' : 'muted'
  const backupTone = backup?.last_run ? backupStatusTone(backup.last_run.status) : 'muted'
  const healthState = healthTone(health)

  return (
    <div className="sheet-layer settings-layer" role="presentation" onMouseDown={(event) => event.target === event.currentTarget && onClose()}>
      <div className="settings-sheet" role="dialog" aria-modal="true" aria-labelledby="settings-title">
        <div className="sheet-handle" aria-hidden="true" />
        <header className="sheet-head settings-head">
          <div>
            <p className="eyebrow">LOCALHUB SETTINGS</p>
            <h2 id="settings-title">系统设置</h2>
            <p className="settings-subtitle">外观、网络、Docker、备份、账户与运行状态集中管理。</p>
          </div>
          <div className="settings-head-actions">
            <button
              type="button"
              className="quiet-button settings-refresh"
              onClick={() => void refreshAll(true)}
              disabled={loading}
            >
              <RefreshIcon size={15} />
              {loading ? '读取中…' : '刷新状态'}
            </button>
            <button type="button" className="sheet-close" onClick={onClose} aria-label="关闭系统设置">
              <CloseIcon size={18} />
            </button>
          </div>
        </header>

        <div className="settings-summary" data-tone={healthState}>
          <div className="settings-summary-main">
            <span className="settings-status-orb" data-tone={healthState} aria-hidden="true" />
            <div>
              <strong>{healthLabel(health)}</strong>
              <span>
                {health ? `v${health.version.replace(/^v/, '')} · ${shortCommit(health.commit)} · 已运行 ${formatUptime(health.uptime_seconds)}` : '等待读取 /health'}
              </span>
            </div>
          </div>
          <div className="settings-summary-meta">
            <span>{databaseLabel(health)}数据库</span>
            <span>数据目录{dataLabel(health)}</span>
            <span>{alerts.length > 0 ? `${alerts.length} 条系统提醒` : '无系统提醒'}</span>
          </div>
        </div>

        {alerts.length > 0 && (
          <section className="settings-alert-zone" aria-label="系统提醒">
            <div className="settings-alert-title">
              <span>系统提醒</span>
              <small>来自健康检查、网络、Docker、备份与恢复状态</small>
            </div>
            <div className="settings-alert-list">
              {alerts.map((alert) => (
                <article className="settings-alert" data-severity={alert.severity} key={alert.key}>
                  <span className="settings-alert-dot" aria-hidden="true" />
                  <div>
                    <strong>{alert.title}</strong>
                    <p>{alert.detail}</p>
                  </div>
                  <span className="settings-alert-source">{alert.source}</span>
                </article>
              ))}
            </div>
          </section>
        )}

        <div className="settings-layout">
          <nav className="settings-nav" aria-label="设置分类" role="tablist">
            {visibleTabs.map((item, index) => {
              const Icon = item.icon
              return (
                <button
                  key={item.id}
                  ref={index === 0 ? firstTab : undefined}
                  type="button"
                  role="tab"
                  aria-selected={activeTab === item.id}
                  className={`settings-nav-item${activeTab === item.id ? ' is-active' : ''}`}
                  onClick={() => switchTab(item.id)}
                >
                  <Icon size={17} />
                  <span>
                    <strong>{item.label}</strong>
                    <small>{item.hint}</small>
                  </span>
                </button>
              )
            })}
          </nav>

          <div className="settings-content">
            {notice && <p className="form-message form-message--ok settings-notice">{notice}</p>}

            {activeTab === 'appearance' && (
              <section className="settings-panel" aria-labelledby="settings-appearance-title">
                <header className="settings-panel-head">
                  <div>
                    <p className="eyebrow">APPEARANCE</p>
                    <h3 id="settings-appearance-title">外观</h3>
                    <p>主题仅保存在当前浏览器；AUTO 跟随系统深浅色。</p>
                  </div>
                  <span className="settings-chip" data-tone="ok">{themeMode.toUpperCase()}</span>
                </header>
                <div className="settings-card settings-theme-card">
                  <ThemeSwitcher mode={themeMode} onChange={onThemeChange} />
                  <div className="settings-theme-preview" aria-hidden="true">
                    <span className="settings-theme-window">
                      <i />
                      <i />
                      <i />
                    </span>
                    <span className="settings-theme-lines">
                      <b />
                      <b />
                      <b />
                    </span>
                  </div>
                </div>
                <p className="settings-footnote">顶部栏、书签网格与所有设置面板共用同一套主题变量。</p>
                {isAdmin && (
                  <div className="settings-card">
                    <div className="settings-subhead settings-subhead--inside">
                      <div>
                        <h4>首页编辑</h4>
                        <p>添加、删除、排序与调整卡片尺寸，保存后立即生效。</p>
                      </div>
                      <PencilIcon size={18} />
                    </div>
                    <div className="settings-action-row">
                      <button
                        type="button"
                        className="primary-button"
                        onClick={() => {
                          onClose()
                          onBeginEditing()
                        }}
                      >
                        进入编辑首页
                      </button>
                    </div>
                  </div>
                )}
              </section>
            )}

            {activeTab === 'network' && (
              <section className="settings-panel" aria-labelledby="settings-network-title">
                <header className="settings-panel-head">
                  <div>
                    <p className="eyebrow">NETWORK</p>
                    <h3 id="settings-network-title">网络模式</h3>
                    <p>手动模式优先；AUTO 使用已启用的路由器、旁路由和 NAS 做 HTTP 探测。</p>
                  </div>
                  <span className="settings-chip" data-tone={networkTone}>
                    {currentNetworkEntry.label}
                  </span>
                </header>

                <div className="settings-mode-grid" role="radiogroup" aria-label="网络模式">
                  {networkModes.map((mode) => (
                    <button
                      key={mode}
                      type="button"
                      role="radio"
                      aria-checked={networkMode === mode}
                      className={`settings-mode${networkMode === mode ? ' is-active' : ''}`}
                      onClick={() => chooseNetworkMode(mode)}
                    >
                      <strong>{networkModeLabel(mode)}</strong>
                      <span>{networkModeDescription(mode)}</span>
                    </button>
                  ))}
                </div>

                <div className="settings-inline-row">
                  <div>
                    <strong>自动判断</strong>
                    <span>
                      {autoPhase === 'probing'
                        ? '正在判断当前网络…'
                        : autoResult
                          ? `${autoStatusText(autoResult.status)} · ${autoReasonText(autoResult.reason)}`
                          : '尚未完成自动判断'}
                    </span>
                    <small>书签当前使用{bookmarkAddressShortLabel(addressMode)}</small>
                  </div>
                  <button type="button" className="quiet-button" onClick={() => void onRecheck()} disabled={autoPhase === 'probing'}>
                    <RefreshIcon size={14} />
                    {autoPhase === 'probing' ? '判断中…' : '重新判断'}
                  </button>
                </div>

                <div className="settings-subhead">
                  <div>
                    <h4>探测目标</h4>
                    <p>地址支持 IPv4、IPv6 或主机名；不要填写协议、端口或路径。</p>
                  </div>
                  <span className="settings-chip">{isAdmin ? '管理员可编辑' : '只读'}</span>
                </div>
                {errors.targets && <p className="form-message form-message--error" role="alert">{errors.targets}</p>}
                {targets ? (
                  <form className="settings-target-form" onSubmit={saveTargets}>
                    {targets.targets.map((target) => (
                      <div className="settings-target-row" key={target.key}>
                        <label className="network-target-toggle">
                          <input
                            type="checkbox"
                            checked={target.enabled}
                            disabled={!isAdmin || Boolean(busy)}
                            onChange={(event) => updateTarget(target.key, { enabled: event.target.checked })}
                          />
                          <span className={`network-switch${target.enabled ? ' is-on' : ''}`} aria-hidden="true" />
                          <strong>{target.label}</strong>
                        </label>
                        <input
                          type="text"
                          value={target.address}
                          disabled={!isAdmin || Boolean(busy) || !target.enabled}
                          placeholder={target.enabled ? 'IP 或主机名' : '未启用'}
                          onChange={(event) => updateTarget(target.key, { address: event.target.value })}
                          aria-label={`${target.label}地址`}
                          autoComplete="off"
                          spellCheck={false}
                        />
                      </div>
                    ))}
                    <div className="settings-action-row">
                      {isAdmin && (
                        <button type="submit" className="primary-button" disabled={Boolean(busy)}>
                          {busy === 'targets' ? '保存中…' : '保存网络目标'}
                        </button>
                      )}
                      <button type="button" className="quiet-button" onClick={() => void refreshNetwork()}>
                        <RefreshIcon size={14} />
                        刷新网络状态
                      </button>
                    </div>
                  </form>
                ) : (
                  <p className="settings-footnote">管理员登录后可编辑探测目标。</p>
                )}

                {errors.network && <p className="form-message form-message--error" role="alert">{errors.network}</p>}
                {network && (
                  <div className="settings-service-list settings-network-list">
                    {network.targets.map((item) => (
                      <article className="settings-service-row" key={item.key} data-tone={probeStateTone(item.status) === 'success' ? 'ok' : probeStateTone(item.status) === 'failure' ? 'danger' : 'muted'}>
                        <span className="settings-service-dot" aria-hidden="true" />
                        <div>
                          <strong>{item.label}</strong>
                          <span>{probeStateLabel(item.status)}{probeHTTPLabel(item.http_status) ? ` · ${probeHTTPLabel(item.http_status)}` : ''}</span>
                        </div>
                        <time>{timestamp(item.checked_at)}</time>
                      </article>
                    ))}
                  </div>
                )}
                <div className="settings-action-row settings-action-row--end">
                  <button type="button" className="quiet-button" onClick={onOpenNetwork}>打开网络面板</button>
                  {isAdmin && (
                    <button type="button" className="quiet-button" onClick={() => void startProbe()} disabled={Boolean(busy) || probeRun?.status === 'running'}>
                      {busy === 'probe' || probeRun?.status === 'running' ? '探测中…' : '手动探测'}
                    </button>
                  )}
                </div>
                {errors.probe && <p className="form-message form-message--error" role="alert">{errors.probe}</p>}
              </section>
            )}

            {activeTab === 'docker' && isAdmin && (
              <section className="settings-panel" aria-labelledby="settings-docker-title">
                <header className="settings-panel-head">
                  <div>
                    <p className="eyebrow">DOCKER</p>
                    <h3 id="settings-docker-title">Docker 只读连接</h3>
                    <p>连接由部署环境变量指向 Docker Socket；界面不接收 Socket 路径，也不提供容器管理。</p>
                  </div>
                  <span className="settings-chip" data-tone={dockerTone}>{docker ? dockerStatusLabel(docker.status) : '读取中'}</span>
                </header>
                {errors.docker && <p className="form-message form-message--error" role="alert">{errors.docker}</p>}
                <div className="settings-card settings-docker-card">
                  <div className="settings-kv-grid">
                    <div><span>连接状态</span><strong>{docker ? dockerStatusLabel(docker.status) : '—'}</strong></div>
                    <div><span>只读权限</span><strong>{docker?.read_only ? '已启用' : '—'}</strong></div>
                    <div><span>API 版本</span><strong>{docker?.api_version || '未返回'}</strong></div>
                    <div><span>最近检查</span><strong>{formatDockerCheckedAt(docker?.checked_at)}</strong></div>
                  </div>
                  <p className="settings-card-copy">{docker?.message || '尚未读取 Docker 状态。'}</p>
                  <div className="settings-docker-counts">
                    {containers ? (
                      <>
                        <span><b>{containers.counts.total}</b> 容器</span>
                        <span><b>{containers.counts.running}</b> 运行中</span>
                        <span><b>{containers.counts.stopped}</b> 已停止</span>
                        <span><b>{containers.counts.error}</b> 异常</span>
                      </>
                    ) : (
                      <span>容器列表未读取</span>
                    )}
                  </div>
                  {containers && (containers.truncated || (containers.skipped ?? 0) > 0) && <p className="settings-footnote">容器列表已截断或跳过 {containers.skipped ?? 0} 项。</p>}
                  <div className="settings-action-row">
                    <button type="button" className="quiet-button" onClick={() => void refreshDocker()} disabled={Boolean(busy)}>
                      <RefreshIcon size={14} />
                      {busy === 'docker' ? '刷新中…' : '刷新连接与容器'}
                    </button>
                    <button type="button" className="quiet-button" onClick={onOpenDocker}>查看容器列表</button>
                  </div>
                </div>
                <p className="settings-footnote">配置入口：在 Compose 中设置 <code>LOCALHUB_DOCKER_API_URL</code>、超时和刷新间隔；Socket 只读挂载，客户端只发起 GET 请求。</p>
              </section>
            )}

            {activeTab === 'backup' && isAdmin && (
              <section className="settings-panel" aria-labelledby="settings-backup-title">
                <header className="settings-panel-head">
                  <div>
                    <p className="eyebrow">BACKUP</p>
                    <h3 id="settings-backup-title">备份设置</h3>
                    <p>计划、保留数量、手动备份与 WebDAV 异地备份；历史恢复仍在备份面板中操作。</p>
                  </div>
                  <span className="settings-chip" data-tone={backupTone}>
                    {backup?.last_run ? backupStatusLabel(backup.last_run.status) : '尚无记录'}
                  </span>
                </header>
                {errors.backup && <p className="form-message form-message--error" role="alert">{errors.backup}</p>}

                <div className="settings-card">
                  <div className="settings-subhead settings-subhead--inside">
                    <div>
                      <h4>本地计划</h4>
                      <p>{scheduleSummary(backupForm.mode, backupForm.time, Number(backupForm.weekday), Number(backupForm.interval))}</p>
                    </div>
                    {backup?.next_run_at && <span className="settings-chip">下次 {formatBackupTime(backup.next_run_at)}</span>}
                  </div>
                  <div className="settings-form-grid">
                    <label>
                      备份目录
                      <input type="text" value={backupForm.backupDir} onChange={(event) => updateBackup({ backupDir: event.target.value })} spellCheck={false} />
                    </label>
                    <label>
                      保留版本
                      <input type="number" min="1" max="100" value={backupForm.retention} onChange={(event) => updateBackup({ retention: event.target.value })} />
                    </label>
                    <label>
                      计划模式
                      <select value={backupForm.mode} onChange={(event) => updateBackup({ mode: event.target.value as BackupScheduleMode })}>
                        {(['daily', 'weekly', 'interval', 'manual'] as BackupScheduleMode[]).map((mode) => (
                          <option value={mode} key={mode}>{scheduleModeLabel(mode)}</option>
                        ))}
                      </select>
                    </label>
                    {(backupForm.mode === 'daily' || backupForm.mode === 'weekly') && (
                      <label>
                        备份时间
                        <input type="time" value={backupForm.time} onChange={(event) => updateBackup({ time: event.target.value })} />
                      </label>
                    )}
                    {backupForm.mode === 'weekly' && (
                      <label>
                        星期
                        <select value={backupForm.weekday} onChange={(event) => updateBackup({ weekday: event.target.value })}>
                          {['周日', '周一', '周二', '周三', '周四', '周五', '周六'].map((label, index) => (
                            <option value={String(index)} key={label}>{label}</option>
                          ))}
                        </select>
                      </label>
                    )}
                    {backupForm.mode === 'interval' && (
                      <label>
                        间隔（分钟）
                        <input type="number" min="60" max="10080" value={backupForm.interval} onChange={(event) => updateBackup({ interval: event.target.value })} />
                      </label>
                    )}
                  </div>
                  <div className="settings-action-row">
                    <button type="button" className="primary-button" onClick={() => void saveBackupPlan()} disabled={Boolean(busy) || !backupChanged}>
                      {busy === 'backup-save' ? '保存中…' : '保存备份计划'}
                    </button>
                    <button type="button" className="quiet-button" onClick={() => void startManualBackup()} disabled={Boolean(busy) || Boolean(backup?.running)}>
                      <ArchiveIcon size={14} />
                      {backup?.running ? '备份执行中…' : '立即备份'}
                    </button>
                  </div>
                  {backupNotice && <p className="form-message form-message--ok">{backupNotice}</p>}
                  {backupError && <p className="form-message form-message--error" role="alert">{backupError}</p>}
                </div>

                <div className="settings-card">
                  <div className="settings-subhead settings-subhead--inside">
                    <div>
                      <h4>最近备份</h4>
                      <p>来自现有备份记录，不额外维护通知日志。</p>
                    </div>
                    <span className="settings-chip" data-tone={backupTone}>{backup?.last_run ? backupStatusLabel(backup.last_run.status) : '无记录'}</span>
                  </div>
                  {backup?.last_run ? (
                    <div className="settings-kv-grid">
                      <div><span>备份版本</span><strong>{backup.last_run.id}</strong></div>
                      <div><span>完成时间</span><strong>{formatBackupTime(backup.last_run.finished_at || backup.last_run.started_at)}</strong></div>
                      <div><span>文件大小</span><strong>{formatBackupBytes(backup.last_run.size_bytes)}</strong></div>
                      <div><span>失败原因</span><strong>{backup.last_run.error || '—'}</strong></div>
                    </div>
                  ) : <p className="settings-card-copy">还没有备份记录。</p>}
                  {backup?.directory && (
                    <p className="settings-footnote">
                      备份目录 {backup.directory.path} · {backup.directory.writable ? '可写' : '不可写'} · 成功 {backup.success_count} / 失败 {backup.failed_count}
                    </p>
                  )}
                  {restore && (
                    <div className="settings-restore-note" data-severe={restoreTaskNeedsRescue(restore)}>
                      <strong>{restoreTaskResultTitle(restore)}</strong>
                      <span>{restoreTaskStateDescription(restore)}</span>
                      {restore.rollback_status && <small>回滚：{restoreRollbackLabel(restore.rollback_status)}</small>}
                    </div>
                  )}
                  <div className="settings-action-row">
                    <button type="button" className="quiet-button" onClick={onOpenBackup}>打开备份与恢复</button>
                  </div>
                </div>

                <div className="settings-card">
                  <div className="settings-subhead settings-subhead--inside">
                    <div>
                      <h4>WebDAV 异地备份</h4>
                      <p>可选能力；远程失败不会改变本地备份状态。</p>
                    </div>
                    <span className="settings-chip" data-tone={webdavStateTone(backup?.webdav.state) === 'ok' ? 'ok' : webdavStateTone(backup?.webdav.state) === 'danger' ? 'danger' : 'warn'}>
                      {webdavStateLabel(backup?.webdav.state)}
                    </span>
                  </div>
                  <label className="settings-switch-row">
                    <input type="checkbox" checked={webdavForm.enabled} onChange={(event) => updateWebDAV({ enabled: event.target.checked })} />
                    <span className={`network-switch${webdavForm.enabled ? ' is-on' : ''}`} aria-hidden="true" />
                    <span>启用 WebDAV 上传</span>
                  </label>
                  <div className="settings-form-grid">
                    <label>
                      服务器地址
                      <input type="url" value={webdavForm.url} onChange={(event) => updateWebDAV({ url: event.target.value })} placeholder="https://dav.example.com/path" spellCheck={false} />
                    </label>
                    <label>
                      用户名
                      <input type="text" value={webdavForm.username} onChange={(event) => updateWebDAV({ username: event.target.value })} autoComplete="username" spellCheck={false} />
                    </label>
                    <label>
                      密码
                      <input type="password" value={webdavForm.password} onChange={(event) => updateWebDAV({ password: event.target.value })} placeholder={backup?.webdav.password_set ? '已保存，留空不覆盖' : '输入密码'} autoComplete="new-password" />
                    </label>
                    <label>
                      远程目录
                      <input type="text" value={webdavForm.remoteDir} onChange={(event) => updateWebDAV({ remoteDir: event.target.value })} spellCheck={false} />
                    </label>
                  </div>
                  {backup?.webdav.last_test_error && <p className="form-message form-message--error">{backup.webdav.last_test_error}</p>}
                  <div className="settings-action-row">
                    <button type="button" className="primary-button" onClick={() => void saveWebDAV()} disabled={Boolean(busy) || !webdavChanged}>
                      {busy === 'webdav-save' ? '保存中…' : '保存 WebDAV'}
                    </button>
                    <button type="button" className="quiet-button" onClick={() => void testWebDAV()} disabled={Boolean(busy)}>
                      {busy === 'webdav-test' ? '测试中…' : '连接测试'}
                    </button>
                  </div>
                  {webdavNotice && <p className="form-message form-message--ok">{webdavNotice}</p>}
                  {webdavError && <p className="form-message form-message--error" role="alert">{webdavError}</p>}
                </div>
              </section>
            )}

            {activeTab === 'account' && (
              <section className="settings-panel" aria-labelledby="settings-account-title">
                <header className="settings-panel-head">
                  <div>
                    <p className="eyebrow">ACCOUNT</p>
                    <h3 id="settings-account-title">账户安全</h3>
                    <p>单管理员模式；不提供注册、多管理员或 2FA。</p>
                  </div>
                  <span className="settings-chip" data-tone={auth?.authenticated ? 'ok' : 'warn'}>{auth?.authenticated ? '已登录' : '访客'}</span>
                </header>
                {auth?.authenticated ? (
                  <>
                    <div className="settings-account-card">
                      <span className="settings-account-avatar" aria-hidden="true">{Array.from(auth.username || 'A')[0].toUpperCase()}</span>
                      <div>
                        <strong>{auth.username || 'admin'}</strong>
                        <span>管理员 · 会话有效至 {timestamp(auth.session_expires_at)}</span>
                      </div>
                      <span className="role-chip">ADMIN</span>
                    </div>
                    <div className="settings-card">
                      <div className="settings-subhead settings-subhead--inside">
                        <div>
                          <h4>修改账号</h4>
                          <p>账号 1–64 字节，不能包含空白字符。</p>
                        </div>
                        <UserIcon size={18} />
                      </div>
                      <form className="settings-password-form" onSubmit={submitUsername}>
                        <label>
                          当前密码
                          <input name="username_current_password" type="password" autoComplete="current-password" required disabled={Boolean(busy)} />
                        </label>
                        <label>
                          新账号
                          <input name="new_username" type="text" autoComplete="username" defaultValue={auth?.username || 'admin'} minLength={1} maxLength={64} required disabled={Boolean(busy)} />
                        </label>
                        <button type="submit" className="primary-button" disabled={Boolean(busy)}>
                          {busy === 'username' ? '处理中…' : '保存新账号'}
                        </button>
                      </form>
                      {usernameNotice && <p className="form-message form-message--ok">{usernameNotice}</p>}
                      {usernameError && <p className="form-message form-message--error" role="alert">{usernameError}</p>}
                    </div>
                    <div className="settings-card">
                      <div className="settings-subhead settings-subhead--inside">
                        <div>
                          <h4>修改密码</h4>
                          <p>新密码任意非空，最长 72 字节；修改后其他设备会话会被注销。</p>
                        </div>
                        <KeyIcon size={18} />
                      </div>
                      <form className="settings-password-form" onSubmit={submitPassword}>
                        <label>
                          当前密码
                          <input name="current_password" type="password" autoComplete="current-password" required disabled={Boolean(busy)} />
                        </label>
                        <label>
                          新密码
                          <input name="new_password" type="password" autoComplete="new-password" required minLength={1} disabled={Boolean(busy)} />
                        </label>
                        <button type="submit" className="primary-button" disabled={Boolean(busy)}>
                          {busy === 'password' ? '处理中…' : '保存新密码'}
                        </button>
                      </form>
                      {passwordNotice && <p className="form-message form-message--ok">{passwordNotice}</p>}
                      {passwordError && <p className="form-message form-message--error" role="alert">{passwordError}</p>}
                    </div>
                    <button type="button" className="quiet-button danger-text settings-logout" onClick={() => void doLogout()} disabled={Boolean(busy)}>
                      <LogoutIcon size={16} />
                      退出登录
                    </button>
                  </>
                ) : (
                  <div className="settings-guest-card">
                    <ShieldIcon size={24} />
                    <div>
                      <strong>当前是访客</strong>
                      <p>访客只能浏览公开书签，不能修改 Docker、备份或系统配置。</p>
                    </div>
                    <button type="button" className="primary-button" onClick={onOpenAccount}>管理员登录</button>
                  </div>
                )}
              </section>
            )}

            {activeTab === 'system' && (
              <section className="settings-panel" aria-labelledby="settings-system-title">
                <header className="settings-panel-head">
                  <div>
                    <p className="eyebrow">SYSTEM</p>
                    <h3 id="settings-system-title">系统状态</h3>
                    <p>直接读取现有 <code>/health</code> 与各模块状态，不建立独立监控服务。</p>
                  </div>
                  <span className="settings-chip" data-tone={healthState}>{healthLabel(health)}</span>
                </header>
                {errors.health && <p className="form-message form-message--error" role="alert">{errors.health}</p>}
                {health ? (
                  <>
                    <div className="settings-card">
                      <div className="settings-kv-grid settings-kv-grid--wide">
                        <div><span>版本</span><strong>{health.version}</strong></div>
                        <div><span>提交</span><strong>{shortCommit(health.commit)}</strong></div>
                        <div><span>构建时间</span><strong>{health.build_time === 'unknown' ? '未知' : formatBackupTime(health.build_time)}</strong></div>
                        <div><span>运行时长</span><strong>{formatUptime(health.uptime_seconds)}</strong></div>
                        <div><span>时区</span><strong>{health.tz}</strong></div>
                        <div><span>进程 UID/GID</span><strong>{health.process.uid}:{health.process.gid}{health.process.is_root ? ' · root' : ''}</strong></div>
                      </div>
                    </div>
                    <div className="settings-card">
                      <div className="settings-subhead settings-subhead--inside">
                        <div>
                          <h4>版本与更新</h4>
                          <p>读取 GitHub 最新 Release，与归档离线安装包版本比较。</p>
                        </div>
                        <span className="settings-chip" data-tone={update?.has_update ? 'warn' : 'ok'}>
                          {updateBusy ? '检查中' : update?.has_update ? '有新版本' : update ? '已是最新' : '未检查'}
                        </span>
                      </div>
                      <div className="settings-kv-grid settings-kv-grid--wide">
                        <div><span>当前版本</span><strong>{health.version}</strong></div>
                        <div><span>最新版本</span><strong>{update?.latest ? `v${update.latest}` : '—'}</strong></div>
                        <div><span>离线安装包</span><strong>{update?.offline_package || '—'}</strong></div>
                        <div><span>检查时间</span><strong>{update?.checked_at ? formatBackupTime(update.checked_at) : '—'}</strong></div>
                      </div>
                      {updateError && <p className="form-message form-message--error" role="alert">{updateError}</p>}
                      <div className="settings-action-row">
                        <button type="button" className="quiet-button" onClick={() => void runUpdateCheck()} disabled={updateBusy}>
                          <RefreshIcon size={14} />
                          {updateBusy ? '检查中…' : '检查更新'}
                        </button>
                        {update?.release_url && (
                          <a className="quiet-button" href={update.release_url} target="_blank" rel="noreferrer">
                            打开发布页
                          </a>
                        )}
                      </div>
                    </div>
                    <div className="settings-card">
                      <div className="settings-subhead settings-subhead--inside">
                        <div><h4>基础设施</h4><p>数据库与数据目录由启动写自检持续检查。</p></div>
                        <button type="button" className="quiet-button" onClick={() => void refreshAll(true)} disabled={loading}>
                          <RefreshIcon size={14} />
                          刷新
                        </button>
                      </div>
                      <div className="settings-service-list">
                        <article className="settings-service-row" data-tone={health.database.status === 'ok' ? 'ok' : 'danger'}>
                          <span className="settings-service-dot" aria-hidden="true" />
                          <div><strong>数据库</strong><span>{databaseLabel(health)} · schema v{health.database.schema_version}{health.database.error ? ` · ${health.database.error}` : ''}</span></div>
                          <code>{health.database.path}</code>
                        </article>
                        <article className="settings-service-row" data-tone={health.data.writable ? 'ok' : 'danger'}>
                          <span className="settings-service-dot" aria-hidden="true" />
                          <div><strong>数据目录</strong><span>{dataLabel(health)}{health.data.error ? ` · ${health.data.error}` : ''}</span></div>
                          <code>{health.data.path}</code>
                        </article>
                      </div>
                    </div>
                  </>
                ) : (
                  <p className="settings-footnote">正在读取系统健康状态…</p>
                )}
                <div className="settings-card">
                  <div className="settings-subhead settings-subhead--inside">
                    <div>
                      <h4>项目主页</h4>
                      <p>laoXuGarage/LocalHub · 源码、Release 与离线安装包。</p>
                    </div>
                    <GithubIcon size={18} />
                  </div>
                  <div className="settings-action-row">
                    <a className="quiet-button" href="https://github.com/laoXuGarage/LocalHub" target="_blank" rel="noreferrer">
                      打开 GitHub
                    </a>
                  </div>
                </div>
                <div className="settings-card">
                  <div className="settings-subhead settings-subhead--inside"><div><h4>关键服务</h4><p>Docker、网络与备份的最近一次状态。</p></div></div>
                  <div className="settings-service-list">
                    <article className="settings-service-row" data-tone={dockerTone}>
                      <span className="settings-service-dot" aria-hidden="true" />
                      <div><strong>Docker</strong><span>{isAdmin ? (docker ? dockerStatusLabel(docker.status) : '尚未读取') : '管理员登录后查看'}</span></div>
                      <time>{formatDockerCheckedAt(docker?.checked_at)}</time>
                    </article>
                    <article className="settings-service-row" data-tone={networkTone}>
                      <span className="settings-service-dot" aria-hidden="true" />
                      <div><strong>网络</strong><span>{currentNetworkEntry.label} · 书签使用{bookmarkAddressShortLabel(addressMode)}</span></div>
                      <time>{timestamp(autoResult?.checkedAt)}</time>
                    </article>
                    <article className="settings-service-row" data-tone={backupTone}>
                      <span className="settings-service-dot" aria-hidden="true" />
                      <div><strong>备份</strong><span>{isAdmin ? (backup?.last_run ? `${backupStatusLabel(backup.last_run.status)} · ${formatBackupTime(backup.last_run.started_at)}` : '尚无备份记录') : '管理员登录后查看'}</span></div>
                      <time>{backup?.last_run ? formatBackupTime(backup.last_run.finished_at) : '—'}</time>
                    </article>
                  </div>
                </div>
              </section>
            )}
          </div>
        </div>
      </div>
    </div>
  )
}
