import type { Bookmark, LayoutDevice } from './types'
import type { LayoutEntry } from './editor'

/** 一级菜单上的文件夹窗口尺寸档；只有文件夹有大小，单个书签固定为一个图标格。 */
export type FolderSize = 'small' | 'medium' | 'large'

export const folderSizeOrder: FolderSize[] = ['small', 'medium', 'large']

export const folderSizeLabels: Record<FolderSize, string> = {
  small: '小',
  medium: '中',
  large: '大',
}

export function isFolderSize(value: string | null): value is FolderSize {
  return value === 'small' || value === 'medium' || value === 'large'
}

/** 书签所属的一级文件夹名；folder_path 为空表示直接放在一级菜单。 */
export function folderNameOf(bookmark: Bookmark): string | null {
  const first = bookmark.folder_path?.[0]?.trim()
  return first ? first : null
}

export type HomeTile =
  | { type: 'bookmark'; key: string; bookmark: Bookmark; index: number }
  | { type: 'folder'; name: string; bookmarks: Bookmark[]; index: number }

/**
 * 把书签和文件夹窗口混排成一级菜单：
 * 文件夹出现在它第一个成员原本的位置，其余成员不再单独占格；
 * 成员顺序沿用当前设备布局顺序，保证窗口里图标顺序稳定。
 */
export function buildHomeTiles(bookmarks: Bookmark[], entries: LayoutEntry[]): HomeTile[] {
  const byKey = new Map(bookmarks.map((bookmark) => [`b-${bookmark.id}`, bookmark]))
  const members = new Map<string, Bookmark[]>()
  const firstSeen = new Set<string>()
  const tiles: HomeTile[] = []

  for (const entry of entries) {
    const bookmark = byKey.get(entry.key)
    if (!bookmark) continue
    const folder = folderNameOf(bookmark)
    if (!folder) {
      tiles.push({ type: 'bookmark', key: entry.key, bookmark, index: tiles.length })
      continue
    }
    const list = members.get(folder)
    if (list) {
      list.push(bookmark)
      continue
    }
    members.set(folder, [bookmark])
    firstSeen.add(folder)
    tiles.push({ type: 'folder', name: folder, bookmarks: members.get(folder) ?? [], index: tiles.length })
  }

  // 布局里漏掉的书签（例如新导入尚未落库）兜底追加，避免图标从首页消失。
  for (const bookmark of bookmarks) {
    const folder = folderNameOf(bookmark)
    if (folder) {
      if (members.has(folder)) continue
      members.set(folder, [bookmark])
      tiles.push({ type: 'folder', name: folder, bookmarks: members.get(folder) ?? [], index: tiles.length })
    } else {
      const key = `b-${bookmark.id}`
      if (tiles.some((tile) => tile.type === 'bookmark' && tile.key === key)) continue
      tiles.push({ type: 'bookmark', key, bookmark, index: tiles.length })
    }
  }

  return tiles
}

/** 文件夹大小按成员数给默认值，用户可在编辑模式里改并存到本机。 */
export function defaultFolderSize(count: number): FolderSize {
  if (count <= 6) return 'small'
  if (count <= 12) return 'medium'
  return 'large'
}

export function folderCapacity(size: FolderSize): number {
  if (size === 'small') return 6
  if (size === 'medium') return 9
  return 16
}

export type FolderSizeMap = Partial<Record<LayoutDevice, Record<string, FolderSize>>>

const folderSizeStorageKey = 'localhub.folder-sizes'

export function readFolderSizes(): FolderSizeMap {
  try {
    const raw = localStorage.getItem(folderSizeStorageKey)
    if (!raw) return {}
    const parsed = JSON.parse(raw) as FolderSizeMap
    return parsed && typeof parsed === 'object' ? parsed : {}
  } catch {
    return {}
  }
}

export function folderSizeFor(map: FolderSizeMap, device: LayoutDevice, name: string, count: number): FolderSize {
  const saved = map[device]?.[name]
  return isFolderSize(saved ?? null) ? (saved as FolderSize) : defaultFolderSize(count)
}

export function saveFolderSize(device: LayoutDevice, name: string, size: FolderSize): FolderSizeMap {
  const current = readFolderSizes()
  const next: FolderSizeMap = { ...current, [device]: { ...(current[device] ?? {}), [name]: size } }
  try {
    localStorage.setItem(folderSizeStorageKey, JSON.stringify(next))
  } catch {
    /* 存储失败时仍按本次选择渲染 */
  }
  return next
}

export function removeFolderSize(device: LayoutDevice, name: string): FolderSizeMap {
  const current = readFolderSizes()
  const deviceMap = { ...(current[device] ?? {}) }
  delete deviceMap[name]
  const next: FolderSizeMap = { ...current, [device]: deviceMap }
  try {
    localStorage.setItem(folderSizeStorageKey, JSON.stringify(next))
  } catch {
    /* 忽略 */
  }
  return next
}

/** 生成不与现有文件夹重名的默认名称。 */
export function nextFolderName(existing: string[]): string {
  if (!existing.includes('新建文件夹')) return '新建文件夹'
  let index = 2
  while (existing.includes(`新建文件夹 ${index}`)) index += 1
  return `新建文件夹 ${index}`
}
