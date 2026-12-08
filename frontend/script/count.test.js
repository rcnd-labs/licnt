import { readFileSync } from 'node:fs'
import { JSDOM } from 'jsdom'
import { describe, expect, it } from 'vitest'

const source = readFileSync(new URL('./count.js', import.meta.url), 'utf8')

// load 는 새 문서에서 스크립트를 실행하고, 보낸 본문을 모은다.
function load({ attrs = {}, url = 'https://blog.example/posts/a?x=1', referrer, head = '', before, prerendering } = {}) {
  const dom = new JSDOM(`<!doctype html><head>${head}</head><body></body>`, { url, referrer, runScripts: 'outside-only' })
  const { window } = dom
  const sent = []
  const urls = []
  window.navigator.sendBeacon = (to, body) => {
    urls.push(to)
    sent.push(JSON.parse(body))
    return true
  }
  const script = window.document.createElement('script')
  script.src = 'https://stats.example/count.js'
  for (const [k, v] of Object.entries({ 'data-site-code': 'demo', ...attrs })) {
    if (v !== null) script.setAttribute(k, v)
  }
  Object.defineProperty(window.document, 'currentScript', { value: script, configurable: true })
  if (prerendering) Object.defineProperty(window.document, 'prerendering', { value: true })
  before?.(window)
  window.eval(source)
  return { window, sent, urls, paths: () => sent.map((b) => b.path) }
}

describe('count.js', () => {
  it('페이지를 열면 한 번 보내고 유입 경로를 담는다', () => {
    const { sent, urls, window } = load({ referrer: 'https://search.example/' })
    expect(urls).toEqual(['https://stats.example/count'])
    expect(sent).toEqual([
      { site_code: 'demo', path: '/posts/a', event: false, referrer: 'https://search.example/', screen_width: 0 },
    ])
    window.licnt.count()
    expect(sent[1].referrer).toBe('')
  })

  it('사이트 코드가 없으면 아무것도 하지 않는다', () => {
    const { sent, window } = load({ attrs: { 'data-site-code': null } })
    expect(sent).toEqual([])
    expect(window.licnt).toBeUndefined()
  })

  it('같은 사이트의 canonical 만 쓴다', () => {
    expect(load({ head: '<link rel="canonical" href="https://blog.example/canon">' }).paths()).toEqual(['/canon'])
    expect(load({ head: '<link rel="canonical" href="https://other.example/canon">' }).paths()).toEqual(['/posts/a'])
  })

  it('data-auto=false 이면 직접 부를 때만 보낸다. 이벤트는 유입 경로를 쓰지 않는다', () => {
    const { sent, window } = load({ attrs: { 'data-auto': 'false' }, referrer: 'https://search.example/' })
    expect(sent).toEqual([])
    window.licnt.count({ path: 'download', event: true })
    window.licnt.count({ path: '/manual' })
    expect(sent.map((b) => [b.path, b.event, b.referrer])).toEqual([
      ['download', true, ''],
      ['/manual', false, 'https://search.example/'],
    ])
  })

  it('내려받기 전에 쌓인 호출을 순서대로 보낸다', () => {
    const { paths } = load({ before: (w) => (w.licnt = { q: [{ path: '/q1' }, { path: '/q2' }] }) })
    expect(paths()).toEqual(['/posts/a', '/q1', '/q2'])
  })

  it('자동 감지는 기본으로 꺼져 있다', () => {
    const { paths, window } = load()
    window.history.pushState({}, '', '/next')
    expect(paths()).toEqual(['/posts/a'])
  })

  it('data-spa=history 는 경로가 바뀔 때만 보낸다', () => {
    const { paths, window } = load({
      attrs: { 'data-spa': 'history' },
      head: '<link rel="canonical" href="https://blog.example/canon">',
    })
    window.history.replaceState({}, '', '/posts/a?tab=2')
    window.history.pushState({}, '', '/next')
    window.history.pushState({}, '', '/next#section')
    window.history.replaceState({}, '', '/posts/a')
    window.dispatchEvent(new window.PopStateEvent('popstate'))
    expect(paths()).toEqual(['/canon', '/next', '/posts/a'])
  })

  it('data-hash=true 는 해시의 경로를 쓰고 해시 변경을 감지한다', async () => {
    const { paths, window } = load({ url: 'https://blog.example/app#/home', attrs: { 'data-hash': 'true', 'data-spa': 'history' } })
    window.location.hash = '#/about'
    await new Promise((r) => window.setTimeout(r, 20))
    expect(paths()).toEqual(['/home', '/about'])
  })

  it('미리 렌더링 중에는 보일 때 보낸다', () => {
    const { sent, window } = load({ prerendering: true })
    expect(sent).toEqual([])
    window.document.dispatchEvent(new window.Event('prerenderingchange'))
    expect(sent.length).toBe(1)
  })

  it('sendBeacon 이 거절하면 fetch 로 보내고, 실패해도 예외가 없다', () => {
    const calls = []
    const { window } = load({
      attrs: { 'data-auto': 'false' },
      before: (w) => {
        w.navigator.sendBeacon = () => false
        w.fetch = (url, init) => {
          calls.push([url, init.method, init.keepalive])
          return Promise.reject(new Error('offline'))
        }
      },
    })
    window.navigator.sendBeacon = () => false
    expect(() => window.licnt.count()).not.toThrow()
    expect(calls).toEqual([['https://stats.example/count', 'POST', true]])
  })
})

