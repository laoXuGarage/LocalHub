import { describe, expect, it } from 'vitest'
import type { Bookmark } from './types'
import type { HomeTile } from './folders'
import { filterHomeTiles, folderCountOf } from './homeView'

function bookmark(id: number, name: string, folder = ''): Bookmark {
  return {
    id,
    name,
    lan_url: `http://192.168.1.${id}`,
    wan_url: '',
    description: '',
    icon_type: 'none',
    icon_value: '',
    has_icon: false,
    enabled: true,
    visibility: 'public',
    effective_visibility: 'public',
    open_mode: 'new_tab',
    docker_container: '',
    folder_path: folder ? [folder] : [],
    sort_order: id,
  }
}

const alpha = bookmark(1, 'Alpha')
const beta = bookmark(2, 'Beta')
const jellyfin = bookmark(3, 'Jellyfin', '媒体')
const plex = bookmark(4, 'Plex', '媒体')

const tiles: HomeTile[] = [
  { type: 'bookmark', key: 'b-1', bookmark: alpha, index: 0 },
  { type: 'folder', name: '媒体', bookmarks: [jellyfin, plex], index: 1 },
  { type: 'bookmark', key: 'b-2', bookmark: beta, index: 2 },
]

describe('filterHomeTiles', () => {
  it('空关键词时原样返回首页布局', () => {
    expect(filterHomeTiles(tiles, [], '')).toBe(tiles)
    expect(filterHomeTiles(tiles, [alpha], '   ')).toBe(tiles)
  })

  it('关键词命中文件夹名时只展示整张文件夹卡片', () => {
    const result = filterHomeTiles(tiles, [jellyfin, plex], '媒体')
    expect(result).toHaveLength(1)
    expect(result[0].type).toBe('folder')
  })

  it('文件夹成员命中而名称未命中时平铺为独立图标', () => {
    const result = filterHomeTiles(tiles, [jellyfin], 'jellyfin')
    expect(result).toHaveLength(1)
    expect(result[0].type).toBe('bookmark')
    expect(result[0].type === 'bookmark' && result[0].bookmark.name).toBe('Jellyfin')
  })

  it('同时命中文件夹与独立书签时合并去重', () => {
    const result = filterHomeTiles(tiles, [alpha, jellyfin, plex], '媒体')
    expect(result).toHaveLength(2)
    expect(result[0].type).toBe('folder')
    expect(result[1].type === 'bookmark' && result[1].bookmark.name).toBe('Alpha')
  })

  it('无命中结果时返回空数组', () => {
    expect(filterHomeTiles(tiles, [], 'nothing')).toEqual([])
  })
})

describe('folderCountOf', () => {
  it('统计一级菜单里的文件夹数量', () => {
    expect(folderCountOf(tiles)).toBe(1)
    expect(folderCountOf([tiles[0]])).toBe(0)
  })
})
