import { describe, expect, it } from 'vitest'
import { APIError } from './api'
import { explainError } from './errors'

describe('explainError', () => {
  it('maps auth failures to a login hint', () => {
    const result = explainError(new APIError(401, 'unauthorized', 'invalid token'))
    expect(result.message).toBe('管理会话已失效，请重新登录')
    expect(result.detail).toBe('HTTP 401 · unauthorized')
    expect(result.offline).toBe(false)
  })

  it('keeps backend message for 503 so backup failures stay readable', () => {
    const result = explainError(new APIError(503, 'backup_failed', '备份目录不可写'))
    expect(result.message).toBe('备份目录不可写')
    expect(result.detail).toContain('HTTP 503')
  })

  it('falls back for 503 without a useful message', () => {
    expect(explainError(new APIError(503, '', '')).message).toBe('服务暂时不可用')
  })

  it('reports timeout and aborted requests distinctly', () => {
    expect(explainError(new DOMException('aborted', 'AbortError')).message).toBe('请求超时或已取消')
    expect(explainError(new Error('request timeout')).message).toBe('请求超时')
  })

  it('distinguishes unreachable service from unknown error', () => {
    const unreachable = explainError(new TypeError('Failed to fetch'))
    expect(unreachable.message).toBe('无法连接 LocalHub 服务')
    expect(unreachable.detail).toContain('服务未启动')
    const unknown = explainError(new Error('weird payload'), '保存失败')
    expect(unknown.message).toBe('保存失败')
    expect(unknown.detail).toBe('weird payload')
  })

  it('never throws on non-error values', () => {
    const result = explainError('boom', '操作失败')
    expect(result.message).toBe('操作失败')
    expect(result.detail).toBe('未识别的异常类型')
  })
})
