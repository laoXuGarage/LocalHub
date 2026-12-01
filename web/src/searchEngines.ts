/** 首页搜索框集成的网页搜索引擎：纯函数 + localStorage 持久化，方便单测。 */

export type SearchEngineId = 'google' | 'bing' | 'baidu' | 'duckduckgo'

export type SearchEngine = {
  id: SearchEngineId
  name: string
  url: string
}

export const SEARCH_ENGINES: SearchEngine[] = [
  { id: 'google', name: 'Google', url: 'https://www.google.com/search?q=' },
  { id: 'bing', name: 'Bing', url: 'https://www.bing.com/search?q=' },
  { id: 'baidu', name: '百度', url: 'https://www.baidu.com/s?wd=' },
  { id: 'duckduckgo', name: 'DuckDuckGo', url: 'https://duckduckgo.com/?q=' },
]

export const DEFAULT_SEARCH_ENGINE: SearchEngineId = 'google'

const ENGINE_STORAGE_KEY = 'localhub.search-engine'

/** 根据引擎与关键词构造网页搜索 URL；未知引擎回退到默认引擎。 */
export function buildEngineSearchUrl(engine: SearchEngineId, query: string): string {
  const trimmed = query.trim()
  if (!trimmed) return ''
  const found =
    SEARCH_ENGINES.find((item) => item.id === engine) ??
    SEARCH_ENGINES.find((item) => item.id === DEFAULT_SEARCH_ENGINE)
  if (!found) return ''
  return `${found.url}${encodeURIComponent(trimmed)}`
}

/** 读取持久化的搜索引擎选择；非法或缺失时返回默认引擎。 */
export function readSearchEngine(): SearchEngineId {
  try {
    const raw = localStorage.getItem(ENGINE_STORAGE_KEY)
    if (raw && SEARCH_ENGINES.some((item) => item.id === raw)) return raw as SearchEngineId
  } catch {
    /* localStorage 不可用时使用默认引擎 */
  }
  return DEFAULT_SEARCH_ENGINE
}

/** 持久化搜索引擎选择；失败（隐私模式等）时静默忽略。 */
export function persistSearchEngine(engine: SearchEngineId): void {
  try {
    localStorage.setItem(ENGINE_STORAGE_KEY, engine)
  } catch {
    /* 忽略写入失败 */
  }
}

/** 按顺序切换到下一个搜索引擎，用于搜索框内 Tab 键切换。 */
export function nextSearchEngine(engine: SearchEngineId): SearchEngineId {
  const index = SEARCH_ENGINES.findIndex((item) => item.id === engine)
  const next = SEARCH_ENGINES[(index + 1) % SEARCH_ENGINES.length]
  return next?.id ?? DEFAULT_SEARCH_ENGINE
}
