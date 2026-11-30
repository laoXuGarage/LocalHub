import { useState } from 'react'
import type { Bookmark } from '../types'
import { iconKind, iconSource, iconText, initialLetter } from '../lib'

type Props = {
  bookmark: Bookmark
  compact?: boolean
}

/** 统一的图标渲染：真实图片、emoji/字形、首字母兜底三态。 */
export function BookmarkIcon({ bookmark, compact = false }: Props) {
  const [imageFailed, setImageFailed] = useState(false)
  const previewSrc = 'iconPreview' in bookmark ? (bookmark as Bookmark & { iconPreview?: string }).iconPreview : undefined
  const kind = imageFailed ? 'fallback' : previewSrc ? 'image' : iconKind(bookmark)
  const glyph = iconText(bookmark)
  const src = previewSrc || iconSource(bookmark)

  return (
    <span className={`bookmark-icon bookmark-icon--${kind}${compact ? ' is-compact' : ''}`} aria-hidden="true">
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
        <span className="bookmark-glyph">{glyph}</span>
      ) : (
        <span className="bookmark-initial">{initialLetter(bookmark.name)}</span>
      )}
    </span>
  )
}
