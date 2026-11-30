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
  onClose: () => void
}

/** 文件夹展开：接近整宽的深色横条，大图标带名称，点图标直接打开；点遮罩或 Esc 收起。 */
export function FolderOverlay({ name, bookmarks, addressMode, onClose }: Props) {
  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if (event.key === 'Escape') onClose()
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [onClose])

  return (
    <div className="folder-overlay" role="dialog" aria-modal="true" aria-label={`文件夹 ${name}`} onClick={onClose}>
      <div className="folder-panel folder-panel--bar" onClick={(event) => event.stopPropagation()}>
        <button type="button" className="folder-panel-close icon-button" onClick={onClose} aria-label="关闭文件夹" title="关闭">
          <CloseIcon size={18} />
        </button>
        <header className="folder-panel-head folder-panel-head--center">
          <strong>{name}</strong>
          <span>{bookmarks.length} 个书签</span>
        </header>
        <div className="folder-panel-grid folder-panel-grid--big">
          {bookmarks.map((bookmark) => {
            const href = bookmarkHref(bookmark, addressMode)
            const target = bookmarkTarget(bookmark)
            return (
              <a
                className="folder-big-item"
                href={href}
                target={target}
                rel={target === '_blank' ? 'noreferrer' : undefined}
                key={bookmark.id}
                style={{ '--card-hue': String(hueFor(bookmark.id)) } as React.CSSProperties}
                title={`打开 ${bookmark.name}`}
              >
                <BookmarkIcon bookmark={bookmark} />
                <span className="folder-big-name">{bookmark.name}</span>
              </a>
            )
          })}
        </div>
      </div>
    </div>
  )
}
