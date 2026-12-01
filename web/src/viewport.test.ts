import { describe, expect, it } from 'vitest'
import { MOBILE_MAX_WIDTH, deviceForWidth } from './viewport'

describe('deviceForWidth', () => {
  it('窄视口使用手机布局', () => {
    expect(deviceForWidth(390)).toBe('mobile')
    expect(deviceForWidth(MOBILE_MAX_WIDTH)).toBe('mobile')
  })

  it('宽视口使用桌面布局', () => {
    expect(deviceForWidth(MOBILE_MAX_WIDTH + 1)).toBe('desktop')
    expect(deviceForWidth(1440)).toBe('desktop')
  })

  it('捏合放大后有效宽度变窄会切到手机布局', () => {
    // iPhone 390px 宽度放大到 2 倍时，视觉视口约 195px
    expect(deviceForWidth(195)).toBe('mobile')
  })

  it('缩小到超过断点会切回桌面布局', () => {
    expect(deviceForWidth(1200)).toBe('desktop')
  })
})
