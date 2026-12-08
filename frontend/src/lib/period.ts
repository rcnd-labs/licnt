// 주소의 쿼리 ↔ 조회 조건. 날짜는 사이트 시간대의 YYYY-MM-DD 이다.
export const PERIODS = [
  { key: 'today', label: '오늘' },
  { key: 'yesterday', label: '어제' },
  { key: '7d', label: '7일' },
  { key: '30d', label: '30일' },
  { key: '1y', label: '1년' },
  { key: 'custom', label: '직접 지정' },
] as const

export type PeriodKey = (typeof PERIODS)[number]['key']
export interface Selection { period: PeriodKey; from: string; to: string; path: string }

const isDate = (s: string) => /^\d{4}-\d{2}-\d{2}$/.test(s) && !Number.isNaN(Date.parse(`${s}T00:00:00Z`))

/** timezone 의 오늘 날짜. */
export function todayIn(timezone: string, now = new Date()): string {
  return new Intl.DateTimeFormat('en-CA', { timeZone: timezone, year: 'numeric', month: '2-digit', day: '2-digit' }).format(now)
}

export function addDays(date: string, n: number): string {
  const d = new Date(`${date}T00:00:00Z`)
  d.setUTCDate(d.getUTCDate() + n)
  return d.toISOString().slice(0, 10)
}

const one = (v: unknown) => (typeof v === 'string' ? v : '')

/** 쿼리를 읽는다. 알 수 없는 값은 기본값(7일)이다. */
export function fromQuery(query: Record<string, unknown>, today: string): Selection {
  const path = one(query.path)
  const from = one(query.from)
  const to = one(query.to)
  if (isDate(from) && isDate(to) && from <= to) return { period: 'custom', from, to, path }
  const days: Record<string, [number, number]> = { today: [0, 0], yesterday: [-1, -1], '7d': [-6, 0], '30d': [-29, 0], '1y': [-364, 0] }
  const period = (Object.hasOwn(days, one(query.period)) ? one(query.period) : '7d') as PeriodKey
  const [a, b] = days[period]
  return { period, from: addDays(today, a), to: addDays(today, b), path }
}

/** 선택을 주소의 쿼리로 바꾼다. 기본값은 담지 않는다. */
export function toQuery(s: Selection): Record<string, string> {
  const q: Record<string, string> = {}
  if (s.period === 'custom') Object.assign(q, { from: s.from, to: s.to })
  else if (s.period !== '7d') q.period = s.period
  if (s.path) q.path = s.path
  return q
}
