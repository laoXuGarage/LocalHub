import { useRef } from 'react'
import type { Bookmark } from '../types'
import { bookmarkHref, bookmarkTarget } from '../lib'
import type { BookmarkAddressMode } from '../network'
import { folderLayoutMeta, folderVisibleIcons, type FolderSize } from '../folders'
import { BookmarkIcon } from './BookmarkIcon'
import { PencilIcon } from './Icons'

type Props = {
  name: string
  bookmarks: Bookmark[]
  addressMode: BookmarkAddressMode
  /** iTab 五档布局：1x1 / 2x1 / 1x2 / 2x2 / 4x2，由用户在编辑态手动选择。 */
  size: FolderSize
  editing?: boolean
  dragOver?: boolean
  index?: number
  dataKey?: string
  onOpen?: () => void
  onManage?: () => void
  onTileDragStart?: (event: React.PointerEvent<HTMLElement>) => void
}

/** 按住移动超过该距离才进入拖拽，普通点击不受影响。 */
const DRAG_THRESHOLD_PX = 6

/**
 * iTab 文件夹：尺寸由档位决定（不再统一 2×2，也不随成员数自动放大）。
 * 每档内部是固定格子网格：前 slots-1 格放缩略图标，最后一格是 +N 计数位；
 * 超出首页展示数量的成员一律点开文件夹浮层才看得见。
 */
export function FolderTile({
  name,
  bookmarks,
  addressMode,
  size,
  editing = false,
  dragOver = false,
  index = 0,
  dataKey,
  onOpen,
  onManage,
  onTileDragStart,
}: Props) {
  const meta = folderLayoutMeta(size)
  const shown = bookmarks.slice(0, folderVisibleIcons(size))
  const extra = bookmarks.length - shown.length
  const style = { '--stagger': String(Math.min(index, 14)) } as React.CSSProperties
  const pendingDragRef = useRef<{ x: number; y: number } | null>(null)
  const suppressClickRef = useRef(false)

  return (
    <div
      className={`lh-folder lh-folder--${size}${dragOver ? ' is-drag-over' : ''}${editing ? ' is-editing' : ''}`}
      data-folder={name}
      data-key={dataKey}
      role="button"
      tabIndex={0}
      draggable={false}
      aria-label={`${editing ? '管理' : '打开'}文件夹 ${name}，共 ${bookmarks.length} 个书签，布局 ${size}`}
      title={editing ? '拖动可排序 · 点击管理文件夹' : `打开 ${name}（${bookmarks.length} 个）`}
      style={style}
      onClick={(event) => {
        if (suppressClickRef.current) {
          suppressClickRef.current = false
          event.preventDefault()
          return
        }
        if (editing) onManage?.()
        else onOpen?.()
      }}
      onKeyDown={(event) => {
        if (event.target !== event.currentTarget) return
        if (event.key === 'Enter' || event.key === ' ') {
          event.preventDefault()
          if (editing) onManage?.()
          else onOpen?.()
        }
      }}
      onPointerDown={(event) => {
        suppressClickRef.current = false
        if (!onTileDragStart || event.button !== 0) return
        pendingDragRef.current = { x: event.clientX, y: event.clientY }
        try {
          event.currentTarget.setPointerCapture(event.pointerId)
        } catch {
          /* setPointerCapture 不可用时退化为窗口级监听 */
        }
      }}
      onPointerMove={(event) => {
        const pending = pendingDragRef.current
        if (!pending || suppressClickRef.current) return
        if (Math.hypot(event.clientX - pending.x, event.clientY - pending.y) < DRAG_THRESHOLD_PX) return
        suppressClickRef.current = true
        onTileDragStart?.(event)
      }}
      onPointerUp={() => { pendingDragRef.current = null }}
      onPointerCancel={() => { pendingDragRef.current = null }}
      onDragStart={(event) => event.preventDefault()}
    >
      <div
        className="lh-folder-grid"
        style={{
          gridTemplateColumns: `repeat(${meta.innerCols}, 1fr)`,
          gridTemplateRows: `repeat(${meta.innerRows}, 1fr)`,
        }}
      >
        {Array.from({ length: meta.slots }, (_, slot) => {
          const bookmark = shown[slot]
          if (!bookmark) {
            if (slot === meta.slots - 1) {
              return (
                <span key="more" className={`lh-folder-more${extra > 0 ? '' : ' is-empty'}`} aria-hidden="true">
                  {extra > 0 ? `+${extra}` : ''}
                </span>
              )
            }
            return <span key={`empty-${slot}`} className="lh-folder-cell is-empty" aria-hidden="true" />
          }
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
      </div>

      <span className="lh-folder-name" title={name}>{name}</span>
      {editing && <span className="lh-folder-edit-badge" aria-hidden="true"><PencilIcon size={13} /></span>}
      {dragOver && <span className="lh-folder-drop">松开加入「{name}」</span>}
    </div>
  )
}
