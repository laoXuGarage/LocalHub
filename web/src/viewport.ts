import type { LayoutDevice } from './types'

/** 与 CSS 断点保持一致：视口宽 ≤ 900px 使用手机布局。 */
export const MOBILE_MAX_WIDTH = 900

/** 纯函数，便于单测：给定视口宽度返回应使用的布局。 */
export function deviceForWidth(width: number): LayoutDevice {
  return width <= MOBILE_MAX_WIDTH ? 'mobile' : 'desktop'
}

/**
 * 读取"视觉视口"宽度。
 * iOS Safari 捏合缩放时 window.innerWidth 恒定不变（仍是 390），
 * 只有 visualViewport.width 会随缩放变化，因此必须优先用它，
 * 否则手机上放大/缩小永远不会触发布局切换。
 */
export function readViewportWidth(): number {
  if (typeof window === 'undefined') return 1280
  const visual = window.visualViewport?.width
  if (typeof visual === 'number' && visual > 0) return visual
  return window.innerWidth || 1280
}

export function detectViewportDevice(): LayoutDevice {
  return deviceForWidth(readViewportWidth())
}

/**
 * 订阅所有会让"桌面/手机布局"应该切换的事件：
 * - resize：桌面浏览器窗口拖动、iPad 分屏
 * - orientationchange：iOS Safari 横竖屏旋转（旧版本只发这个，不发 resize）
 * - visualViewport.resize：捏合缩放 / 页面缩放（Safari 的视觉视口）
 * - matchMedia change：断点跨越（部分 WebView 只发这个）
 * - pageshow：从后台恢复时补一次判定
 * 回调做了防抖，避免捏合过程中连续重排。
 */
export function watchViewportDevice(
  onChange: (device: LayoutDevice) => void,
  delayMs = 140,
): () => void {
  if (typeof window === 'undefined') return () => {}

  let last = detectViewportDevice()
  let timer: number | null = null

  const flush = () => {
    timer = null
    const next = detectViewportDevice()
    if (next !== last) {
      last = next
      onChange(next)
    }
  }

  const schedule = () => {
    if (timer !== null) window.clearTimeout(timer)
    timer = window.setTimeout(flush, delayMs)
  }

  const mql = window.matchMedia?.(`(max-width: ${MOBILE_MAX_WIDTH}px)`)

  window.addEventListener('resize', schedule)
  window.addEventListener('orientationchange', schedule)
  window.addEventListener('pageshow', schedule)
  window.visualViewport?.addEventListener('resize', schedule)
  mql?.addEventListener?.('change', schedule)

  return () => {
    if (timer !== null) window.clearTimeout(timer)
    window.removeEventListener('resize', schedule)
    window.removeEventListener('orientationchange', schedule)
    window.removeEventListener('pageshow', schedule)
    window.visualViewport?.removeEventListener('resize', schedule)
    mql?.removeEventListener?.('change', schedule)
  }
}
