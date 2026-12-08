// licnt 추적 스크립트. 쿠키를 쓰지 않고 방문자를 식별하지 않으며, 페이지에 예외를 던지지 않는다.
// localStorage 는 방문자가 직접 켠 "이 브라우저 제외" 표시에만 쓴다.
// 사용 방법은 설계 문서(02_ux_design 7장)를 따른다. 설정 속성과 함수 이름은 하위 호환을 지킨다.
;(function () {
  var w = window
  var d = document
  var script = d.currentScript
  var code = script && script.getAttribute('data-site-code')
  if (!code) return

  var endpoint = new URL('count', script.src).href
  var auto = script.getAttribute('data-auto') !== 'false'
  var spa = script.getAttribute('data-spa') === 'history'
  var hash = script.getAttribute('data-hash') === 'true'
  var first = true // 유입 경로는 문서를 연 뒤 첫 페이지뷰에만 담는다
  var seen // 마지막으로 보낸 화면의 경로 (자동 감지의 중복 방지)

  // 해시 라우팅이면 #/경로, #!/경로 를 쓴다. 그 밖의 해시(#section)는 경로가 아니다.
  function locationPath() {
    var m = hash && /^#!?(\/.*)$/.exec(w.location.hash)
    return m ? m[1] : w.location.pathname
  }

  // 같은 사이트의 canonical 링크가 있으면 그 경로를 쓴다.
  function pagePath() {
    var link = !hash && d.querySelector('link[rel="canonical"][href]')
    if (link) {
      var url = new URL(link.href, w.location.href)
      if (url.host === w.location.host) return url.pathname
    }
    return locationPath()
  }

  var IGNORE = 'licnt_ignore'

  function ignored() {
    try {
      return w.localStorage.getItem(IGNORE) === '1'
    } catch (e) {
      return false
    }
  }

  // 주소 끝에 #licnt-ignore 를 붙여 열면 이 브라우저의 제외를 켜거나 끈다.
  function toggleIgnore() {
    if (w.location.hash !== '#licnt-ignore') return
    try {
      var on = !ignored()
      if (on) w.localStorage.setItem(IGNORE, '1')
      else w.localStorage.removeItem(IGNORE)
      w.alert(on ? 'licnt: 이 브라우저의 방문을 세지 않습니다.' : 'licnt: 이 브라우저의 방문을 다시 셉니다.')
    } catch (e) {
      // 저장소를 쓸 수 없는 브라우저
    }
  }

  // 캠페인 파라미터만 담는다. 그 밖의 쿼리 값(개인 값이 섞일 수 있다)은 보내지 않는다.
  function campaignQuery() {
    var all = new URLSearchParams(w.location.search)
    var picked = new URLSearchParams()
    ;['utm_campaign', 'utm_source', 'ref'].forEach(function (name) {
      if (all.get(name)) picked.set(name, all.get(name))
    })
    return picked.toString()
  }

  function send(body) {
    if (!(w.navigator.sendBeacon && w.navigator.sendBeacon(endpoint, body))) {
      w.fetch(endpoint, { method: 'POST', body: body, keepalive: true, mode: 'no-cors' }).catch(function () {})
    }
  }

  function count(o) {
    try {
      o = o || {}
      var event = !!o.event
      var path = o.path || pagePath()
      var referrer = o.referrer
      var query = ''
      if (!event) {
        if (referrer === undefined && first) referrer = d.referrer
        if (first) query = campaignQuery()
        first = false
        seen = locationPath()
      }
      if (ignored()) return
      var body = JSON.stringify({
        site_code: code,
        path: path,
        event: event,
        referrer: referrer || '',
        query: query || undefined,
        screen_width: w.screen.width,
      })
      // 미리 렌더링 중이면 화면에 보일 때 보낸다.
      if (d.prerendering) {
        d.addEventListener('prerenderingchange', function () { send(body) }, { once: true })
      } else {
        send(body)
      }
    } catch (e) {
      // 통계 때문에 페이지가 깨지면 안 된다.
    }
  }

  // 화면이 바뀌었고 경로가 다를 때만 보낸다. canonical 은 이전 화면의 값일 수 있어 쓰지 않는다.
  function changed() {
    var path = locationPath()
    if (path !== seen) count({ path: path })
  }

  // 클릭 이벤트. 페이지의 스크립트가 전파를 막아도 받도록 캡처 단계에서 듣는다.
  d.addEventListener('click', function (e) {
    var el = e.target && e.target.closest && e.target.closest('[data-licnt-event]')
    var name = el && el.getAttribute('data-licnt-event')
    if (name) count({ path: name, event: true })
  }, true)

  toggleIgnore()
  w.addEventListener('hashchange', toggleIgnore)

  var queued = (w.licnt && w.licnt.q) || []
  w.licnt = { count: count }

  seen = locationPath()
  if (auto) count()
  for (var i = 0; i < queued.length; i++) count(queued[i])

  if (spa) {
    ;['pushState', 'replaceState'].forEach(function (name) {
      var original = w.history[name]
      w.history[name] = function () {
        var result = original.apply(this, arguments)
        changed()
        return result
      }
    })
    w.addEventListener('popstate', changed)
    if (hash) w.addEventListener('hashchange', changed)
  }
})()
