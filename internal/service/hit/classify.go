package hit

import (
	"net/url"
	"strings"
)

// 봇·자동화 도구의 User-Agent 에 들어 있는 조각 (소문자). 사람이 쓰는 브라우저에는 없는 것만 둔다.
var botMarks = []string{
	"bot", "crawl", "spider", "slurp", "headless", "lighthouse", "phantomjs", "puppeteer", "playwright",
	"curl/", "wget/", "python", "go-http-client", "java/", "okhttp", "axios/", "node-fetch", "undici",
	"facebookexternalhit", "pingdom", "uptime", "monitor", "preview",
}

// isBot 은 User-Agent 가 없거나 봇의 것이면 참이다.
func isBot(ua string) bool {
	if ua == "" {
		return true
	}
	return containsAny(strings.ToLower(ua), botMarks)
}

func containsAny(s string, subs []string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

type uaRule struct {
	name  string
	marks []string
}

// 위에서부터 처음 맞는 것을 쓴다. 많은 브라우저가 Chrome, Safari 를 함께 적으므로 좁은 것이 앞이다.
var browserRules = []uaRule{
	{"Edge", []string{"Edg/", "EdgA/", "EdgiOS/", "Edge/"}},
	{"Opera", []string{"OPR/", "Opera"}},
	{"Samsung Internet", []string{"SamsungBrowser/"}},
	{"Whale", []string{"Whale/"}},
	{"KakaoTalk", []string{"KAKAOTALK"}},
	{"Naver", []string{"NAVER("}},
	{"Firefox", []string{"Firefox/", "FxiOS/"}},
	{"Chrome", []string{"Chrome/", "CriOS/"}},
	{"Safari", []string{"Safari/"}},
}

var osRules = []uaRule{
	{"iOS", []string{"iPhone", "iPad", "iPod"}},
	{"Android", []string{"Android"}},
	{"Windows", []string{"Windows"}},
	{"macOS", []string{"Mac OS X", "Macintosh"}},
	{"ChromeOS", []string{"CrOS"}},
	{"Linux", []string{"Linux"}},
}

// Other 는 규칙에 없는 브라우저·운영체제의 값이다.
const Other = "Other"

func classify(ua string, rules []uaRule) string {
	for _, r := range rules {
		if containsAny(ua, r.marks) {
			return r.name
		}
	}
	return Other
}

// sizeClass 는 화면 너비를 구간으로 바꾼다. 모르면 빈 값이다.
func sizeClass(width int) string {
	switch {
	case width <= 0:
		return ""
	case width < 600:
		return "<600"
	case width < 1024:
		return "600-1023"
	case width < 1920:
		return "1024-1919"
	}
	return "1920+"
}

// language 는 Accept-Language 의 첫 언어에서 주 언어 코드만 뽑는다. (ko-KR → ko)
func language(accept string) string {
	tag, _, _ := strings.Cut(accept, ",")
	tag, _, _ = strings.Cut(tag, ";")
	tag, _, _ = strings.Cut(strings.TrimSpace(tag), "-")
	tag = strings.ToLower(tag)
	if len(tag) < 2 || len(tag) > 3 {
		return ""
	}
	for _, r := range tag {
		if r < 'a' || r > 'z' {
			return ""
		}
	}
	return tag
}

// referrer 는 유입 경로에서 쿼리 문자열, fragment, 사용자 정보를 뺀다.
// 읽을 수 없는 값과 selfHosts(측정 중인 사이트 자신)에서 온 값은 빈 값이다.
func referrer(raw string, selfHosts ...string) string {
	u, err := url.Parse(strings.TrimSpace(strings.ToValidUTF8(raw, "")))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return ""
	}
	for _, h := range selfHosts {
		if h != "" && strings.EqualFold(u.Hostname(), h) {
			return ""
		}
	}
	u.User, u.RawQuery, u.Fragment, u.RawFragment, u.ForceQuery = nil, "", "", "", false
	u.Host = strings.ToLower(u.Host)
	return truncate(strings.TrimRight(u.String(), "/"), MaxPathRunes)
}

// hostOf 는 URL 의 호스트 이름이다. 읽을 수 없으면 빈 값이다.
func hostOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return u.Hostname()
}
