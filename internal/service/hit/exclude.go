package hit

import (
	"net/netip"
	"net/url"
	"strings"

	"github.com/gtcheols/rcnd-licnt/internal/base/model"
)

// excluded 는 사이트의 수집 제외 설정에 걸리는 히트이면 참이다.
func excluded(site model.Site, in model.HitReq) bool {
	if !site.RestrictDomain && !site.ExcludeLocalhost && len(site.ExcludedIPs) == 0 {
		return false
	}
	origin, err := url.Parse(in.Origin)
	if err != nil {
		origin = &url.URL{}
	}
	if site.RestrictDomain {
		// 도메인에 포트를 적었으면 포트까지 같아야 한다. 출처를 알 수 없는 히트는 제외한다.
		host := origin.Hostname()
		if site.Domain != hostOnly(site.Domain) {
			host = origin.Host
		} else {
			host = strings.Trim(host, "[]")
		}
		if !strings.EqualFold(host, strings.Trim(site.Domain, "[]")) {
			return true
		}
	}
	if site.ExcludeLocalhost && isLocalHost(origin.Hostname()) {
		return true
	}
	if ip, err := netip.ParseAddr(string(in.IP)); err == nil {
		ip = ip.Unmap().WithZone("")
		for _, raw := range site.ExcludedIPs {
			if p, err := netip.ParsePrefix(raw); err == nil && p.Contains(ip) {
				return true
			}
		}
	}
	return false
}

// hostOnly 는 도메인에서 포트를 뺀다.
func hostOnly(domain string) string {
	u := url.URL{Host: domain}
	if u.Port() == "" {
		return domain
	}
	return strings.TrimSuffix(domain, ":"+u.Port())
}

func isLocalHost(host string) bool {
	host = strings.ToLower(host)
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.IsLoopback()
}

// campaignParams 는 캠페인 값을 읽는 쿼리 파라미터이다. 앞의 것이 우선한다.
var campaignParams = []string{"utm_campaign", "utm_source", "ref"}

// campaign 은 페이지 URL 의 쿼리 문자열에서 캠페인 값을 뽑는다. 다른 값은 쓰지 않고 버린다.
func campaign(query string) string {
	// 잘못 쓴 항목이 있어도 읽을 수 있는 값은 쓴다.
	values, _ := url.ParseQuery(strings.TrimPrefix(query, "?"))
	for _, name := range campaignParams {
		v := strings.TrimSpace(strings.Map(func(r rune) rune {
			if r < 0x20 || r == 0x7f {
				return -1
			}
			return r
		}, strings.ToValidUTF8(values.Get(name), "")))
		if v != "" {
			return truncate(v, MaxEventRunes)
		}
	}
	return ""
}
