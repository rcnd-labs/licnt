// licnt 추적 스크립트. 쿠키와 localStorage 를 쓰지 않으며, 페이지에 예외를 던지지 않는다.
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
      if (!event) {
        if (referrer === undefined && first) referrer = d.referrer
        first = false
        seen = locationPath()
      }
      var body = JSON.stringify({
        site_code: code,
        path: path,
        event: event,
        referrer: referrer || '',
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
