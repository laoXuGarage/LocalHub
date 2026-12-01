import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  DEFAULT_SEARCH_ENGINE,
  SEARCH_ENGINES,
  buildEngineSearchUrl,
  nextSearchEngine,
  persistSearchEngine,
  readSearchEngine,
} from './searchEngines'

function memoryStorage(): Storage {
  const store = new Map<string, string>()
  return {
    getItem: (key: string) => store.get(key) ?? null,
    setItem: (key: string, value: string) => { store.set(key, String(value)) },
    removeItem: (key: string) => { store.delete(key) },
    clear: () => { store.clear() },
    key: () => null,
    get length() { return store.size },
  } as unknown as Storage
}

describe('searchEngines', () => {
  beforeEach(() => {
    vi.stubGlobal('localStorage', memoryStorage())
  })

  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it('至少提供 Google / Bing / 百度三个引擎', () => {
    const ids = SEARCH_ENGINES.map((engine) => engine.id)
    expect(ids).toContain('google')
    expect(ids).toContain('bing')
    expect(ids).toContain('baidu')
  })

  it('构造引擎搜索 URL 时编码关键词', () => {
    expect(buildEngineSearchUrl('google', 'nas 工具')).toBe(
      'https://www.google.com/search?q=nas%20%E5%B7%A5%E5%85%B7',
    )
    expect(buildEngineSearchUrl('bing', 'hello')).toBe('https://www.bing.com/search?q=hello')
    expect(buildEngineSearchUrl('baidu', '书签')).toBe('https://www.baidu.com/s?wd=%E4%B9%A6%E7%AD%BE')
  })

  it('空白关键词返回空字符串', () => {
    expect(buildEngineSearchUrl('google', '   ')).toBe('')
  })

  it('未知引擎回退到默认引擎', () => {
    expect(buildEngineSearchUrl('yandex' as never, 'q')).toBe('https://www.google.com/search?q=q')
  })

  it('readSearchEngine 默认返回 Google', () => {
    expect(readSearchEngine()).toBe(DEFAULT_SEARCH_ENGINE)
    expect(DEFAULT_SEARCH_ENGINE).toBe('google')
  })

  it('persistSearchEngine 写入后可读回，非法值回退默认', () => {
    persistSearchEngine('baidu')
    expect(readSearchEngine()).toBe('baidu')
    localStorage.setItem('localhub.search-engine', 'not-an-engine')
    expect(readSearchEngine()).toBe('google')
  })

  it('localStorage 不可用时静默回退默认引擎', () => {
    const failing = {
      getItem: () => {
        throw new Error('denied')
      },
      setItem: () => {
        throw new Error('denied')
      },
    } as unknown as Storage
    vi.stubGlobal('localStorage', failing)
    expect(readSearchEngine()).toBe('google')
    expect(() => persistSearchEngine('bing')).not.toThrow()
  })

  it('nextSearchEngine 循环切换到最后一个后回到 Google', () => {
    expect(nextSearchEngine('google')).toBe('bing')
    expect(nextSearchEngine('duckduckgo')).toBe('google')
  })
})
