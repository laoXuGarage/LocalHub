import type { Bookmark } from '../types'
import type { FolderSize } from '../folders'
import { bookmarkHref, bookmarkTarget } from '../lib'
import type { BookmarkAddressMode } from '../network'
import { BookmarkIcon } from './BookmarkIcon'
import { ArrowRightIcon, FolderIcon } from './Icons'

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

/** 首页文件夹窗口：玻璃面板里直接点小图标打开，点空白处展开整个文件夹。 */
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
  const limit = size === 'grid8' ? 8 : 16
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
      <div className="lh-folder-head">
        <FolderIcon size={15} />
        <span className="lh-folder-title">{name}</span>
        <span className="lh-folder-count">{bookmarks.length}</span>
        {editing && <span className="lh-folder-edit" aria-hidden="true"><ArrowRightIcon size={14} /></span>}
      </div>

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

      <div className="lh-folder-foot">
        <ArrowRightIcon size={12} />
        <span>{editing ? '点击管理' : '点击展开全部'}</span>
      </div>
      {dragOver && <span className="lh-folder-drop">松开加入「{name}」</span>}
    </div>
  )
}
