import { useCallback, useEffect, useMemo, useRef, useState, useSyncExternalStore } from 'react'
import {
  APIError,
  createBookmark,
  deleteBookmark,
  loadAuth,
  loadBookmarks,
  loadLayout,
  loadSystemHealth,
  loadNetworkProbeTargets,
  refreshFavicon,
  saveLayout,
  updateBookmark,
  uploadBookmarkIcon,
} from './api'
import type { AuthStatus, AutoNetworkStatus, Bookmark, BookmarkInput, LayoutDevice, LayoutResponse, NetworkMode, Role, ThemeMode } from './types'
import { searchBookmarks } from './search'
import { filterHomeTiles } from './homeView'
import { applyTheme, persistTheme, readTheme, watchSystemTheme } from './theme'
import { explainError } from './errors'
import {
  autoStatusText,
  bookmarkAddressMode,
  isNetworkMode,
  networkEntryState,
  networkModeLabel,
  networkModeStorageKey,
  persistNetworkMode,
  readNetworkMode,
} from './network'
import { AUTO_CACHE_TTL_MS, createAutoDetector } from './autodetect'
import { IconTile } from './components/IconTile'
import { FolderTile } from './components/FolderTile'
import { FolderOverlay } from './components/FolderOverlay'
import { FolderDialog } from './components/FolderDialog'
import { HomeHero } from './components/HomeHero'
import { SpotlightSearch } from './components/SpotlightSearch'
import { AccountSheet } from './components/AccountSheet'
import { Toast, type ToastMessage, type ToastTone } from './components/Toast'
import { BookmarkDrawer } from './components/BookmarkDrawer'
import { ConfirmDialog, type ConfirmRequest } from './components/ConfirmDialog'
import { EditToolbar } from './components/EditToolbar'
import { BackupSheet } from './components/BackupSheet'
import { DockerSheet } from './components/DockerSheet'
import { NetworkSheet } from './components/NetworkSheet'
import { SettingsSheet, type SettingsTab } from './components/SettingsSheet'
import {
  buildHomeTiles,
  folderNameOf,
  folderSizeFor,
  folderSizeLabels,
  nextFolderName,
  readFolderSizes,
  removeFolderSize,
  saveFolderSize,
  type FolderSize,
  type FolderSizeMap,
} from './folders'
import {
  appendEntry,
  buildLayouts,
  findEntry,
  layoutPayload,
  moveEntry,
  removeEntry,
  toDraft,
  type DraftBookmark,
  type Layouts,
} from './editor'
import {
  BrandMark,
  FolderIcon,
  GithubIcon,
  PencilIcon,
  PlusIcon,
  RefreshIcon,
  SearchIcon,
  SettingsIcon,
  WifiOffIcon,
} from './components/Icons'

type LoadState = 'loading' | 'ready' | 'error'
type Snapshot = { bookmarks: DraftBookmark[]; layouts: Layouts; deletedIDs: number[] }

const emptyLayouts: Layouts = { desktop: [], mobile: [] }

const PROJECT_URL = 'https://github.com/laoXuGarage/LocalHub'

function initialDevice(): LayoutDevice {
  if (typeof window === 'undefined') return 'desktop'
  return window.matchMedia?.('(max-width: 900px)').matches ? 'mobile' : 'desktop'
}

function errorMessage(error: unknown, fallback = '请求失败'): string {
  return explainError(error, fallback).message
}

function errorDetail(error: unknown): string {
  return explainError(error).detail
}