describe('count.js 이벤트, 캠페인, 제외', () => {
  it('data-licnt-event 를 누르면 이벤트를 보낸다. 전파를 막아도 받는다', () => {
    const { sent, window } = load()
    window.document.body.innerHTML = '<a data-licnt-event="download-pdf"><span>내려받기</span></a><button>x</button>'
    const span = window.document.querySelector('span')
    span.addEventListener('click', (e) => e.stopPropagation())
    span.click()
    window.document.querySelector('button').click()
    expect(sent.slice(1).map((b) => [b.path, b.event, b.referrer])).toEqual([['download-pdf', true, '']])
  })

  it('캠페인 파라미터만 첫 페이지뷰에 담는다', () => {
    const { sent, window } = load({ url: 'https://blog.example/a?email=x@y.example&utm_source=news&ref=r' })
    window.licnt.count({ path: '/b' })
    expect(sent[0].query).toBe('utm_source=news&ref=r')
    expect(sent[1].query).toBeUndefined()
    expect(JSON.stringify(sent)).not.toContain('email')
  })

  it('#licnt-ignore 로 열 때마다 제외를 켜고 끈다', () => {
    const notices = []
    let store
    const open = (url) =>
      load({
        url,
        before: (w) => {
          w.alert = (m) => notices.push(m)
          for (const [k, v] of Object.entries(store ?? {})) w.localStorage.setItem(k, v)
        },
      })
    const keep = (w) => (store = { ...w.localStorage })

    const on = open('https://blog.example/#licnt-ignore')
    expect(on.sent).toEqual([])
    keep(on.window)
    const next = open('https://blog.example/posts/a')
    expect(next.sent).toEqual([])
    next.window.licnt.count({ path: 'e', event: true })
    expect(next.sent).toEqual([])
    const off = open('https://blog.example/#licnt-ignore')
    expect(off.sent).toHaveLength(1)
    expect(off.window.localStorage.getItem('licnt_ignore')).toBeNull()
    expect(notices).toHaveLength(2)
  })

  it('저장소를 쓸 수 없어도 보낸다', () => {
    const { sent } = load({
      before: (w) =>
        Object.defineProperty(w, 'localStorage', {
          get() {
            throw new Error('denied')
          },
        }),
    })
    expect(sent).toHaveLength(1)
  })
})
