import type { Bookmark } from '../types'
import { bookmarkHref, bookmarkTarget, hueFor } from '../lib'
import type { BookmarkAddressMode } from '../network'
import type { DraftBookmark } from '../editor'
import { BookmarkIcon } from './BookmarkIcon'

type Props = {
  bookmark: Bookmark | DraftBookmark
  addressMode: BookmarkAddressMode
  editing?: boolean
  dragOver?: boolean
  mergeHint?: boolean
  dataKey?: string
  onOpen?: () => void
  onEdit?: () => void
  onDragStart?: (event: React.PointerEvent<HTMLButtonElement>) => void
}

/** 一级菜单上的单个书签图标：一个格子一个图标，名称在图标下方。 */
export function IconTile({
  bookmark,
  addressMode,
  editing = false,
  dragOver = false,
  mergeHint = false,
  dataKey,
  onOpen,
  onEdit,
  onDragStart,
}: Props) {
  const href = bookmarkHref(bookmark, addressMode)
  const target = bookmarkTarget(bookmark)
  const style = { '--card-hue': String(hueFor(bookmark.id || 0)) } as React.CSSProperties

  if (editing) {
    return (
      <div
        className={`icon-tile${dragOver ? ' is-drag-over' : ''}${mergeHint ? ' is-merge-hint' : ''}`}
        data-key={dataKey}
        style={style}
        role="button"
        tabIndex={0}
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
        <BookmarkIcon bookmark={bookmark} />
        <span className="icon-tile-name" title={bookmark.name}>
          {bookmark.name}
        </span>
        <button
          type="button"
          className="icon-tile-drag"
          aria-label="拖动书签"
          title="拖动：移动位置；停在另一个图标上可合成文件夹"
          onPointerDown={(event) => onDragStart?.(event)}
          onClick={(event) => event.stopPropagation()}
        >
          <span className="drag-dots" aria-hidden="true">⠿</span>
        </button>
        {mergeHint && <span className="icon-tile-merge">放入文件夹</span>}
      </div>
    )
  }

  return (
    <a
      className="icon-tile"
      href={href}
      target={target}
      rel={target === '_blank' ? 'noreferrer' : undefined}
      style={style}
      title={bookmark.name}
      onClick={() => onOpen?.()}
    >
      <BookmarkIcon bookmark={bookmark} />
      <span className="icon-tile-name">{bookmark.name}</span>
    </a>
  )
}
