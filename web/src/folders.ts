import type { Bookmark, LayoutDevice } from './types'
import type { LayoutEntry } from './editor'

/**
 * iTab 文件夹布局档位（宽×高，单位 = 一个图标格）。
 * 文件夹尺寸由用户手动选择，绝不会因为成员变多而自动放大 —— 这是 iTab 的精髓。
 * 旧版 grid8 / grid16 / small / medium / large 会在读取时折算到 2x2 / 4x2。
 */
export type FolderSize = '1x1' | '2x1' | '1x2' | '2x2' | '4x2'

/** 语义别名：布局档位。 */
export type FolderLayout = FolderSize

export const folderSizeOrder: FolderSize[] = ['1x1', '2x1', '1x2', '2x2', '4x2']

export const folderSizeLabels: Record<FolderSize, string> = {
  '1x1': '1×1',
  '2x1': '2×1',
  '1x2': '1×2',
  '2x2': '2×2',
  '4x2': '4×2',
}

export type FolderLayoutMeta = {
  /** 跨越的网格列数 / 行数 */
  cols: number
  rows: number
  /** 内部缩略图格子总数（含最后一格的计数位） */
  slots: number
  /** 内部网格的列数 / 行数 */
  innerCols: number
  innerRows: number
}

/**
 * 各档位几何（对齐 go.itab.link 主脚本 {"1x2":3,"2x1":3,"1x1":4,"2x2":7,"2x4":8}
 * 与 icon-size-* CSS）：
 * - 1x1：占 1 格，内部 2×2 微缩；
 * - 2x1 / 1x2：横条 / 竖条，内部 3 格；
 * - 2x2：标准方块，内部 2×2；
 * - 4x2：大横条，内部 2 行 4 列共 8 格。
 * 首页永远只显示 slots-1 个图标，最后一格留给 +N；其余成员点开文件夹才看得见。
 */
export const FOLDER_LAYOUTS: Record<FolderSize, FolderLayoutMeta> = {
  '1x1': { cols: 1, rows: 1, slots: 4, innerCols: 2, innerRows: 2 },
  '2x1': { cols: 2, rows: 1, slots: 3, innerCols: 3, innerRows: 1 },
  '1x2': { cols: 1, rows: 2, slots: 3, innerCols: 1, innerRows: 3 },
  '2x2': { cols: 2, rows: 2, slots: 4, innerCols: 2, innerRows: 2 },
  '4x2': { cols: 4, rows: 2, slots: 8, innerCols: 4, innerRows: 2 },
}

export function folderLayoutMeta(size: FolderSize): FolderLayoutMeta {
  return FOLDER_LAYOUTS[size] ?? FOLDER_LAYOUTS['2x2']
}

/** 首页缩略图可见的图标数；最后一格始终留给 +N 计数位。 */
export function folderVisibleIcons(size: FolderSize): number {
  return folderLayoutMeta(size).slots - 1
}

/** 旧版存的是 grid8/grid16/small/medium/large，读取时折算到新的五档。 */
export function normalizeFolderSize(value: unknown): FolderSize | null {
  if (value === '1x1' || value === '2x1' || value === '1x2' || value === '2x2' || value === '4x2') return value
  if (value === 'grid8' || value === 'small' || value === 'medium') return '2x2'
  if (value === 'grid16' || value === 'large') return '4x2'
  return null
}

export function isFolderSize(value: string | null): value is FolderSize {
  return value === '1x1' || value === '2x1' || value === '1x2' || value === '2x2' || value === '4x2'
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

/** 默认一律 2×2；尺寸只由用户在编辑态手动选择，不随成员数变化。 */
export function defaultFolderSize(_count = 0): FolderSize {
  return '2x2'
}

/** 兼容旧调用：返回该档位首页可见图标数。 */
export function folderCapacity(size: FolderSize): number {
  return folderVisibleIcons(size)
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

export function folderSizeFor(map: FolderSizeMap, device: LayoutDevice, name: string, count = 0): FolderSize {
  const saved = normalizeFolderSize(map[device]?.[name])
  return saved ?? defaultFolderSize(count)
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
