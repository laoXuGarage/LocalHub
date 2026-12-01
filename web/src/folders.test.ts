import { beforeEach, describe, expect, it, vi } from 'vitest'

const store = new Map<string, string>()
vi.stubGlobal('localStorage', {
  getItem: (key: string) => store.get(key) ?? null,
  setItem: (key: string, value: string) => { store.set(key, value) },
  removeItem: (key: string) => { store.delete(key) },
  clear: () => store.clear(),
  key: () => null,
  get length() { return store.size },
})

import {
  FOLDER_LAYOUTS,
  defaultFolderSize,
  folderCapacity,
  folderLayoutMeta,
  folderSizeFor,
  folderSizeLabels,
  folderSizeOrder,
  folderVisibleIcons,
  isFolderSize,
  normalizeFolderSize,
  readFolderSizes,
  removeFolderSize,
  saveFolderSize,
} from './folders'

beforeEach(() => store.clear())

describe('iTab 五档文件夹布局', () => {
  it('档位顺序与标签齐全', () => {
    expect(folderSizeOrder).toEqual(['1x1', '2x1', '1x2', '2x2', '4x2'])
    expect(folderSizeOrder.map((item) => folderSizeLabels[item])).toEqual(['1×1', '2×1', '1×2', '2×2', '4×2'])
  })

  it('各档几何与 iTab 实测一致', () => {
    expect(FOLDER_LAYOUTS['1x1']).toEqual({ cols: 1, rows: 1, slots: 4, innerCols: 2, innerRows: 2 })
    expect(FOLDER_LAYOUTS['2x1']).toEqual({ cols: 2, rows: 1, slots: 3, innerCols: 3, innerRows: 1 })
    expect(FOLDER_LAYOUTS['1x2']).toEqual({ cols: 1, rows: 2, slots: 3, innerCols: 1, innerRows: 3 })
    expect(FOLDER_LAYOUTS['2x2']).toEqual({ cols: 2, rows: 2, slots: 4, innerCols: 2, innerRows: 2 })
    expect(FOLDER_LAYOUTS['4x2']).toEqual({ cols: 4, rows: 2, slots: 8, innerCols: 4, innerRows: 2 })
  })

  it('首页可见图标数 = 格数 - 1，最后一格留给 +N', () => {
    expect(folderVisibleIcons('1x1')).toBe(3)
    expect(folderVisibleIcons('2x1')).toBe(2)
    expect(folderVisibleIcons('1x2')).toBe(2)
    expect(folderVisibleIcons('2x2')).toBe(3)
    expect(folderVisibleIcons('4x2')).toBe(7)
    expect(folderCapacity('4x2')).toBe(folderVisibleIcons('4x2'))
  })

  it('默认一律 2x2，绝不因为成员变多自动放大', () => {
    expect(defaultFolderSize(1)).toBe('2x2')
    expect(defaultFolderSize(4)).toBe('2x2')
    expect(defaultFolderSize(50)).toBe('2x2')
  })

  it('未知档位回退到 2x2 的几何', () => {
    expect(folderLayoutMeta('bogus' as never)).toBe(FOLDER_LAYOUTS['2x2'])
  })
})

describe('旧档位值兼容', () => {
  it('grid8 / small / medium 折算到 2x2，grid16 / large 折算到 4x2', () => {
    expect(normalizeFolderSize('grid8')).toBe('2x2')
    expect(normalizeFolderSize('small')).toBe('2x2')
    expect(normalizeFolderSize('medium')).toBe('2x2')
    expect(normalizeFolderSize('grid16')).toBe('4x2')
    expect(normalizeFolderSize('large')).toBe('4x2')
  })

  it('新档位原样保留，非法值返回 null', () => {
    expect(normalizeFolderSize('4x2')).toBe('4x2')
    expect(normalizeFolderSize('1x2')).toBe('1x2')
    expect(normalizeFolderSize('nope')).toBeNull()
    expect(normalizeFolderSize(undefined)).toBeNull()
    expect(isFolderSize('4x2')).toBe(true)
    expect(isFolderSize('grid8')).toBe(false)
  })
})

describe('布局持久化', () => {
  it('未设置时回退到默认 2x2', () => {
    expect(folderSizeFor({}, 'desktop', '媒体服务', 12)).toBe('2x2')
  })

  it('保存后按设备与名称读回，并写入 localStorage', () => {
    const map = saveFolderSize('desktop', '媒体服务', '4x2')
    expect(map.desktop?.['媒体服务']).toBe('4x2')
    expect(folderSizeFor(map, 'desktop', '媒体服务', 12)).toBe('4x2')
    expect(folderSizeFor(map, 'mobile', '媒体服务', 12)).toBe('2x2')
    expect(readFolderSizes().desktop?.['媒体服务']).toBe('4x2')
  })

  it('旧值仍能从存储里正确折算', () => {
    store.set('localhub.folder-sizes', JSON.stringify({ desktop: { 媒体服务: 'grid16' } }))
    expect(folderSizeFor(readFolderSizes(), 'desktop', '媒体服务', 12)).toBe('4x2')
  })

  it('删除后回退默认，且不影响其它设备', () => {
    saveFolderSize('desktop', 'A', '4x2')
    saveFolderSize('mobile', 'A', '1x2')
    const next = removeFolderSize('desktop', 'A')
    expect(folderSizeFor(next, 'desktop', 'A', 12)).toBe('2x2')
    expect(folderSizeFor(next, 'mobile', 'A', 12)).toBe('1x2')
  })
})
