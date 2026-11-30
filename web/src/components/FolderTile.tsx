import type { Bookmark } from '../types'
import type { FolderSize } from '../folders'
import { hueFor } from '../lib'
import { BookmarkIcon } from './BookmarkIcon'

type Props = {
  name: string
  bookmarks: Bookmark[]
  size: FolderSize
  editing?: boolean
  dragOver?: boolean
  onOpen?: (anchor: DOMRect) => void
  onManage?: () => void
}

/** 一级菜单上的文件夹窗口：预览若干图标，点开在当前位置放大展开。 */
export function FolderTile({ name, bookmarks, size, editing = false, dragOver = false, onOpen, onManage }: Props) {
  const limit = size === 'small' ? 6 : size === 'medium' ? 9 : 16
  const preview = bookmarks.slice(0, limit)
  const extra = bookmarks.length - preview.length

  return (
    <div
      className={`folder-tile folder-tile--${size}${dragOver ? ' is-drag-over' : ''}`}
      data-folder={name}
      role="button"
      tabIndex={0}
      title={editing ? '管理文件夹' : `打开 ${name}（${bookmarks.length} 个）`}
      onClick={(event) => (editing ? onManage?.() : onOpen?.(event.currentTarget.getBoundingClientRect()))}
      onKeyDown={(event) => {
        if (event.target !== event.currentTarget) return
        if (event.key === 'Enter' || event.key === ' ') {
          event.preventDefault()
          if (editing) onManage?.()
          else onOpen?.(event.currentTarget.getBoundingClientRect())
        }
      }}
    >
      <div className={`folder-tile-preview folder-tile-preview--${size}`}>
        {preview.map((bookmark) => (
          <span
            className="folder-mini"
            style={{ '--card-hue': String(hueFor(bookmark.id || 0)) } as React.CSSProperties}
            key={bookmark.id}
          >
            <BookmarkIcon bookmark={bookmark} compact />
          </span>
        ))}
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
