import type { Bookmark } from '../types'
import type { FolderSize } from '../folders'
import { hueFor, bookmarkHref, bookmarkTarget } from '../lib'
import type { BookmarkAddressMode } from '../network'
import { BookmarkIcon } from './BookmarkIcon'

type Props = {
  name: string
  bookmarks: Bookmark[]
  size: FolderSize
  addressMode: BookmarkAddressMode
  editing?: boolean
  dragOver?: boolean
  onOpen?: () => void
  onManage?: () => void
}

/**
 * 一级菜单上的文件夹窗口：
 * 卡片里排小图标预览，单个图标可以直接打开对应网站；点卡片空白处才展开文件夹。
 */
export function FolderTile({
  name,
  bookmarks,
  size,
  addressMode,
  editing = false,
  dragOver = false,
  onOpen,
  onManage,
}: Props) {
  const limit = size === 'grid8' ? 8 : 16
  const preview = bookmarks.slice(0, limit)
  const extra = bookmarks.length - preview.length

  return (
    <div
      className={`folder-tile folder-tile--${size}${dragOver ? ' is-drag-over' : ''}`}
      data-folder={name}
      role="button"
      tabIndex={0}
      title={editing ? '管理文件夹' : `打开 ${name}（${bookmarks.length} 个）`}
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
      <div className={`folder-tile-preview folder-tile-preview--${size}`}>
        {preview.map((bookmark) => {
          const style = { '--card-hue': String(hueFor(bookmark.id || 0)) } as React.CSSProperties
          if (editing) {
            return (
              <span className="folder-mini" style={style} key={bookmark.id} title={bookmark.name}>
                <BookmarkIcon bookmark={bookmark} compact />
              </span>
            )
          }
          const href = bookmarkHref(bookmark, addressMode)
          const target = bookmarkTarget(bookmark)
          return (
            <a
              className="folder-mini"
              href={href}
              target={target}
              rel={target === '_blank' ? 'noreferrer' : undefined}
              style={style}
              key={bookmark.id}
              title={bookmark.name}
              onClick={(event) => event.stopPropagation()}
            >
              <BookmarkIcon bookmark={bookmark} compact />
            </a>
          )
        })}
        {extra > 0 && <span className="folder-tile-more">+{extra}</span>}
      </div>
      <span className="folder-tile-name">{name}</span>
      <span className="folder-tile-count">{bookmarks.length}</span>
      {editing && (
        <span className="folder-tile-edit" aria-hidden="true">
          ⚙
        </span>
      )}
      {dragOver && <span className="folder-tile-drop">松开加入</span>}
    </div>
  )
}
