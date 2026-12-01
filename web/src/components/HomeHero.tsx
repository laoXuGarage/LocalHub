import { useDeferredValue, useEffect, useMemo, useRef, useState } from 'react'
import type { Bookmark } from '../types'
import { bookmarkHref, bookmarkTarget } from '../lib'
import type { BookmarkAddressMode } from '../network'
import { searchBookmarks } from '../search'
import {
  SEARCH_ENGINES,
  buildEngineSearchUrl,
  nextSearchEngine,
  persistSearchEngine,
  readSearchEngine,
  type SearchEngineId,
} from '../searchEngines'

type Props = {
  query: string
  onQueryChange: (value: string) => void
  bookmarks: Bookmark[]
  addressMode: BookmarkAddressMode
}

const MAX_BOOKMARK_RESULTS = 6

const CN_DIGITS = ['', '一', '二', '三', '四', '五', '六', '七', '八', '九', '十']

function chineseDay(day: number): string {
  if (day <= 10) return `初${CN_DIGITS[day]}`
  if (day < 20) return `十${CN_DIGITS[day - 10]}`
  if (day === 20) return '二十'
  if (day < 30) return `廿${CN_DIGITS[day - 20]}`
  if (day === 30) return '三十'
  return String(day)
}

function lunarLabel(date: Date): string {
  try {
    const parts = new Intl.DateTimeFormat('zh-CN-u-ca-chinese', { month: 'long', day: 'numeric' }).formatToParts(date)
    const month = parts.find((part) => part.type === 'month')?.value ?? ''
    const day = Number(parts.find((part) => part.type === 'day')?.value ?? 0)
    return month && day ? `${month}${chineseDay(day)}` : ''
  } catch {
    return ''
  }
}

function hostOf(href: string | null): string {
  if (!href) return ''
  try {
    return new URL(href).hostname
  } catch {
    return href.slice(0, 30)
  }
}

/** 首页 Hero：iTab 规格 —— 居中 70px 时钟 + 一行日期（含农历）+ 600×46 纯净搜索框（无图标）。
 *  聚焦输入后展开结果面板：第一项用当前引擎做网页搜索，其后列出本地书签命中（点击直达），
 *  顶部可切换 Google / Bing / 百度 / DuckDuckGo，选择持久化到 localStorage。 */
