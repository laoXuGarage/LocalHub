import { useEffect, useMemo, useState } from 'react'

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

/** sun-panel 规格的页头：居中「品牌名 | 时钟」，其下一行小字日期（含农历）。
 *  时钟每秒走一次；分钟数变化才重写文本，避免无谓重排。 */
export function SunHeader({ brand = 'LocalHub' }: { brand?: string }) {
  const [now, setNow] = useState(() => new Date())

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
    const lunar = lunarLabel(now)
    const solar = `${monthDay} ${weekday}`
    return lunar ? `${solar} · ${lunar}` : solar
  }, [now])

  return (
    <header className="sun-head" aria-label="页头">
      <div className="sun-head-row">
        <span className="sun-brand">{brand}</span>
        <span className="sun-sep" aria-hidden="true">|</span>
        <time className="sun-clock" dateTime={now.toISOString()} aria-label={`当前时间 ${time}`}>{time}</time>
      </div>
      <p className="sun-date">{dateLabel}</p>
    </header>
  )
}
