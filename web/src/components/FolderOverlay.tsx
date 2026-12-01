import { useEffect } from 'react'
import type { Bookmark } from '../types'
import { bookmarkHref, bookmarkTarget } from '../lib'
import type { BookmarkAddressMode } from '../network'
import { BookmarkIcon } from './BookmarkIcon'
import { CloseIcon, FolderIcon } from './Icons'

type Props = {
  name: string
  bookmarks: Bookmark[]
  addressMode: BookmarkAddressMode
  onClose: () => void
}

/** 文件夹展开：从网格中浮起的一张玻璃面板，大图标直接打开，遮罩 / Esc 收起。 */
export function FolderOverlay({ name, bookmarks, addressMode, onClose }: Props) {
  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if (event.key === 'Escape') onClose()
    }
    window.addEventListener('keydown', onKey)
    const previousOverflow = document.body.style.overflow
    document.body.style.overflow = 'hidden'
    return () => {
      window.removeEventListener('keydown', onKey)
      document.body.style.overflow = previousOverflow
    }
  }, [onClose])

  return (
    <div className="lh-overlay" role="presentation" onClick={onClose}>
      <div
        className="lh-overlay-panel"
        role="dialog"
        aria-modal="true"
        aria-label={`文件夹 ${name}`}
        onClick={(event) => event.stopPropagation()}
      >
        <button type="button" className="lh-overlay-close" onClick={onClose} aria-label="关闭文件夹" title="关闭">
          <CloseIcon size={17} />
        </button>
        <header className="lh-overlay-head">
          <FolderIcon size={19} />
          <h2 className="lh-overlay-title">{name}</h2>
          <span className="lh-overlay-count">{bookmarks.length} 个书签</span>
        </header>
        <div className="lh-overlay-grid">
          {bookmarks.map((bookmark, index) => {
            const href = bookmarkHref(bookmark, addressMode)
            const target = bookmarkTarget(bookmark)
            return (
              <a
                className="lh-overlay-item"
                href={href || undefined}
                target={target}
                rel={target === '_blank' ? 'noreferrer' : undefined}
                key={bookmark.id}
                style={{ '--stagger': String(Math.min(index, 20)) } as React.CSSProperties}
                title={`打开 ${bookmark.name}`}
                onClick={(event) => { if (!href) event.preventDefault() }}
              >
                <BookmarkIcon bookmark={bookmark} />
                <span className="lh-overlay-name">{bookmark.name}</span>
              </a>
            )
          })}
        </div>
      </div>
    </div>
  )
}
