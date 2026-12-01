import type { Bookmark } from '../types'
import type { HomeTile } from '../folders'
import type { BookmarkAddressMode } from '../network'
import { IconTile } from './IconTile'

type Props = {
  tiles: HomeTile[]
  addressMode: BookmarkAddressMode
}

type Section = {
  key: string
  title: string
  bookmarks: Bookmark[]
}

/** 浏览态首页：按 sun-panel 的「分组 + 宫格」呈现。
 *  未归入文件夹的书签组成第一组（我的书签），每个文件夹各成一组并直接展开成员，
 *  这样每一行图标高度一致、网格不会因为 2×2 文件夹而参差错位。
 *  编辑态仍然回到可拖拽的平铺网格（见 App.tsx），保证排序与合并逻辑不变。 */
export function HomeSections({ tiles, addressMode }: Props) {
  const loose: Bookmark[] = []
  const groups: Section[] = []

  for (const tile of tiles) {
    if (tile.type === 'folder') {
      groups.push({ key: `f-${tile.name}`, title: tile.name, bookmarks: tile.bookmarks })
    } else {
      loose.push(tile.bookmark)
    }
  }

  const sections: Section[] = loose.length > 0
    ? [{ key: 'loose', title: '我的书签', bookmarks: loose }, ...groups]
    : groups

  return (
    <>
      {sections.map((section) => (
        <section className="sun-group" key={section.key} aria-label={section.title}>
          <h2 className="sun-group-title">
            {section.title}
            {section.bookmarks.length > 0 && <span className="sun-group-count">{section.bookmarks.length}</span>}
          </h2>
          <div className="lh-grid" aria-label={`${section.title} 下的 ${section.bookmarks.length} 个书签`}>
            {section.bookmarks.map((bookmark, index) => (
              <IconTile
                key={bookmark.id}
                bookmark={bookmark}
                dataKey={`b-${bookmark.id}`}
                addressMode={addressMode}
                index={index}
              />
            ))}
          </div>
        </section>
      ))}
    </>
  )
}
