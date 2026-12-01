import { useEffect, useMemo, useRef, useState } from 'react'
import { BrandMark, CloseIcon, SearchIcon } from './Icons'

type Props = {
  query: string
  onQueryChange: (value: string) => void
  onOpenPalette: () => void
}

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

/** 首页 Hero：iTab 规格 —— 居中 70px 时钟 + 一行日期（含农历）+ 600×46 胶囊搜索框。 */
export function HomeHero({ query, onQueryChange, onOpenPalette }: Props) {
  const [now, setNow] = useState(() => new Date())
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

  return (
    <section className="lh-hero" aria-label="首页概览">
      <div className="lh-hero-inner">
        <p className="lh-hero-time" aria-label={`当前时间 ${time}`}>{time}</p>
        <p className="lh-hero-date">{dateLabel}</p>

        <div className="lh-searchbar" role="search">
          <button
            type="button"
            className="lh-searchbar-engine"
            onClick={onOpenPalette}
            aria-label="打开全局搜索"
            title="全局搜索（⌘K / Ctrl+K）"
          >
            <BrandMark size={20} />
          </button>
          <input
            ref={inputRef}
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
          <button
            type="button"
            className="lh-searchbar-submit"
            onClick={() => inputRef.current?.focus()}
            aria-label="聚焦搜索框"
            title="搜索书签"
          >
            <SearchIcon size={19} />
          </button>
        </div>
      </div>
    </section>
  )
}
