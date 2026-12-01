import { useDeferredValue, useEffect, useMemo, useRef, useState } from 'react'
import type { Bookmark } from '../types'
import { bookmarkHref, bookmarkTarget } from '../lib'
import type { BookmarkAddressMode } from '../network'
import { searchBookmarks } from '../search'
import { BookmarkIcon } from './BookmarkIcon'
import { ArrowRightIcon, BookmarkIcon as BookmarkGlyph, CloseIcon, SearchIcon, SparkleIcon } from './Icons'

type Props = {
  bookmarks: Bookmark[]
  addressMode: BookmarkAddressMode
  initialQuery?: string
  onClose: () => void
}

function openBookmark(bookmark: Bookmark, addressMode: BookmarkAddressMode, onClose: () => void) {
  const href = bookmarkHref(bookmark, addressMode)
  if (!href) return
  const target = bookmarkTarget(bookmark)
  onClose()
  if (target === '_blank') {
    window.open(href, '_blank', 'noopener,noreferrer')
  } else {
    window.location.assign(href)
  }
}

export function SpotlightSearch({ bookmarks, addressMode, initialQuery = '', onClose }: Props) {
  const [query, setQuery] = useState(initialQuery)
  const [activeIndex, setActiveIndex] = useState(0)
  const inputRef = useRef<HTMLInputElement>(null)
  const listRef = useRef<HTMLDivElement>(null)
  const deferredQuery = useDeferredValue(query)
  const results = useMemo(() => searchBookmarks(bookmarks, deferredQuery), [bookmarks, deferredQuery])
  const trimmedQuery = deferredQuery.trim()
  const activeResult = results[activeIndex]

  useEffect(() => {
    const opener = document.activeElement instanceof HTMLElement ? document.activeElement : null
    const previousOverflow = document.body.style.overflow
    document.body.style.overflow = 'hidden'
    inputRef.current?.focus()
    inputRef.current?.select()
    return () => {
      document.body.style.overflow = previousOverflow
      opener?.focus()
    }
  }, [])

  useEffect(() => { setActiveIndex(0) }, [deferredQuery])

  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        event.preventDefault()
        onClose()
      }
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [onClose])

  useEffect(() => {
    const item = listRef.current?.querySelector<HTMLElement>(`[data-search-index="${activeIndex}"]`)
    item?.scrollIntoView({ block: 'nearest' })
  }, [activeIndex])

  function handleInputKeyDown(event: React.KeyboardEvent<HTMLInputElement>) {
    if (event.key === 'ArrowDown') {
      event.preventDefault()
      if (results.length > 0) setActiveIndex((index) => Math.min(index + 1, results.length - 1))
    } else if (event.key === 'ArrowUp') {
      event.preventDefault()
      if (results.length > 0) setActiveIndex((index) => Math.max(index - 1, 0))
    } else if (event.key === 'Enter') {
      event.preventDefault()
      if (activeResult) openBookmark(activeResult, addressMode, onClose)
    }
  }

  return (
    <div className="lh-veil" role="presentation" onMouseDown={(event) => event.target === event.currentTarget && onClose()}>
      <div className="lh-palette" role="dialog" aria-modal="true" aria-label="搜索书签">
        <div className="lh-palette-input-row">
          <SearchIcon size={20} />
          <input
            ref={inputRef}
            className="lh-palette-input"
            type="search"
            value={query}
            placeholder="搜索书签名称、描述或 URL"
            aria-label="搜索书签"
            autoComplete="off"
            autoCorrect="off"
            spellCheck={false}
            inputMode="search"
            enterKeyHint="search"
            onChange={(event) => setQuery(event.target.value)}
            onKeyDown={handleInputKeyDown}
          />
          {query ? (
            <button type="button" className="lh-palette-clear" aria-label="清空搜索" title="清空搜索" onClick={() => setQuery('')}>
              <CloseIcon size={14} />
            </button>
          ) : null}
          <button type="button" className="lh-palette-esc" aria-label="关闭搜索" title="关闭搜索" onClick={onClose}>Esc</button>
        </div>

        <div className="lh-palette-body" ref={listRef}>
          {trimmedQuery === '' ? (
            <div className="lh-palette-initial">
              <SparkleIcon size={26} />
              <strong>搜索全部书签</strong>
              <p>输入名称、描述或 URL，支持中文、English 与部分匹配。<br />↑↓ 选择 · Enter 打开 · Esc 关闭</p>
            </div>
          ) : results.length === 0 ? (
            <div className="lh-palette-empty" role="status">
              <BookmarkGlyph size={26} />
              <strong>没有找到匹配的书签</strong>
              <p>没有名称、描述或 URL 包含「{trimmedQuery}」的书签。</p>
            </div>
          ) : (
            <>
              <div className="lh-palette-meta">
                <span>{results.length} 个结果</span>
                <span className="lh-palette-hint">↑↓ 选择 · Enter 打开</span>
              </div>
              <div className="lh-palette-results" role="listbox" aria-label="搜索结果">
                {results.map((bookmark, index) => {
                  const href = bookmarkHref(bookmark, addressMode)
                  const active = index === activeIndex
                  return (
                    <a
                      key={bookmark.id}
                      className={`lh-palette-result${active ? ' is-active' : ''}${href ? '' : ' is-disabled'}`}
                      data-search-index={index}
                      role="option"
                      aria-selected={active}
                      aria-disabled={!href}
                      href={href || undefined}
                      onClick={(event) => {
                        event.preventDefault()
                        openBookmark(bookmark, addressMode, onClose)
                      }}
                      onMouseEnter={() => setActiveIndex(index)}
                    >
                      <BookmarkIcon bookmark={bookmark} compact />
                      <span className="lh-palette-name">{bookmark.name}</span>
                      <span className="lh-palette-url">{href || '无可用地址'}</span>
                      <ArrowRightIcon size={15} className="lh-palette-enter" />
                    </a>
                  )
                })}
              </div>
            </>
          )}
        </div>
      </div>
    </div>
  )
}
