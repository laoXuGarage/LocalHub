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
  onDragStart?: (event: React.PointerEvent<HTMLButtonElement>) => void
}

/** 首页一枚书签：纯图标 + 下方文字，不带卡片边框/背景；编辑态显示拖拽手柄。 */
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
  onDragStart,
}: Props) {
  const href = bookmarkHref(bookmark, addressMode)
  const target = bookmarkTarget(bookmark)
  const style = { '--stagger': String(Math.min(index, 14)) } as React.CSSProperties

  if (editing) {
    return (
      <div
        className={`lh-tile lh-tile--editing${dragOver ? ' is-drag-over' : ''}${mergeHint ? ' is-merge-hint' : ''}`}
        data-key={dataKey}
        style={style}
        role="button"
        tabIndex={0}
        aria-label={`编辑书签 ${bookmark.name}`}
        title={mergeHint ? '松开即可把它放进文件夹' : '点击编辑书签'}
        onClick={() => onEdit?.()}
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
          onPointerDown={(event) => onDragStart?.(event)}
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
      style={style}
      title={bookmark.name}
      aria-label={bookmark.name}
      onClick={(event) => {
        if (!href) event.preventDefault()
        onOpen?.()
      }}
    >
      <span className="lh-tile-icon"><BookmarkIcon bookmark={bookmark} /></span>
      <span className="lh-tile-label">{bookmark.name}</span>
    </a>
  )
}