export default function App() {
  const [themeMode, setThemeMode] = useState<ThemeMode>(readTheme)
  const [auth, setAuth] = useState<AuthStatus | null>(null)
  const [bookmarks, setBookmarks] = useState<Bookmark[]>([])
  const [role, setRole] = useState<Role>('guest')
  const [serverLayout, setServerLayout] = useState<LayoutResponse>({ desktop: [], mobile: [] })
  const [loadState, setLoadState] = useState<LoadState>('loading')
  const [reloadKey, setReloadKey] = useState(0)
  const [accountOpen, setAccountOpen] = useState(false)
  const [appVersion, setAppVersion] = useState('')
  const [networkOpen, setNetworkOpen] = useState(false)
  const [dockerOpen, setDockerOpen] = useState(false)
  const [backupOpen, setBackupOpen] = useState(false)
  const [settingsOpen, setSettingsOpen] = useState(false)
  const [settingsTab, setSettingsTab] = useState<SettingsTab>('appearance')
  const [settingsCheckUpdate, setSettingsCheckUpdate] = useState(false)
  const [networkMode, setNetworkMode] = useState<NetworkMode>(readNetworkMode)
  // P4.3 自动判断只在当前浏览器执行；首页渲染与书签加载不等待它。
  const autoDetector = useMemo(() => createAutoDetector({ loadTargets: loadNetworkProbeTargets }), [])
  const auto = useSyncExternalStore(autoDetector.subscribe, autoDetector.getSnapshot, autoDetector.getSnapshot)
  const autoProbing = auto.phase === 'probing'
  const autoStatus: AutoNetworkStatus | null = auto.result?.status ?? null
  const bookmarkAddress = bookmarkAddressMode(networkMode, autoStatus, autoProbing)
  const networkEntry = networkEntryState(networkMode, autoStatus, autoProbing)
  const versionLabel = appVersion
    ? appVersion === 'dev'
      ? 'dev'
      : `v${appVersion.replace(/^v/, '')}`
    : '版本'

  useEffect(() => {
    let alive = true
    loadSystemHealth()
      .then((health) => {
        if (alive) setAppVersion(health.version)
      })
      .catch(() => {})
    return () => {
      alive = false
    }
  }, [])
  const [toast, setToast] = useState<ToastMessage | null>(null)
  const toastCounter = useRef(0)

  // P3.2 编辑态。只有管理员进入后才会持有这些状态。
  const [editing, setEditing] = useState(false)
  const [preview, setPreview] = useState(false)
  const [drafts, setDrafts] = useState<DraftBookmark[]>([])
  const [layouts, setLayouts] = useState<Layouts>(emptyLayouts)
  const [deletedIDs, setDeletedIDs] = useState<number[]>([])
  const [device, setDevice] = useState<LayoutDevice>(initialDevice)
  const [history, setHistory] = useState<Snapshot[]>([])
  const [historyIndex, setHistoryIndex] = useState(0)
  const [drawer, setDrawer] = useState<{ open: boolean; initial: DraftBookmark | null }>({ open: false, initial: null })
  const [confirm, setConfirm] = useState<ConfirmRequest | null>(null)
  const [saving, setSaving] = useState(false)
  const [dragKey, setDragKey] = useState<string | null>(null)
  const [dragOverKey, setDragOverKey] = useState<string | null>(null)
  const [mergeTarget, setMergeTarget] = useState<string | null>(null)
  const [openFolder, setOpenFolder] = useState<string | null>(null)
  const [folderDialog, setFolderDialog] = useState<string | null>(null)
  const [folderSizes, setFolderSizes] = useState<FolderSizeMap>(() => readFolderSizes())
  // 首页即时搜索 + 全局命令面板（⌘K / Ctrl+K / /）
  const [homeQuery, setHomeQuery] = useState('')
  const [paletteOpen, setPaletteOpen] = useState(false)

  const historyRef = useRef<Snapshot[]>([])
  const historyIndexRef = useRef(0)
  const dragOverRef = useRef<string | null>(null)
  const mergeTargetRef = useRef<string | null>(null)
  const mergeTimerRef = useRef<number | null>(null)
  const hoverTargetRef = useRef<string | null>(null)
  const dragIsFolderRef = useRef(false)
  const createdIDsRef = useRef<Map<string, number>>(new Map())

  const notify = useCallback((text: string, tone: ToastTone = 'info', detail?: string) => {
    toastCounter.current += 1
    setToast({ id: toastCounter.current, text, tone, detail })
  }, [])

  useEffect(() => {
    persistTheme(themeMode)
    applyTheme(themeMode)
    if (themeMode !== 'auto') return
    return watchSystemTheme(() => applyTheme('auto'))
  }, [themeMode])

  // 同一浏览器的标签页共享本机模式；不跨浏览器、不写服务端。
  useEffect(() => {
    const onStorage = (event: StorageEvent) => {
      if (event.key !== networkModeStorageKey) return
      setNetworkMode(isNetworkMode(event.newValue) ? event.newValue : 'auto')
    }
    window.addEventListener('storage', onStorage)
    return () => window.removeEventListener('storage', onStorage)
  }, [])

  // AUTO 打开、切回 AUTO、页面回到前台、网络变化与缓存过期都会重新判断。
  useEffect(() => {
    if (networkMode !== 'auto') return
    void autoDetector.run(false)
  }, [networkMode, autoDetector])

  useEffect(() => {
    if (networkMode !== 'auto') return
    const onVisibility = () => {
      if (document.visibilityState === 'visible') void autoDetector.run(false)
    }
    const onOnline = () => void autoDetector.run(true)
    const onOffline = () => autoDetector.invalidate('offline')
    const onConnectionChange = () => void autoDetector.run(false)
    const connection = (navigator as Navigator & { connection?: EventTarget }).connection
    document.addEventListener('visibilitychange', onVisibility)
    window.addEventListener('online', onOnline)
    window.addEventListener('offline', onOffline)
    connection?.addEventListener?.('change', onConnectionChange)
    return () => {
      document.removeEventListener('visibilitychange', onVisibility)
      window.removeEventListener('online', onOnline)
      window.removeEventListener('offline', onOffline)
      connection?.removeEventListener?.('change', onConnectionChange)
    }
  }, [networkMode, autoDetector])

  // 结果过期后只在前台补判；后台恢复由 visibilitychange 负责。
  useEffect(() => {
    if (networkMode !== 'auto' || auto.phase !== 'checked' || !auto.result) return
    const timer = window.setTimeout(() => {
      if (document.visibilityState === 'visible') void autoDetector.run(false)
    }, AUTO_CACHE_TTL_MS)
    return () => window.clearTimeout(timer)
  }, [networkMode, auto.phase, auto.result, autoDetector])

  useEffect(() => {
    if (!toast) return
    const timer = window.setTimeout(() => setToast(null), 3200)
    return () => window.clearTimeout(timer)
  }, [toast])

  // 全局搜索快捷键：⌘K / Ctrl+K 任意场景可用，/ 仅在非输入态可用。
  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      const target = event.target as HTMLElement | null
      const typing = Boolean(
        target && (target.tagName === 'INPUT' || target.tagName === 'TEXTAREA' || target.tagName === 'SELECT' || target.isContentEditable),
      )
      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k') {
        event.preventDefault()
        setPaletteOpen(true)
        return
      }
      if (event.key === '/' && !typing && !event.metaKey && !event.ctrlKey && !event.altKey) {
        event.preventDefault()
        setPaletteOpen(true)
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [])

  useEffect(() => {
    const controller = new AbortController()
    setLoadState('loading')
    Promise.all([loadAuth(controller.signal), loadBookmarks(controller.signal), loadLayout(controller.signal)])
      .then(([status, list, layout]) => {
        setAuth(status)
        setRole(list.role)
        setBookmarks(list.items)
        setServerLayout(layout)
        setLoadState('ready')
      })
      .catch((error: unknown) => {
        if (controller.signal.aborted) return
        setLoadState('error')
        const explained = explainError(error, '书签加载失败')
        notify(explained.message, 'error', explained.detail)
      })
    return () => controller.abort()
  }, [reloadKey, notify])

  // 非编辑态跟随屏幕断点切换布局；编辑态保持当前设备，避免拖动中被重置。
  useEffect(() => {
    const onResize = () => {
      if (!editing) setDevice(initialDevice())
    }
    window.addEventListener('resize', onResize)
    return () => window.removeEventListener('resize', onResize)
  }, [editing])

  const currentRole: Role = auth?.role ?? role
  const isAdmin = currentRole === 'admin' && Boolean(auth?.authenticated)

  useEffect(() => {
    if (editing && !isAdmin) {
      setEditing(false)
      setPreview(false)
      setDrawer({ open: false, initial: null })
      setDrafts([])
      setLayouts(emptyLayouts)
    }
  }, [editing, isAdmin])

  const changeTheme = useCallback((mode: ThemeMode) => setThemeMode(mode), [])

  const refresh = useCallback(
    (message?: string) => {
      if (message) notify(message, 'success')
      setReloadKey((value) => value + 1)
    },
    [notify],
  )

  const openAccount = useCallback(() => {
    setNetworkOpen(false)
    setBackupOpen(false)
    setSettingsOpen(false)
    setAccountOpen(true)
  }, [])
  const closeAccount = useCallback(() => setAccountOpen(false), [])
  const openNetwork = useCallback(() => {
    setAccountOpen(false)
    setBackupOpen(false)
    setSettingsOpen(false)
    setNetworkOpen(true)
  }, [])
  const closeNetwork = useCallback(() => setNetworkOpen(false), [])
  const openDocker = useCallback(() => {
    setBackupOpen(false)
    setSettingsOpen(false)
    setDockerOpen(true)
  }, [])
  const closeDocker = useCallback(() => setDockerOpen(false), [])
  const openBackup = useCallback(() => {
    setDockerOpen(false)
    setAccountOpen(false)
    setNetworkOpen(false)
    setSettingsOpen(false)
    setBackupOpen(true)
  }, [])
  const openSettings = useCallback((tab: SettingsTab = 'appearance', checkUpdate = false) => {
    setDockerOpen(false)
    setBackupOpen(false)
    setAccountOpen(false)
    setNetworkOpen(false)
    setSettingsCheckUpdate(checkUpdate)
    setSettingsTab(tab)
    setSettingsOpen(true)
  }, [])
  const closeSettings = useCallback(() => setSettingsOpen(false), [])
  const closeBackup = useCallback(() => setBackupOpen(false), [])
  const changeNetworkMode = useCallback((next: NetworkMode) => {
    setNetworkMode(next)
    const message = next === 'lan'
      ? '已切换为 LAN：书签将使用局域网地址打开'
      : next === 'wan'
        ? '已切换为 WAN：书签将使用外网地址打开'
        : '已切换为 AUTO：根据当前网络自动选择局域网 / 外网地址'
    notify(message, 'success')
    return persistNetworkMode(next)
  }, [notify])
  const recheckNetwork = useCallback(async () => {
    await autoDetector.run(true)
    const result = autoDetector.current()
    if (!result) return
    notify(`网络判断：${autoStatusText(result.status)}`, result.status === 'lan' ? 'success' : 'info')
  }, [autoDetector, notify])

  const viewDrafts = useMemo(() => bookmarks.map(toDraft), [bookmarks])
  const viewLayouts = useMemo(() => buildLayouts(viewDrafts, serverLayout), [viewDrafts, serverLayout])
  const currentEntries = (editing ? layouts : viewLayouts)[device]
  const sourceDrafts = editing ? drafts : viewDrafts
  const homeTiles = useMemo(() => buildHomeTiles(sourceDrafts, currentEntries), [sourceDrafts, currentEntries])

  // 首页即时搜索：命中文件夹名时展示整个文件夹，其余命中项平铺为独立图标。
  const trimmedHomeQuery = homeQuery.trim()
  const isSearching = !editing && trimmedHomeQuery.length > 0
  const searchMatches = useMemo(
    () => (isSearching ? searchBookmarks(sourceDrafts, trimmedHomeQuery) : []),
    [isSearching, sourceDrafts, trimmedHomeQuery],
  )
  const visibleTiles = useMemo(
    () => (isSearching ? filterHomeTiles(homeTiles, searchMatches, trimmedHomeQuery) : homeTiles),
    [isSearching, homeTiles, searchMatches, trimmedHomeQuery],
  )

  const openFolderBookmarks = useMemo(
    () => (openFolder ? sourceDrafts.filter((item) => folderNameOf(item) === openFolder) : []),
    [openFolder, sourceDrafts],
  )
  const dialogBookmarks = useMemo(
    () => (folderDialog ? sourceDrafts.filter((item) => folderNameOf(item) === folderDialog) : []),
    [folderDialog, sourceDrafts],
  )
  const isDirty = editing && historyIndex > 0
  const canUndo = editing && historyIndex > 0
  const canRedo = editing && historyIndex < history.length - 1

  function pushHistory(snapshot: Snapshot) {
    const next = historyRef.current.slice(0, historyIndexRef.current + 1)
    next.push(snapshot)
    historyRef.current = next
    historyIndexRef.current = next.length - 1
    setHistory(next)
    setHistoryIndex(next.length - 1)
    setDrafts(snapshot.bookmarks)
    setLayouts(snapshot.layouts)
    setDeletedIDs(snapshot.deletedIDs)
  }

  function resetEditor(baseBookmarks: Bookmark[], baseLayout: LayoutResponse) {
    const baseDrafts = baseBookmarks.map(toDraft)
    const baseLayouts = buildLayouts(baseDrafts, baseLayout)
    const snapshot: Snapshot = { bookmarks: baseDrafts, layouts: baseLayouts, deletedIDs: [] }
    historyRef.current = [snapshot]
    historyIndexRef.current = 0
    createdIDsRef.current = new Map()
    setHistory([snapshot])
    setHistoryIndex(0)
    setDrafts(baseDrafts)
    setLayouts(baseLayouts)
    setDeletedIDs([])
    setEditing(true)
    setPreview(false)
    setDevice(initialDevice())
  }

  const beginEditing = useCallback(() => {
    if (!isAdmin) return
    setNetworkOpen(false)
    setPaletteOpen(false)
    setHomeQuery('')
    resetEditor(bookmarks, serverLayout)
  }, [isAdmin, bookmarks, serverLayout])

  const leaveEditor = useCallback(() => {
    setEditing(false)
    setPreview(false)
    setDrawer({ open: false, initial: null })
    setDrafts([])
    setLayouts(emptyLayouts)
    setDeletedIDs([])
    setHistory([])
    setHistoryIndex(0)
    setDragKey(null)
    setDragOverKey(null)
    setMergeTarget(null)
    setOpenFolder(null)
    setFolderDialog(null)
  }, [])

  const requestCancel = useCallback(() => {
    if (!isDirty) {
      leaveEditor()
      return
    }
    setConfirm({
      title: '放弃未保存修改？',
      message: '当前新增、编辑、删除、排序和尺寸修改尚未保存，离开后会全部丢失。',
      confirmLabel: '放弃修改',
      tone: 'danger',
      onConfirm: leaveEditor,
    })
  }, [isDirty, leaveEditor])

  useEffect(() => {
    if (!editing || !isDirty) return
    const handler = (event: BeforeUnloadEvent) => {
      event.preventDefault()
      event.returnValue = ''
    }
    window.addEventListener('beforeunload', handler)
    return () => window.removeEventListener('beforeunload', handler)
  }, [editing, isDirty])

  function undo() {
    if (!canUndo) return
    const nextIndex = historyIndexRef.current - 1
    const snapshot = historyRef.current[nextIndex]
    if (!snapshot) return
    historyIndexRef.current = nextIndex
    setHistoryIndex(nextIndex)
    setDrafts(snapshot.bookmarks)
    setLayouts(snapshot.layouts)
    setDeletedIDs(snapshot.deletedIDs)
    setDrawer({ open: false, initial: null })
  }

  function redo() {
    if (!canRedo) return
    const nextIndex = historyIndexRef.current + 1
    const snapshot = historyRef.current[nextIndex]
    if (!snapshot) return
    historyIndexRef.current = nextIndex
    setHistoryIndex(nextIndex)
    setDrafts(snapshot.bookmarks)
    setLayouts(snapshot.layouts)
    setDeletedIDs(snapshot.deletedIDs)
    setDrawer({ open: false, initial: null })
  }

  function submitDraft(next: DraftBookmark) {
    const exists = drafts.some((bookmark) => bookmark.key === next.key)
    const nextBookmarks = exists ? drafts.map((bookmark) => (bookmark.key === next.key ? next : bookmark)) : [...drafts, next]
    let nextLayouts = layouts
    if (!exists) {
      nextLayouts = {
        desktop: appendEntry(layouts.desktop, next.key, 'medium'),
        mobile: appendEntry(layouts.mobile, next.key, 'medium'),
      }
    }
    setDrawer({ open: false, initial: null })
    pushHistory({ bookmarks: nextBookmarks, layouts: nextLayouts, deletedIDs })
  }

  function requestDelete(bookmark: DraftBookmark) {
    setConfirm({
      title: '删除书签？',
      message: `确认删除「${bookmark.name}」？该操作会在保存后生效，删除前还可以撤销。`,
      confirmLabel: '删除',
      tone: 'danger',
      onConfirm: () => {
        const serverID = bookmark.serverId ?? createdIDsRef.current.get(bookmark.key) ?? (bookmark.isNew ? undefined : bookmark.id)
        const nextDeleted = serverID && serverID > 0 && !deletedIDs.includes(serverID) ? [...deletedIDs, serverID] : deletedIDs
        const nextBookmarks = drafts.filter((item) => item.key !== bookmark.key)
        const nextLayouts = {
          desktop: removeEntry(layouts.desktop, bookmark.key),
          mobile: removeEntry(layouts.mobile, bookmark.key),
        }
        setDrawer({ open: false, initial: null })
        pushHistory({ bookmarks: nextBookmarks, layouts: nextLayouts, deletedIDs: nextDeleted })
      },
    })
  }

  function resetDragState() {
    if (mergeTimerRef.current !== null) {
      window.clearTimeout(mergeTimerRef.current)
      mergeTimerRef.current = null
    }
    dragOverRef.current = null
    mergeTargetRef.current = null
    hoverTargetRef.current = null
    dragIsFolderRef.current = false
    setDragKey(null)
    setDragOverKey(null)
    setMergeTarget(null)
  }

  function mergeIntoFolder(sourceKey: string, target: { kind: 'bookmark'; key: string } | { kind: 'folder'; name: string }) {
    const existing = Array.from(new Set(drafts.map((item) => folderNameOf(item)).filter((item): item is string => Boolean(item))))
    const name = target.kind === 'folder' ? target.name : nextFolderName(existing)
    // 文件夹尺寸由用户手动选的五档布局决定，合成时不再做容量上限校验。
    const nextBookmarks = drafts.map((item) => {
      if (target.kind === 'bookmark' && item.key === target.key) {
        return { ...item, folder_path: [name, ...(item.folder_path ?? []).slice(1)] }
      }
      if (item.key === sourceKey) {
        return { ...item, folder_path: [name] }
      }
      return item
    })
    pushHistory({ bookmarks: nextBookmarks, layouts, deletedIDs })
    notify(target.kind === 'folder' ? `已加入「${name}」` : `已创建文件夹「${name}」`, 'success')
    if (target.kind === 'bookmark') {
      setFolderSizes(readFolderSizes())
      setFolderDialog(name)
    }
  }

  const finishDrag = useCallback(() => {
    const source = dragKey
    const merge = mergeTargetRef.current
    if (editing && source && merge) {
      if (merge.startsWith('f:')) {
        mergeIntoFolder(source, { kind: 'folder', name: merge.slice(2) })
      } else if (merge.startsWith('b:')) {
        const targetKey = merge.slice(2)
        if (targetKey !== source) mergeIntoFolder(source, { kind: 'bookmark', key: targetKey })
      }
    } else {
      const target = dragOverRef.current
      if (source && target && source !== target) {
        if (editing) {
          const nextEntries = moveEntry(layouts[device], source, target)
          if (nextEntries !== layouts[device]) {
            pushHistory({ bookmarks: drafts, layouts: { ...layouts, [device]: nextEntries }, deletedIDs })
          }
        } else {
          // 浏览态直接拖动排序（与 iTab 一致）：先乐观更新布局，管理员身份再静默保存到服务端。
          const entries = viewLayouts[device]
          const nextEntries = moveEntry(entries, source, target)
          if (nextEntries !== entries) {
            const previous = serverLayout
            const payload = layoutPayload({ ...viewLayouts, [device]: nextEntries }, viewDrafts)
            setServerLayout(payload)
            if (isAdmin) {
              saveLayout(payload).catch((error: unknown) => {
                setServerLayout(previous)
                notify(`排序保存失败：${errorMessage(error)}`, 'error')
              })
            } else {
              notify('访客身份：排序只在本次浏览内生效', 'info')
            }
          }
        }
      }
    }
    resetDragState()
  }, [dragKey, editing, layouts, drafts, deletedIDs, device, viewLayouts, viewDrafts, serverLayout, isAdmin, notify])

  useEffect(() => {
    if (!dragKey) return
    const clearMerge = () => {
      if (mergeTimerRef.current !== null) {
        window.clearTimeout(mergeTimerRef.current)
        mergeTimerRef.current = null
      }
      mergeTargetRef.current = null
      setMergeTarget(null)
    }
    const move = (event: PointerEvent) => {
      const element = document.elementFromPoint(event.clientX, event.clientY) as HTMLElement | null
      const card = element?.closest('[data-key]') as HTMLElement | null
      const folder = element?.closest('[data-folder]') as HTMLElement | null
      const key = card?.dataset.key ?? null
      const folderName = folder?.dataset.folder ?? null
      dragOverRef.current = key
      setDragOverKey(key)

      // 浏览态只做排序：拖到文件夹上不合成、不合并，停在图标上松手即重排。
      // 拖动文件夹本身时同样只排序，避免误把自己合并进别的文件夹。
      if (!editing || dragIsFolderRef.current) return

      const targetID = folderName ? `f:${folderName}` : key ? `b:${key}` : null
      hoverTargetRef.current = targetID
      clearMerge()
      if (!targetID) return
      if (folderName) {
        // 拖到文件夹窗口上直接加入，不需要停留。
        mergeTargetRef.current = targetID
        setMergeTarget(targetID)
        return
      }
      if (key === dragKey) return
      // 只有指针真正停住 0.45 秒才合成文件夹：每次 pointermove 都重置计时，
      // 保证「拖动排序」经过其它图标时不会被误判成合成文件夹。
      mergeTimerRef.current = window.setTimeout(() => {
        if (hoverTargetRef.current !== targetID) return
        mergeTargetRef.current = targetID
        setMergeTarget(targetID)
      }, 450)
    }
    const up = () => finishDrag()
    window.addEventListener('pointermove', move, { passive: true })
    window.addEventListener('pointerup', up, { once: true })
    window.addEventListener('pointercancel', up, { once: true })
    return () => {
      window.removeEventListener('pointermove', move)
      window.removeEventListener('pointerup', up)
      window.removeEventListener('pointercancel', up)
      if (mergeTimerRef.current !== null) {
        window.clearTimeout(mergeTimerRef.current)
        mergeTimerRef.current = null
      }
    }
  }, [dragKey, finishDrag, editing])

  function startDrag(key: string, event: React.PointerEvent<HTMLElement>, isFolder = false) {
    if (saving) return
    event.preventDefault()
    event.stopPropagation()
    resetDragState()
    dragIsFolderRef.current = isFolder
    setDragKey(key)
  }

  function renameFolder(from: string, to: string) {
    const cleaned = to.trim().slice(0, 32)
    if (!cleaned || cleaned === from) {
      setFolderDialog(null)
      return
    }
    const nextBookmarks = drafts.map((item) =>
      folderNameOf(item) === from ? { ...item, folder_path: [cleaned, ...(item.folder_path ?? []).slice(1)] } : item,
    )
    pushHistory({ bookmarks: nextBookmarks, layouts, deletedIDs })
    setFolderSizes(() => {
      removeFolderSize(device, from)
      return saveFolderSize(device, cleaned, folderSizes[device]?.[from] ?? '2x2')
    })
    setFolderDialog(cleaned)
    notify(`文件夹已改名为「${cleaned}」`, 'success')
  }

  function changeFolderSize(name: string, size: FolderSize) {
    setFolderSizes(saveFolderSize(device, name, size))
    notify(`「${name}」布局已设为 ${folderSizeLabels[size]}`, 'success')
  }

  function removeFromFolder(bookmark: DraftBookmark) {
    const nextBookmarks = drafts.map((item) => (item.key === bookmark.key ? { ...item, folder_path: (item.folder_path ?? []).slice(1) } : item))
    pushHistory({ bookmarks: nextBookmarks, layouts, deletedIDs })
    notify(`「${bookmark.name}」已移回一级菜单`, 'info')
  }

  function dissolveFolder(name: string) {
    const nextBookmarks = drafts.map((item) =>
      folderNameOf(item) === name ? { ...item, folder_path: [] } : item,
    )
    pushHistory({ bookmarks: nextBookmarks, layouts, deletedIDs })
    setFolderSizes(removeFolderSize(device, name))
    setFolderDialog(null)
    notify(`已解散「${name}」`, 'info')
  }

  function inputFor(draft: DraftBookmark): BookmarkInput {
    const input: BookmarkInput = {
      name: draft.name,
      lan_url: draft.lan_url,
      wan_url: draft.wan_url,
      description: draft.description,
      enabled: draft.enabled,
      visibility: draft.visibility,
      open_mode: draft.open_mode,
      docker_container: draft.docker_container || '',
      folder_path: draft.folder_path,
    }
    // 图标文件在最终保存时通过专用上传接口提交；表单阶段只保留本地预览。
    // 已存在的 file 图标在未替换时也不重新发送，后端 PATCH 会保持原值。
    if (!draft.iconBlob && draft.icon_type !== 'file') {
      input.icon_type = draft.icon_type
      input.icon_value = draft.icon_value
    }
    return input
  }

  async function persistEditor() {
    if (saving) return
    setSaving(true)
    try {
      const savedBookmarks: DraftBookmark[] = []
      for (const draft of drafts) {
        const knownID = draft.serverId ?? createdIDsRef.current.get(draft.key) ?? (!draft.isNew ? draft.id : undefined)
        const input = inputFor(draft)
        if (knownID && knownID > 0) {
          await updateBookmark(knownID, input)
          savedBookmarks.push({ ...draft, serverId: knownID, isNew: false })
        } else {
          const created = await createBookmark(input)
          createdIDsRef.current.set(draft.key, created.id)
          savedBookmarks.push({ ...draft, serverId: created.id, id: created.id, isNew: false })
        }
      }

      for (const draft of savedBookmarks) {
        const id = draft.serverId
        if (!id) continue
        if (draft.iconBlob) {
          await uploadBookmarkIcon(id, draft.iconBlob)
        }
        if (draft.icon_type === 'favicon' && !draft.iconBlob) {
          // 新建/编辑已触发后端自动抓取；这里显式兜底一次，失败不阻断保存。
          try {
            await refreshFavicon(id)
          } catch {
            /* favicon 抓取失败不阻塞布局保存，前端显示首字母占位 */
          }
        }
      }

      for (const id of deletedIDs) {
        try {
          await deleteBookmark(id)
        } catch (error) {
          if (!(error instanceof APIError) || error.status !== 404) throw error
        }
      }

      const patchedDrafts = savedBookmarks
      const payload = layoutPayload(layouts, patchedDrafts)
      await saveLayout(payload)

      try {
        const [list, remote] = await Promise.all([loadBookmarks(), loadLayout()])
        setBookmarks(list.items)
        setServerLayout(remote)
        setRole(list.role)
        setLoadState('ready')
        setSaving(false)
        leaveEditor()
        notify('首页书签与布局已保存', 'success')
      } catch (reloadError) {
        // 服务端保存已经成功，不能误报为“保存失败”；明确提示刷新失败并触发重新加载。
        setSaving(false)
        leaveEditor()
        setReloadKey((value) => value + 1)
        notify(`布局已保存，但刷新首页失败：${errorMessage(reloadError)}`, 'error', errorDetail(reloadError))
      }
    } catch (error) {
      setSaving(false)
      notify(`保存失败：${errorMessage(error)}。当前编辑内容已保留，可重试。`, 'error', errorDetail(error))
      if (error instanceof APIError && (error.status === 401 || error.status === 403)) {
        setReloadKey((value) => value + 1)
      }
    }
  }

  const currentSize = drawer.initial ? findEntry(layouts[device], drawer.initial.key)?.size : undefined

  return (
    <div className={`lh-app${editing ? ' is-editing' : ''}`}>
      <div className="lh-wallpaper" aria-hidden="true">
        <span className="lh-orb lh-orb--1" />
        <span className="lh-orb lh-orb--2" />
        <span className="lh-orb lh-orb--3" />
        <span className="lh-orb lh-orb--4" />
      </div>
      <div className="lh-grain" aria-hidden="true" />

      <header className="lh-topbar-wrap" aria-label="顶部导航栏">
        <div className="lh-topbar">
          <a className="lh-brand" href="/" aria-label="LocalHub 首页">
            <BrandMark size={32} />
            <span className="lh-brand-name">LocalHub</span>
            <span className="lh-brand-tag">Home</span>
          </a>
          <div className="lh-topbar-right">
            {loadState === 'error' && (
              <button type="button" className="lh-icon-btn" onClick={() => refresh()} aria-label="重新加载书签" title="重新加载">
                <RefreshIcon size={17} />
              </button>
            )}
            <button
              type="button"
              className="lh-version"
              onClick={() => openSettings('system', true)}
              aria-label={`当前版本 ${versionLabel}，点击检查更新`}
              title="版本信息 · 检查更新"
            >
              <span className="lh-version-dot" aria-hidden="true" />
              {versionLabel}
            </button>
            <a
              className="lh-icon-btn"
              href={PROJECT_URL}
              target="_blank"
              rel="noreferrer"
              aria-label="打开 LocalHub GitHub 项目"
              title="GitHub · laoXuGarage/LocalHub"
            >
              <GithubIcon size={17} />
            </a>
            <div
              className="lh-network"
              role="group"
              aria-label={`网络模式 ${networkModeLabel(networkMode)}，当前 ${networkEntry.label}`}
            >
              {(['auto', 'lan', 'wan'] as NetworkMode[]).map((mode) => {
                const active = networkMode === mode
                const label = mode === 'auto' ? 'AUTO' : mode.toUpperCase()
                return (
                  <button
                    key={mode}
                    type="button"
                    className={`lh-network-opt${active ? ' is-active' : ''}`}
                    aria-pressed={active}
                    onClick={() => changeNetworkMode(mode)}
                    title={
                      mode === 'auto'
                        ? `自动识别网络（当前 ${networkEntry.label}）`
                        : `使用 ${label} 地址打开书签`
                    }
                  >
                    {label}
                    {mode === 'auto' && active && autoStatus && (
                      <span className="lh-network-auto-state" aria-hidden="true">
                        {autoStatus === 'lan' ? 'LAN' : autoStatus === 'wan' ? 'WAN' : '?'}
                      </span>
                    )}
                    {mode === 'auto' && active && (
                      <span className={`lh-network-dot lh-network-dot--${networkEntry.tone}`} aria-hidden="true" />
                    )}
                  </button>
                )
              })}
            </div>
            {isAdmin && loadState === 'ready' && !editing && (
              <button
                type="button"
                className="lh-icon-btn lh-icon-btn--accent"
                onClick={beginEditing}
                aria-label="编辑首页"
                title="编辑首页"
              >
                <PencilIcon size={16} />
              </button>
            )}
            <button type="button" className="lh-icon-btn" onClick={() => openSettings()} aria-label="打开系统设置" title="系统设置">
              <SettingsIcon size={17} />
            </button>
          </div>
        </div>
      </header>


      <main className="lh-main">
        {!editing && (
          <HomeHero
            query={homeQuery}
            onQueryChange={setHomeQuery}
            bookmarks={bookmarks}
            addressMode={bookmarkAddress}
          />
        )}

        {editing && <div className="lh-edit-indicator">{preview ? '预览模式' : '编辑模式'}</div>}

        {editing && (
          <EditToolbar
            device={device}
            onDeviceChange={setDevice}
            dirty={isDirty}
            preview={preview}
            canUndo={canUndo}
            canRedo={canRedo}
            saving={saving}
            onAdd={() => setDrawer({ open: true, initial: null })}
            onUndo={undo}
            onRedo={redo}
            onPreview={() => setPreview((value) => !value)}
            onCancel={requestCancel}
            onSave={persistEditor}
          />
        )}

        <section className="lh-content" aria-label="书签">
          {loadState === 'ready' && !isSearching && visibleTiles.length > 0 && (
            <div className="lh-section-label">我的书签</div>
          )}

          {isSearching && (
            <div className="lh-results-bar" role="status">
              <span className="lh-results-count">
                找到 <b>{searchMatches.length}</b> 个与「{trimmedHomeQuery}」相关的书签
              </span>
              <button type="button" className="lh-results-clear" onClick={() => setHomeQuery('')}>清除搜索</button>
            </div>
          )}

          {loadState === 'loading' && (
            <div className="lh-skeleton-grid" aria-busy="true" aria-label="正在加载书签">
              {Array.from({ length: 10 }, (_, index) => (
                <div className="lh-skeleton" key={index}>
                  <span className="lh-skeleton-icon" />
                  <span className="lh-skeleton-line" />
                </div>
              ))}
            </div>
          )}

          {loadState === 'error' && (
            <div className="lh-state" role="alert">
              <span className="lh-state-icon"><WifiOffIcon size={28} /></span>
              <h2 className="lh-state-title">无法加载书签</h2>
              <p className="lh-state-desc">连接服务失败，或当前会话已失效。</p>
              <button type="button" className="primary-button lh-state-action" onClick={() => refresh()}>
                <RefreshIcon size={16} />
                重新加载
              </button>
            </div>
          )}

          {loadState === 'ready' && visibleTiles.length === 0 && (
            <div className="lh-state">
              <span className="lh-state-icon">
                {isSearching ? <SearchIcon size={28} /> : <FolderIcon size={28} />}
              </span>
              <h2 className="lh-state-title">
                {isSearching ? '没有找到匹配的书签' : editing ? '还没有书签' : currentRole === 'admin' ? '书签库还是空的' : '暂时没有公开书签'}
              </h2>
              <p className="lh-state-desc">
                {isSearching
                  ? `换一个关键词试试，或按 ⌘K / Ctrl+K 打开全局搜索。`
                  : editing
                    ? '新增书签后，它会以中号卡片加入桌面和移动端布局。'
                    : currentRole === 'admin'
                      ? '点击顶栏的铅笔图标进入首页编辑，添加第一枚书签。'
                      : '管理员公开书签后，会显示在这里。'}
              </p>
              {isSearching && (
                <button type="button" className="quiet-button lh-state-action" onClick={() => setHomeQuery('')}>清除搜索</button>
              )}
              {editing && !isSearching && (
                <button type="button" className="primary-button lh-state-action" onClick={() => setDrawer({ open: true, initial: null })}>
                  <PlusIcon size={16} />
                  新增书签
                </button>
              )}
            </div>
          )}

          {loadState === 'ready' && visibleTiles.length > 0 && (
            <div className="lh-grid" aria-label={preview ? '首页预览' : isSearching ? '搜索结果' : '书签列表'}>
              {visibleTiles.map((tile, index) => {
                if (tile.type === 'folder') {
                  return (
                    <FolderTile
                      key={`folder-${tile.name}`}
                      name={tile.name}
                      bookmarks={tile.bookmarks}
                      addressMode={bookmarkAddress}
                      size={folderSizeFor(folderSizes, device, tile.name, tile.bookmarks.length)}
                      editing={editing && !preview}
                      dragOver={mergeTarget === `f:${tile.name}`}
                      index={index}
                      dataKey={`b-${tile.bookmarks[0]?.id ?? ''}`}
                      onOpen={() => setOpenFolder(tile.name)}
                      onManage={() => setFolderDialog(tile.name)}
                      onTileDragStart={(event) => startDrag(`b-${tile.bookmarks[0]?.id ?? ''}`, event, true)}
                    />
                  )
                }
                return (
                  <IconTile
                    key={tile.key}
                    bookmark={tile.bookmark}
                    dataKey={tile.key}
                    addressMode={bookmarkAddress}
                    editing={editing && !preview}
                    dragOver={dragOverKey === tile.key}
                    mergeHint={mergeTarget === `b:${tile.key}`}
                    index={index}
                    onEdit={() => setDrawer({ open: true, initial: tile.bookmark as DraftBookmark })}
                    onTileDragStart={(event) => startDrag(tile.key, event)}
                  />
                )
              })}
            </div>
          )}
        </section>
      </main>


      {openFolder && openFolderBookmarks.length > 0 && (
        <FolderOverlay
          name={openFolder}
          bookmarks={openFolderBookmarks}
          addressMode={bookmarkAddress}
          onClose={() => setOpenFolder(null)}
        />
      )}
      {folderDialog && dialogBookmarks.length > 0 && (
        <FolderDialog
          name={folderDialog}
          bookmarks={dialogBookmarks}
          size={folderSizeFor(folderSizes, device, folderDialog, dialogBookmarks.length)}
          onRename={(next) => renameFolder(folderDialog, next)}
          onSizeChange={(size) => changeFolderSize(folderDialog, size)}
          onRemove={removeFromFolder}
          onDissolve={() => dissolveFolder(folderDialog)}
          onClose={() => setFolderDialog(null)}
        />
      )}
      {networkOpen && (
        <NetworkSheet
          mode={networkMode}
          isAdmin={isAdmin}
          autoPhase={auto.phase}
          autoResult={auto.result}
          onRecheck={recheckNetwork}
          onModeChange={changeNetworkMode}
          onClose={closeNetwork}
        />
      )}
      {dockerOpen && <DockerSheet isAdmin={isAdmin} onClose={closeDocker} />}
      {backupOpen && <BackupSheet isAdmin={isAdmin} onClose={closeBackup} />}
      {settingsOpen && (
        <SettingsSheet
          isAdmin={isAdmin}
          auth={auth}
          themeMode={themeMode}
          networkMode={networkMode}
          autoPhase={auto.phase}
          autoResult={auto.result}
          onThemeChange={changeTheme}
          onNetworkModeChange={changeNetworkMode}
          onRecheck={recheckNetwork}
          initialTab={settingsTab}
          checkUpdateOnOpen={settingsCheckUpdate}
          onBeginEditing={() => { closeSettings(); beginEditing() }}
          onClose={closeSettings}
          onOpenNetwork={() => { setSettingsOpen(false); openNetwork() }}
          onOpenDocker={() => { setSettingsOpen(false); openDocker() }}
          onOpenBackup={() => { setSettingsOpen(false); openBackup() }}
          onOpenAccount={() => { setSettingsOpen(false); openAccount() }}
          onRefreshApp={refresh}
        />
      )}
      {paletteOpen && (
        <SpotlightSearch
          bookmarks={sourceDrafts}
          addressMode={bookmarkAddress}
          initialQuery={homeQuery}
          onClose={() => setPaletteOpen(false)}
        />
      )}
      {toast && <Toast toast={toast} onClose={() => setToast(null)} />}

      {accountOpen && <AccountSheet auth={auth} onClose={closeAccount} onRefresh={refresh} />}
      {drawer.open && (
        <BookmarkDrawer
          open={drawer.open}
          initial={drawer.initial}
          currentSize={currentSize}
          onClose={() => setDrawer({ open: false, initial: null })}
          onSubmit={submitDraft}
          onRequestDelete={requestDelete}
        />
      )}
      {confirm && <ConfirmDialog request={confirm} onCancel={() => setConfirm(null)} />}
    </div>
  )
}
