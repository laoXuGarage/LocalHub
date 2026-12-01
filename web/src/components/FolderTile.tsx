import type { Bookmark } from '../types'
import type { FolderSize } from '../folders'
import { bookmarkHref, bookmarkTarget } from '../lib'
import type { BookmarkAddressMode } from '../network'
import { BookmarkIcon } from './BookmarkIcon'
import { PencilIcon } from './Icons'

type Props = {
  name: string
  bookmarks: Bookmark[]
  size: FolderSize
  addressMode: BookmarkAddressMode
  editing?: boolean
  dragOver?: boolean
  index?: number
  onOpen?: () => void
  onManage?: () => void
}

/** iTab 风格文件夹：半透明方块里 2×2 迷你图标，名称显示在卡片下方；
 *  8 格档为 150×150 标准方块，16 格档跨 4×4 单元。 */
export function FolderTile({
  name,
  bookmarks,
  size,
  addressMode,
  editing = false,
  dragOver = false,
  index = 0,
  onOpen,
  onManage,
}: Props) {
  const limit = size === 'grid8' ? 4 : 16
  const preview = bookmarks.slice(0, limit)
  const extra = bookmarks.length - preview.length
  const style = { '--stagger': String(Math.min(index, 14)) } as React.CSSProperties

  return (
    <div
      className={`lh-folder lh-folder--${size}${dragOver ? ' is-drag-over' : ''}`}
      data-folder={name}
      role="button"
      tabIndex={0}
      aria-label={`${editing ? '管理' : '打开'}文件夹 ${name}，共 ${bookmarks.length} 个书签`}
      title={editing ? '管理文件夹' : `打开 ${name}（${bookmarks.length} 个）`}
      style={style}
      onClick={() => (editing ? onManage?.() : onOpen?.())}
      onKeyDown={(event) => {
        if (event.target !== event.currentTarget) return
        if (event.key === 'Enter' || event.key === ' ') {
          event.preventDefault()
          if (editing) onManage?.()
          else onOpen?.()
        }
      }}
    >
      <div className="lh-folder-grid">
        {preview.map((bookmark) => {
          const href = bookmarkHref(bookmark, addressMode)
          const target = bookmarkTarget(bookmark)
          if (editing || !href) {
            return (
              <span className="lh-folder-mini" key={bookmark.id} title={bookmark.name}>
                <BookmarkIcon bookmark={bookmark} compact />
              </span>
            )
          }
          return (
            <a
              className="lh-folder-mini"
              href={href}
              target={target}
              rel={target === '_blank' ? 'noreferrer' : undefined}
              key={bookmark.id}
              title={bookmark.name}
              onClick={(event) => event.stopPropagation()}
            >
              <BookmarkIcon bookmark={bookmark} compact />
            </a>
          )
        })}
        {extra > 0 && <span className="lh-folder-more">+{extra}</span>}
      </div>

      <span className="lh-folder-name" title={name}>{name}</span>
      {editing && <span className="lh-folder-edit-badge" aria-hidden="true"><PencilIcon size={13} /></span>}
      {dragOver && <span className="lh-folder-drop">松开加入「{name}」</span>}
    </div>
  )
}
