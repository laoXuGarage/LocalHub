import { useState } from 'react'
import type { Bookmark } from '../types'
import { hueFor, iconKind, iconSource, iconText, initialLetter } from '../lib'

type Props = {
  bookmark: Bookmark
  compact?: boolean
}

/** 统一的书签图标：真实图片 / emoji 字形 / 首字母渐变三态，色相按 ID 稳定。 */
export function BookmarkIcon({ bookmark, compact = false }: Props) {
  const [imageFailed, setImageFailed] = useState(false)
  const previewSrc = 'iconPreview' in bookmark ? (bookmark as Bookmark & { iconPreview?: string }).iconPreview : undefined
  const kind = imageFailed ? 'fallback' : previewSrc ? 'image' : iconKind(bookmark)
  const glyph = iconText(bookmark)
  const src = previewSrc || iconSource(bookmark)
  const style = { '--card-hue': String(hueFor(bookmark.id || 0)) } as React.CSSProperties

  return (
    <span
      className={`lh-icon lh-icon--${kind}${compact ? ' is-compact' : ''}`}
      style={style}
      aria-hidden="true"
    >
      {kind === 'image' ? (
        <img
          src={src}
          alt=""
          loading="lazy"
          decoding="async"
          draggable={false}
          referrerPolicy="no-referrer"
          onError={() => setImageFailed(true)}
        />
      ) : kind === 'glyph' ? (
        <span className="lh-icon-glyph">{glyph}</span>
      ) : (
        <span className="lh-icon-initial">{initialLetter(bookmark.name)}</span>
      )}
    </span>
  )
}
