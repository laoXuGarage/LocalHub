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
  RestoreTask,
  RestoreTaskState,
  RestoreRollbackStatus,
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
      return '可恢复'
    case 'incompatible':
      return '版本不兼容'
    case 'corrupted':
      return '备份损坏'
    case 'failed':
      return '检查失败'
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

export function restoreTaskStateLabel(state?: RestoreTaskState): string {
  switch (state) {
    case 'validating':
      return '校验中'
    case 'snapshotting':
      return '创建快照'
    case 'ready':
      return '快照就绪'
    case 'restoring':
      return '恢复中'
    case 'verifying':
      return '完整性检查'
    case 'rolling_back':
      return '回滚中'
    case 'succeeded':
      return '恢复成功'
    case 'failed':
      return '恢复失败'
    case 'rollback_failed':
      return '回滚失败'
    default:
      return '等待开始'
  }
}

export function restoreTaskStateTone(state?: RestoreTaskState): BackupTone {
  switch (state) {
    case 'succeeded':
      return 'ok'
    case 'failed':
      return 'danger'
    case 'rollback_failed':
      return 'danger'
    case 'validating':
    case 'snapshotting':
    case 'ready':
    case 'restoring':
    case 'verifying':
    case 'rolling_back':
      return 'running'
    default:
      return 'muted'
  }
}

export function restoreStepLabel(step?: string): string {
  switch (step) {
    case 'validation':
      return '校验备份与恢复计划'
    case 'snapshot':
      return '创建恢复前快照'
    case 'snapshot_ready':
      return '快照完整性检查通过'
    case 'prepare':
      return '解压归档到临时工作区'
    case 'database':
      return '选择性写入 SQLite 业务表'
    case 'icons':
      return '原子替换图标目录'
    case 'verify':
      return '恢复后完整性检查'
    case 'rollback':
      return '使用快照回滚'
    case 'done':
      return '任务结束'
    default:
      return step || '等待开始'
    }
}

export function restoreRollbackLabel(status?: RestoreRollbackStatus): string {
  switch (status) {
    case 'not_needed':
      return '无需回滚'
    case 'success':
      return '已自动回滚'
    case 'failed':
      return '回滚失败'
    default:
      return '尚未进入回滚'
  }
}

export function isRestoreTaskTerminal(state?: RestoreTaskState): boolean {
  return state === 'succeeded' || state === 'failed' || state === 'rollback_failed'
}

export type RestoreTaskOutcome = Pick<RestoreTask, 'state'> & { rollback_status?: RestoreRollbackStatus }

// P6.3.3 恢复任务结果文案。failed 必须区分“未写入、无需回滚”和“已回滚”，
// rollback_failed 必须作为严重异常展示，不能复用普通失败文案。
export function restoreTaskResultTitle(task?: RestoreTaskOutcome): string {
  if (!task) return '等待开始'
  switch (task.state) {
    case 'succeeded':
      return '恢复成功'
    case 'failed':
      if (task.rollback_status === 'success') return '恢复失败，已自动回滚'
      if (task.rollback_status === 'not_needed') return '恢复失败，未写入业务数据'
      if (task.rollback_status === 'failed') return '恢复失败，回滚未完成'
      return '恢复失败'
    case 'rollback_failed':
      return '严重：恢复失败且回滚失败'
    default:
      return `任务执行中：${restoreTaskStateLabel(task.state)}`
  }
}

export function restoreTaskStateDescription(task?: RestoreTaskOutcome): string {
  if (!task) return '等待选择备份版本并完成恢复校验。'
  switch (task.state) {
    case 'validating':
      return '正在校验备份完整性、版本兼容性、恢复范围与依赖；尚未写入业务数据。'
    case 'snapshotting':
      return '正在创建恢复前快照；快照未完成并通过校验前，不会开始正式写入。'
    case 'ready':
      return '恢复前快照已就绪，任务尚未开始正式写入；后台将继续执行恢复。'
    case 'restoring':
      return '正在选择性写入 SQLite 业务表或替换图标目录；此时可能已经修改业务数据。'
    case 'verifying':
      return '数据写入已完成，正在校验数据库完整性、表指纹、图标目录与书签引用。'
    case 'rolling_back':
      return '恢复执行失败，正在使用恢复前快照回滚；请等待回滚结果，不要重复提交。'
    case 'succeeded':
      return '所选内容已写入，并通过数据库完整性、表指纹、图标引用与原始备份校验；恢复前快照已保留。'
    case 'failed':
      if (task.rollback_status === 'success') {
        return '恢复未成功，但恢复前快照已成功回滚；当前业务数据已回到恢复前状态，未选择的数据保持原样。'
      }
      if (task.rollback_status === 'not_needed') {
        return '任务在正式写入前失败，本次没有修改业务数据，因此无需回滚；可检查失败原因后重新创建恢复任务。'
      }
      return '恢复未成功，回滚状态未确认；请核对任务错误、恢复前快照与恢复工作区，不要当作普通失败处理。'
    case 'rollback_failed':
      return '严重异常：恢复失败且自动回滚未完成。恢复前快照与恢复工作区必须保留，用于人工抢救；不得重复启动恢复覆盖现场。'
    default:
      return '等待后台执行恢复任务。'
  }
}

// 恢复任务是否需要在界面上强调“保留现场”。用于统一 danger 语义。
export function restoreTaskNeedsRescue(task?: Pick<RestoreTask, 'state'>): boolean {
  return task?.state === 'rollback_failed'
}
