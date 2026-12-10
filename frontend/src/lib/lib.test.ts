import { ago, megabytes } from './format'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { ApiError, errorText, request, setUnauthorizedHandler } from '../api/client'
import { externalLink, middle, safeRedirect, ticks, timeLabel, valueLabel } from './format'
import { fromQuery, todayIn, toQuery } from './period'

describe('period', () => {
  const today = '2026-03-01'
  it('기본은 7일이고 쿼리에 담지 않는다', () => {
    const s = fromQuery({}, today)
    expect(s).toEqual({ period: '7d', from: '2026-02-23', to: today, path: '' })
    expect(toQuery(s)).toEqual({})
  })
  it('선택과 경로를 쿼리로 되돌린다', () => {
    for (const q of [{ period: 'yesterday' }, { period: '1y', path: '/a' }, { from: '2026-01-01', to: '2026-01-31' }]) {
      expect(toQuery(fromQuery(q, today))).toEqual(q)
    }
  })
  it('잘못된 값은 기본값이다', () => {
    for (const q of [{ period: 'x' }, { period: 'toString' }, { from: '2026-02-02', to: '2026-02-01' }, { from: 'a', to: 'b' }]) {
      expect(fromQuery(q, today).period).toBe('7d')
    }
  })
  it('오늘은 사이트 시간대의 날짜이다', () => {
    const now = new Date('2026-12-07T20:00:00Z')
    expect(todayIn('Asia/Seoul', now)).toBe('2026-12-08')
    expect(todayIn('UTC', now)).toBe('2026-12-07')
  })
})

describe('format', () => {
  it('긴 값의 가운데를 줄인다', () => {
    expect(middle('abcdefghij', 5)).toBe('ab…ij')
    expect(middle('abc', 5)).toBe('abc')
  })
  it('시각을 바꾸지 않고 자른다', () => {
    expect(timeLabel('2026-12-08T09:00:00+09:00', 'hour')).toEqual({ axis: '09', full: '12.08 09:00' })
    expect(timeLabel('2026-12-08', 'day')).toEqual({ axis: '12.08', full: '2026-12-08' })
  })
  it('항목 값', () => {
    expect(valueLabel('referrer', '')).toBe('(직접 방문)')
    expect(valueLabel('referrer', '(other)')).toBe('(기타)')
    expect(valueLabel('referrer', 'https://google.com/a')).toBe('google.com/a')
    expect(valueLabel('size', '<600')).toBe('600 미만')
    expect(valueLabel('os', 'Other')).toBe('기타')
  })
  it('http, https 만 링크로 연다', () => {
    expect(externalLink('https://a.example')).toBe('https://a.example')
    expect(externalLink('javascript:alert(1)')).toBeUndefined()
    expect(externalLink('android-app://com.example')).toBeUndefined()
  })
  it('다른 서비스로 돌려보내지 않는다', () => {
    expect(safeRedirect('/sites/a?period=today')).toBe('/sites/a?period=today')
    for (const v of ['//evil.example', '/\\evil.example', 'https://evil.example', '/login', undefined]) expect(safeRedirect(v)).toBe('/')
  })
  it('눈금은 최댓값을 덮는다', () => {
    expect(ticks(0)).toEqual([0, 1])
    expect(ticks(4)).toEqual([0, 1, 2, 3, 4])
    expect(ticks(203)).toEqual([0, 50, 100, 150, 200, 250])
  })
})

describe('api', () => {
  afterEach(() => vi.unstubAllGlobals())
  const respond = (status: number, body: unknown) =>
    vi.stubGlobal('fetch', async () => new Response(JSON.stringify(body), { status }))

  it('401 은 로그인으로 보내되 로그인 요청은 제외한다', async () => {
    const handler = vi.fn()
    setUnauthorizedHandler(handler)
    respond(401, { code: 'UNAUTHORIZED' })
    await expect(request('POST', '/v1/auth/login', {})).rejects.toMatchObject({ code: 'UNAUTHORIZED' })
    expect(handler).not.toHaveBeenCalled()
    await expect(request('GET', '/v1/admin/sites')).rejects.toBeInstanceOf(ApiError)
    expect(handler).toHaveBeenCalledOnce()
  })
  it('모르는 오류는 요청 ID 를 보인다', async () => {
    respond(500, { code: 'INTERNAL_ERROR', request_id: 'r1' })
    const err = await request('GET', '/x').catch((e) => e)
    expect(errorText(err)).toContain('r1')
  })
})

describe('시스템 상태 표시', () => {
  it('크기와 지난 시간', () => {
    expect(megabytes(1.5 * (1 << 20))).toBe('1.5 MB')
    expect(megabytes(158 * (1 << 20))).toBe('158 MB')
    const now = new Date('2026-12-08T12:00:00Z')
    expect(ago(new Date('2026-12-08T11:59:20Z'), now)).toBe('40초 전')
    expect(ago(new Date('2026-12-08T11:39:00Z'), now)).toBe('21분 전')
    expect(ago(new Date('2026-12-06T11:00:00Z'), now)).toBe('2일 전')
  })
})
