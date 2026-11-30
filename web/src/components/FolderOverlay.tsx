import { useEffect } from 'react'
import type { Bookmark } from '../types'
import { bookmarkHref, bookmarkTarget, hueFor } from '../lib'
import type { BookmarkAddressMode } from '../network'
import { BookmarkIcon } from './BookmarkIcon'
import { CloseIcon } from './Icons'

type Props = {
  name: string
  bookmarks: Bookmark[]
  addressMode: BookmarkAddressMode
  anchor?: DOMRect | null
  onClose: () => void
}

/** 文件夹展开：原地放大成一块面板，里面是图标网格；点遮罩或 Esc 收起。 */
export function FolderOverlay({ name, bookmarks, addressMode, anchor, onClose }: Props) {
  const vw = window.innerWidth
  const vh = window.innerHeight
  const panelWidth = Math.min(920, vw - 48)
  const left = anchor ? Math.max(24, Math.min(anchor.left - 12, vw - panelWidth - 24)) : (vw - panelWidth) / 2
  const top = anchor ? Math.max(88, Math.min(anchor.top - 10, vh - Math.min(520, vh * 0.62))) : 120
  const originX = anchor ? anchor.left + anchor.width / 2 - left : panelWidth / 2
  const originY = anchor ? anchor.top + anchor.height / 2 - top : 0
  const startScale = anchor ? Math.max(0.22, Math.min(1, anchor.width / panelWidth)) : 0.94
  const panelStyle = {
    left: `${left}px`,
    top: `${top}px`,
    width: `${panelWidth}px`,
    maxHeight: `${vh - top - 32}px`,
    '--folder-origin': `${originX}px ${originY}px`,
    '--folder-start-scale': String(startScale),
  } as React.CSSProperties
  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if (event.key === 'Escape') onClose()
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [onClose])

  return (
    <div className="folder-overlay" role="dialog" aria-modal="true" aria-label={`文件夹 ${name}`} onClick={onClose}>
      <div className="folder-panel folder-panel--anchored" style={panelStyle} onClick={(event) => event.stopPropagation()}>
        <header className="folder-panel-head">
          <div>
            <strong>{name}</strong>
            <span>{bookmarks.length} 个书签</span>
          </div>
          <button type="button" className="icon-button" onClick={onClose} aria-label="关闭文件夹" title="关闭">
            <CloseIcon size={18} />
          </button>
        </header>
        <div className="folder-panel-grid">
          {bookmarks.map((bookmark) => {
            const href = bookmarkHref(bookmark, addressMode)
            const target = bookmarkTarget(bookmark)
            return (
              <a
                className="icon-tile"
                href={href}
                target={target}
                rel={target === '_blank' ? 'noreferrer' : undefined}
                key={bookmark.id}
                style={{ '--card-hue': String(hueFor(bookmark.id)) } as React.CSSProperties}
                title={bookmark.name}
              >
                <BookmarkIcon bookmark={bookmark} />
                <span className="icon-tile-name">{bookmark.name}</span>
              </a>
            )
          })}
        </div>
      </div>
    </div>
  )
}
