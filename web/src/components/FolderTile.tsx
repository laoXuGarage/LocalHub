import type { Bookmark } from '../types'
import { bookmarkHref, bookmarkTarget } from '../lib'
import type { BookmarkAddressMode } from '../network'
import { BookmarkIcon } from './BookmarkIcon'
import { PencilIcon } from './Icons'

type Props = {
  name: string
  bookmarks: Bookmark[]
  addressMode: BookmarkAddressMode
  editing?: boolean
  dragOver?: boolean
  index?: number
  onOpen?: () => void
  onManage?: () => void
}

/**
 * iTab 2×2 文件夹：所有文件夹统一尺寸（150×150，跨 2×2 单元），不再有放大档。
 * 缩略图固定 2×2 四格，左上 / 右上 / 左下放 3 个 54px 迷你图标，
 * 右下角是 +N 计数格；第 4 个及以后的图标不出现在首页，
 * 必须点开文件夹浮层才看得见（与 iTab 一致）。
 */
export function FolderTile({
  name,
  bookmarks,
  addressMode,
  editing = false,
  dragOver = false,
  index = 0,
  onOpen,
  onManage,
}: Props) {
  const preview = bookmarks.slice(0, 3)
  const extra = bookmarks.length - preview.length
  const style = { '--stagger': String(Math.min(index, 14)) } as React.CSSProperties

  return (
    <div
      className={`lh-folder${dragOver ? ' is-drag-over' : ''}`}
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
        {/* 第 4 格恒占位：还有剩余时显示 +N，否则留空（iTab 的 2×2 规则） */}
        <span className={`lh-folder-more${extra > 0 ? '' : ' is-empty'}`} aria-hidden="true">
          {extra > 0 ? `+${extra}` : ''}
        </span>
      </div>

      <span className="lh-folder-name" title={name}>{name}</span>
      {editing && <span className="lh-folder-edit-badge" aria-hidden="true"><PencilIcon size={13} /></span>}
      {dragOver && <span className="lh-folder-drop">松开加入「{name}」</span>}
    </div>
  )
}
