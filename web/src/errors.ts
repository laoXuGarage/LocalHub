import { APIError } from './api'

export type ErrorExplanation = {
  message: string
  detail: string
  offline: boolean
}

function cleanMessage(value?: string): string {
  return (value || '').trim()
}

// 统一区分浏览器离线、请求超时、服务错误和未知异常。
// 页面只展示可读原因，技术信息放在 detail 中，避免“未知错误”吞掉排查线索。
export function explainError(error: unknown, fallback = '请求失败'): ErrorExplanation {
  if (typeof navigator !== 'undefined' && navigator.onLine === false) {
    return {
      message: '当前处于离线状态',
      detail: '浏览器报告网络已断开。恢复联网后可重试。',
      offline: true,
    }
  }

  if (error instanceof APIError) {
    const status = error.status
    const code = cleanMessage(error.code)
    const server = cleanMessage(error.message)
    let message = server || fallback
    if (status === 401 || status === 403) message = '管理会话已失效，请重新登录'
    else if (status === 409) message = server || '操作冲突，请刷新后重试'
    else if (status === 429) message = server || '操作过于频繁，请稍后重试'
    else if (status === 503) message = server && server !== '请求失败' ? server : '服务暂时不可用'
    return {
      message,
      detail: [`HTTP ${status}`, code].filter(Boolean).join(' · '),
      offline: false,
    }
  }

  if (error instanceof DOMException && error.name === 'AbortError') {
    return { message: '请求超时或已取消', detail: '请求未在预期时间内完成。', offline: false }
  }

  if (error instanceof TypeError) {
    return {
      message: '无法连接 LocalHub 服务',
      detail: '网络请求未到达服务，可能是服务未启动、地址不可达或被代理拦截。',
      offline: false,
    }
  }

  if (error instanceof Error) {
    const text = cleanMessage(error.message)
    if (/timeout|timed out|超时/i.test(text)) {
      return { message: '请求超时', detail: text, offline: false }
    }
    return { message: fallback, detail: text || '没有可用的错误说明', offline: false }
  }

  return { message: fallback, detail: '未识别的异常类型', offline: false }
}