export function HomeHero({ query, onQueryChange, bookmarks, addressMode }: Props) {
  const [now, setNow] = useState(() => new Date())
  const [focused, setFocused] = useState(false)
  const [activeIndex, setActiveIndex] = useState(0)
  const [engine, setEngine] = useState<SearchEngineId>(readSearchEngine)
  const inputRef = useRef<HTMLInputElement>(null)

  useEffect(() => {
    const timer = window.setInterval(() => setNow(new Date()), 1000)
    return () => window.clearInterval(timer)
  }, [])

  const time = useMemo(
    () => `${String(now.getHours()).padStart(2, '0')}:${String(now.getMinutes()).padStart(2, '0')}`,
    [now],
  )

  const dateLabel = useMemo(() => {
    const monthDay = new Intl.DateTimeFormat('zh-CN', { month: 'long', day: 'numeric' }).format(now)
    const weekday = new Intl.DateTimeFormat('zh-CN', { weekday: 'long' }).format(now)
    const solar = `${monthDay} ${weekday}`
    const lunar = lunarLabel(now)
    return lunar ? `${solar}  ${lunar}` : solar
  }, [now])

  const deferredQuery = useDeferredValue(query)
  const trimmed = deferredQuery.trim()
  const results = useMemo(() => (trimmed ? searchBookmarks(bookmarks, trimmed).slice(0, MAX_BOOKMARK_RESULTS) : []), [bookmarks, trimmed])
  const engineName = SEARCH_ENGINES.find((item) => item.id === engine)?.name ?? engine
  const panelOpen = focused && trimmed.length > 0
  const itemCount = 1 + results.length

  useEffect(() => { setActiveIndex(0) }, [trimmed, engine])

  function selectEngine(next: SearchEngineId) {
    setEngine(next)
    persistSearchEngine(next)
    inputRef.current?.focus()
  }

  function closeSearch() {
    onQueryChange('')
    setFocused(false)
    inputRef.current?.blur()
  }

  function openBookmark(bookmark: Bookmark) {
    const href = bookmarkHref(bookmark, addressMode)
    if (!href) return
    const target = bookmarkTarget(bookmark)
    closeSearch()
    if (target === '_blank') {
      window.open(href, '_blank', 'noopener,noreferrer')
    } else {
      window.location.assign(href)
    }
  }

  function runWebSearch() {
    const url = buildEngineSearchUrl(engine, trimmed)
    if (!url) return
    const opened = window.open(url, '_blank', 'noopener,noreferrer')
    if (opened) closeSearch()
    else inputRef.current?.blur()
  }

  function handleKeyDown(event: React.KeyboardEvent<HTMLInputElement>) {
    if (event.key === 'ArrowDown') {
      event.preventDefault()
      if (panelOpen) setActiveIndex((index) => Math.min(index + 1, itemCount - 1))
    } else if (event.key === 'ArrowUp') {
      event.preventDefault()
      if (panelOpen) setActiveIndex((index) => Math.max(index - 1, 0))
    } else if (event.key === 'Tab') {
      event.preventDefault()
      selectEngine(nextSearchEngine(engine))
    } else if (event.key === 'Enter') {
      event.preventDefault()
      if (!trimmed) return
      if (panelOpen && activeIndex > 0) openBookmark(results[activeIndex - 1])
      else runWebSearch()
    } else if (event.key === 'Escape') {
      event.preventDefault()
      closeSearch()
    }
  }

  return (
    <section className="lh-hero" aria-label="首页概览">
      <div className="lh-hero-inner">
        <p className="lh-hero-time" aria-label={`当前时间 ${time}`}>{time}</p>
        <p className="lh-hero-date">{dateLabel}</p>

        <div className="lh-search-shell">
          <div className="lh-searchbar" role="search">
            <input
              ref={inputRef}
              className="lh-searchbar-input"
              type="search"
              value={query}
              placeholder="搜索书签，或输入关键词搜索网页"
              aria-label="搜索本地书签或使用搜索引擎查询"
              autoComplete="off"
              autoCorrect="off"
              spellCheck={false}
              onFocus={() => setFocused(true)}
              onBlur={() => setFocused(false)}
              onChange={(event) => onQueryChange(event.target.value)}
              onKeyDown={handleKeyDown}
            />
          </div>

          {panelOpen && (
            <div className="lh-search-panel" onMouseDown={(event) => event.preventDefault()}>
              <div className="lh-search-engines" role="group" aria-label="切换搜索引擎">
                {SEARCH_ENGINES.map((item) => (
                  <button
                    key={item.id}
                    type="button"
                    className={`lh-search-engine${item.id === engine ? ' is-active' : ''}`}
                    aria-pressed={item.id === engine}
                    onClick={() => selectEngine(item.id)}
                  >
                    {item.name}
                  </button>
                ))}
              </div>

              <div className="lh-search-results" role="listbox" aria-label="搜索建议">
                <button
                  type="button"
                  className={`lh-search-item lh-search-web${activeIndex === 0 ? ' is-active' : ''}`}
                  role="option"
                  aria-selected={activeIndex === 0}
                  onMouseEnter={() => setActiveIndex(0)}
                  onClick={runWebSearch}
                >
                  <span className="lh-search-item-name">用 {engineName} 搜索「{trimmed}」</span>
                  <span className="lh-search-item-hint">↵ 网页</span>
                </button>

                {results.map((bookmark, index) => {
                  const href = bookmarkHref(bookmark, addressMode)
                  const active = activeIndex === index + 1
                  return (
                    <a
                      key={bookmark.id}
                      className={`lh-search-item${active ? ' is-active' : ''}${href ? '' : ' is-disabled'}`}
                      role="option"
                      aria-selected={active}
                      href={href || undefined}
                      onClick={(event) => {
                        event.preventDefault()
                        openBookmark(bookmark)
                      }}
                      onMouseEnter={() => setActiveIndex(index + 1)}
                    >
                      <span className="lh-search-item-name">{bookmark.name}</span>
                      <span className="lh-search-item-url">{hostOf(href) || '无可用地址'}</span>
                    </a>
                  )
                })}
              </div>

              <div className="lh-search-foot">
                <span>↑↓ 选择 · Tab 切换引擎 · Esc 清空</span>
                <button type="button" className="lh-search-clear" onClick={closeSearch}>清空</button>
              </div>
            </div>
          )}
        </div>
      </div>
    </section>
  )
}
