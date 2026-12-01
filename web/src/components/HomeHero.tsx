import { useEffect, useMemo, useState } from 'react'
import { CloseIcon, SearchIcon, SparkleIcon } from './Icons'

type Props = {
  query: string
  onQueryChange: (value: string) => void
  onOpenPalette: () => void
  total: number
  folderCount: number
  networkLabel: string
}

function greetingFor(hour: number): string {
  if (hour < 5) return '夜深了'
  if (hour < 11) return '早上好'
  if (hour < 13) return '中午好'
  if (hour < 18) return '下午好'
  if (hour < 23) return '晚上好'
  return '夜深了'
}

/** 首页 Hero：时间、问候、即时搜索与轻量状态摘要。 */
export function HomeHero({ query, onQueryChange, onOpenPalette, total, folderCount, networkLabel }: Props) {
  const [now, setNow] = useState(() => new Date())

  useEffect(() => {
    const timer = window.setInterval(() => setNow(new Date()), 1000)
    return () => window.clearInterval(timer)
  }, [])

  const time = useMemo(() => {
    const hh = String(now.getHours()).padStart(2, '0')
    const mm = String(now.getMinutes()).padStart(2, '0')
    const ss = String(now.getSeconds()).padStart(2, '0')
    return { hh, mm, ss }
  }, [now])

  const dateLabel = useMemo(
    () => new Intl.DateTimeFormat('zh-CN', { month: 'long', day: 'numeric', weekday: 'long' }).format(now),
    [now],
  )

  return (
    <section className="lh-hero" aria-label="首页概览">
      <div className="lh-hero-inner">
        <div className="lh-hero-time" aria-label={`当前时间 ${time.hh}:${time.mm}`}>
          <span>{time.hh}:{time.mm}</span>
          <small>:{time.ss}</small>
        </div>
        <h1 className="lh-hero-greeting">{greetingFor(now.getHours())}</h1>
        <p className="lh-hero-sub">{dateLabel} · 你的服务与书签，都在这里</p>

        <div className="lh-searchbar" role="search">
          <SearchIcon size={19} className="lh-searchbar-icon" />
          <input
            className="lh-searchbar-input"
            type="search"
            value={query}
            placeholder="搜索书签、名称或网址…"
            aria-label="即时搜索书签"
            autoComplete="off"
            autoCorrect="off"
            spellCheck={false}
            onChange={(event) => onQueryChange(event.target.value)}
          />
          {query ? (
            <button type="button" className="lh-searchbar-clear" onClick={() => onQueryChange('')} aria-label="清空搜索" title="清空搜索">
              <CloseIcon size={14} />
            </button>
          ) : null}
          <button type="button" className="lh-searchbar-kbd" onClick={onOpenPalette} title="打开全局搜索（⌘K / Ctrl+K）">
            <span>⌘</span><span>K</span>
          </button>
        </div>

        <div className="lh-hero-meta">
          <span className="lh-hero-stat"><SparkleIcon size={13} /><b>{total}</b> 个书签</span>
          {folderCount > 0 && <span className="lh-hero-stat"><b>{folderCount}</b> 个文件夹</span>}
          <span className="lh-hero-stat">网络 <b>{networkLabel}</b></span>
        </div>
      </div>
    </section>
  )
}
