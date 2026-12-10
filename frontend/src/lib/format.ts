export const num = (n: number) => n.toLocaleString('en-US')

/** 긴 경로는 가운데를 줄인다. */
export function middle(s: string, max = 48): string {
  const chars = Array.from(s)
  if (chars.length <= max) return s
  const head = Math.ceil((max - 1) / 2)
  return `${chars.slice(0, head).join('')}…${chars.slice(chars.length - (max - 1 - head)).join('')}`
}

/** 추이의 시각. 서버가 사이트 시간대로 준 글자를 그대로 잘라 쓴다. (브라우저 시간대로 바꾸지 않는다) */
export function timeLabel(time: string, unit: 'hour' | 'day'): { axis: string; full: string } {
  const [date, rest = ''] = time.split('T')
  const md = date.slice(5).replace('-', '.')
  if (unit === 'day') return { axis: md, full: date }
  return { axis: rest.slice(0, 2), full: `${md} ${rest.slice(0, 5)}` }
}

export const DIMENSIONS = [
  { kind: 'referrer', title: '유입 경로' },
  { kind: 'campaign', title: '캠페인' },
  { kind: 'browser', title: '브라우저' },
  { kind: 'os', title: '운영체제' },
  { kind: 'size', title: '화면 크기' },
  { kind: 'language', title: '언어' },
] as const

const SIZES: Record<string, string> = {
  '<600': '600 미만', '600-1023': '600 ~ 1023', '1024-1919': '1024 ~ 1919', '1920+': '1920 이상',
}

/** 항목 값의 표시 글자. */
export function valueLabel(kind: string, value: string): string {
  if (value === '(other)') return '(기타)'
  if (!value) return kind === 'referrer' ? '(직접 방문)' : '(알 수 없음)'
  if (value === 'Other') return '기타'
  if (kind === 'size') return SIZES[value] ?? value
  if (kind === 'referrer') return value.replace(/^https?:\/\//, '')
  return value
}

/** 열어도 되는 유입 경로이면 그 주소. http, https 만 허용한다. */
export function externalLink(value: string): string | undefined {
  return /^https?:\/\//i.test(value) ? value : undefined
}

/** 로그인한 뒤 돌아갈 주소. 같은 서비스의 경로만 받는다. */
export function safeRedirect(v: unknown): string {
  return typeof v === 'string' && v.startsWith('/') && !v.startsWith('//') && !v.startsWith('/\\') && !v.startsWith('/login') ? v : '/'
}

/** 그래프 세로축의 눈금 값(0 포함). */
export function ticks(max: number, count = 5): number[] {
  const raw = Math.max(max, 1) / count
  const mag = 10 ** Math.floor(Math.log10(raw))
  const step = Math.max(1, [1, 2, 5, 10].find((m) => m * mag >= raw)! * mag)
  const out = [0]
  while (out[out.length - 1] < max || out.length < 2) out.push(out[out.length - 1] + step)
  return out
}

/** 바이트를 MB 로 보인다. 10MB 보다 작으면 소수 한 자리이다. */
export function megabytes(bytes: number): string {
  const mb = bytes / (1 << 20)
  return `${mb < 10 ? mb.toFixed(1) : Math.round(mb).toLocaleString('ko-KR')} MB`
}

/** 지난 시간을 보인다. */
export function ago(from: Date, now: Date): string {
  const s = Math.max(0, Math.floor((now.getTime() - from.getTime()) / 1000))
  if (s < 60) return `${s}초 전`
  if (s < 3600) return `${Math.floor(s / 60)}분 전`
  if (s < 86400) return `${Math.floor(s / 3600)}시간 전`
  return `${Math.floor(s / 86400)}일 전`
}
