import type { Bookmark } from './types'
import type { HomeTile } from './folders'

/**
 * 首页即时搜索的视图组装：
 * - 关键词命中文件夹名时，保留整张文件夹卡片；
 * - 其余命中的书签（包括文件夹成员）平铺为独立图标，便于直接打开；
 * - 已被整张文件夹表示的成员不再重复出现。
 */
export function filterHomeTiles(tiles: HomeTile[], matches: Bookmark[], query: string): HomeTile[] {
  const needle = query.trim().toLocaleLowerCase()
  if (!needle) return tiles

  const folderTiles = tiles.filter(
    (tile): tile is Extract<HomeTile, { type: 'folder' }> =>
      tile.type === 'folder' && tile.name.toLocaleLowerCase().includes(needle),
  )

  const inMatchedFolders = new Set<string>()
  for (const tile of folderTiles) {
    for (const item of tile.bookmarks) inMatchedFolders.add(`b-${item.id}`)
  }

  const bookmarkTiles: HomeTile[] = matches
    .filter((item) => !inMatchedFolders.has(`b-${item.id}`))
    .map((item, index) => ({
      type: 'bookmark',
      key: `b-${item.id}`,
      bookmark: item,
      index: folderTiles.length + index,
    }))

  return [...folderTiles, ...bookmarkTiles]
}

/** 首页 Hero 展示的文件夹数量。 */
export function folderCountOf(tiles: HomeTile[]): number {
  return tiles.filter((tile) => tile.type === 'folder').length
}
