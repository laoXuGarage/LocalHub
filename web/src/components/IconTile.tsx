import { useRef } from 'react'
import type { Bookmark } from '../types'
import { bookmarkHref, bookmarkTarget } from '../lib'
import type { BookmarkAddressMode } from '../network'
import type { DraftBookmark } from '../editor'
import { BookmarkIcon } from './BookmarkIcon'
import { GripIcon } from './Icons'

type Props = {
  bookmark: Bookmark | DraftBookmark
  addressMode: BookmarkAddressMode
  editing?: boolean
  dragOver?: boolean
  mergeHint?: boolean
  dataKey?: string
  index?: number
  onOpen?: () => void
  onEdit?: () => void
  onTileDragStart?: (event: React.PointerEvent<HTMLElement>) => void
}

/** 按住移动超过该距离才进入拖拽，普通点击不受影响。 */
const DRAG_THRESHOLD_PX = 6

/** 悬停提示里同时展示局域网 / 外网双地址与当前生效地址，让 AUTO/LAN/WAN 切换可见。 */
function addressTitle(bookmark: Bookmark | DraftBookmark, href: string): string {
  const lan = bookmark.lan_url?.trim() || '未设置'
  const wan = bookmark.wan_url?.trim() || '未设置'
  return `${bookmark.name}\n局域网：${lan}\n外网：${wan}\n当前打开：${href || '未设置'}`
}

/** 首页一枚书签：纯图标 + 下方文字，不带卡片边框/背景，图标无白色外圈。
 *  浏览态与编辑态都支持「直接按住图标拖动排序」（与 iTab 一致）：
 *  指针移动超过阈值后交给上层开始拖拽，并吞掉这一次 click，避免松手误触。 */
export function IconTile({
  bookmark,
  addressMode,
  editing = false,
  dragOver = false,
  mergeHint = false,
  dataKey,
  index = 0,
  onOpen,
  onEdit,
  onTileDragStart,
}: Props) {
  const href = bookmarkHref(bookmark, addressMode)
  const target = bookmarkTarget(bookmark)
  const style = { '--stagger': String(Math.min(index, 14)) } as React.CSSProperties
  const pendingDragRef = useRef<{ x: number; y: number } | null>(null)
  const suppressClickRef = useRef(false)

  const dragHandlers = {
    draggable: false as const,
    onPointerDown: (event: React.PointerEvent<HTMLElement>) => {
      // 每次新交互先复位，避免上一次拖拽未产生 click 时残留标志吞掉下次点击。
      suppressClickRef.current = false
      if (!onTileDragStart || event.button !== 0) return
      pendingDragRef.current = { x: event.clientX, y: event.clientY }
      try {
        event.currentTarget.setPointerCapture(event.pointerId)
      } catch {
        /* setPointerCapture 不可用时退化为窗口级监听 */
      }
    },
    onPointerMove: (event: React.PointerEvent<HTMLElement>) => {
      const pending = pendingDragRef.current
      if (!pending || suppressClickRef.current) return
      if (Math.hypot(event.clientX - pending.x, event.clientY - pending.y) < DRAG_THRESHOLD_PX) return
      suppressClickRef.current = true
      onTileDragStart?.(event)
    },
    onPointerUp: () => { pendingDragRef.current = null },
    onPointerCancel: () => { pendingDragRef.current = null },
    onDragStart: (event: React.DragEvent<HTMLElement>) => event.preventDefault(),
  }

  const handleClick = (event: React.MouseEvent<HTMLElement>) => {
    if (suppressClickRef.current) {
      suppressClickRef.current = false
      event.preventDefault()
      return
    }
    if (editing) onEdit?.()
    else {
      if (!href) event.preventDefault()
      onOpen?.()
    }
  }

  if (editing) {
    return (
      <div
        className={`lh-tile lh-tile--editing${dragOver ? ' is-drag-over' : ''}${mergeHint ? ' is-merge-hint' : ''}`}
        data-key={dataKey}
        style={style}
        role="button"
        tabIndex={0}
        aria-label={`编辑书签 ${bookmark.name}（按住可拖动排序）`}
        title={mergeHint ? '松开即可把它放进文件夹' : '按住拖动排序 · 点击编辑书签'}
        {...dragHandlers}
        onClick={handleClick}
        onKeyDown={(event) => {
          if (event.target !== event.currentTarget) return
          if (event.key === 'Enter' || event.key === ' ') {
            event.preventDefault()
            onEdit?.()
          }
        }}
      >
        <span className="lh-tile-icon"><BookmarkIcon bookmark={bookmark} /></span>
        <span className="lh-tile-label" title={bookmark.name}>{bookmark.name}</span>
        <button
          type="button"
          className="lh-tile-drag"
          aria-label="拖动书签"
          title="拖动：移动位置；停在另一个图标上可合成文件夹"
          onPointerDown={(event) => {
            event.stopPropagation()
            onTileDragStart?.(event)
          }}
          onClick={(event) => event.stopPropagation()}
        >
          <GripIcon size={15} />
        </button>
        {mergeHint && <span className="lh-tile-merge">放入文件夹</span>}
      </div>
    )
  }

  return (
    <a
      className="lh-tile"
      href={href || undefined}
      target={target}
      rel={target === '_blank' ? 'noreferrer' : undefined}
      data-key={dataKey}
      style={style}
      title={addressTitle(bookmark, href)}
      aria-label={bookmark.name}
      {...dragHandlers}
      onClick={handleClick}
    >
      <span className="lh-tile-icon"><BookmarkIcon bookmark={bookmark} /></span>
      <span className="lh-tile-label">{bookmark.name}</span>
    </a>
  )
}
