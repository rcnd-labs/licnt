package hit

import (
	"strings"
	"testing"

	"github.com/gtcheols/rcnd-licnt/internal/base/model"
)

func TestExcluded(t *testing.T) {
	site := func(domain string, restrict, local bool, ips ...string) model.Site {
		return model.Site{Domain: domain, RestrictDomain: restrict, ExcludeLocalhost: local, ExcludedIPs: ips}
	}
	cases := []struct {
		name       string
		site       model.Site
		origin, ip string
		want       bool
	}{
		{"설정 없음", site("blog.example", false, false), "http://localhost:1313", "10.0.0.1", false},
		{"같은 도메인", site("blog.example", true, false), "https://Blog.Example", "", false},
		{"같은 도메인의 Referer", site("blog.example", true, false), "https://blog.example/posts/a", "", false},
		{"다른 도메인", site("blog.example", true, false), "https://copy.example", "", true},
		{"하위 도메인", site("blog.example", true, false), "https://www.blog.example", "", true},
		{"출처 없음", site("blog.example", true, false), "", "", true},
		{"포트까지 비교", site("localhost:1313", true, false), "http://localhost:1313", "", false},
		{"다른 포트", site("localhost:1313", true, false), "http://localhost:8081", "", true},
		{"도메인에 포트가 없으면 포트 무시", site("blog.example", true, false), "https://blog.example:8443", "", false},
		{"IPv6 도메인", site("[::1]", true, false), "http://[::1]:80", "", false},
		{"localhost", site("blog.example", false, true), "http://localhost:1313", "", true},
		{"루프백", site("blog.example", false, true), "http://127.0.0.1:1313", "", true},
		{"IPv6 루프백", site("blog.example", false, true), "http://[::1]:1313", "", true},
		{"localhost 아님", site("blog.example", false, true), "https://localhost.example", "", false},
		{"제외 대역", site("a", false, false, "203.0.113.0/24"), "", "203.0.113.9", true},
		{"대역 밖", site("a", false, false, "203.0.113.0/24"), "", "203.0.114.9", false},
		{"IPv4 매핑 주소", site("a", false, false, "203.0.113.9/32"), "", "::ffff:203.0.113.9", true},
		{"IPv6 대역", site("a", false, false, "2001:db8::/32"), "", "2001:db8::1", true},
	}
	for _, tc := range cases {
		if got := excluded(tc.site, model.HitReq{Origin: tc.origin, IP: model.Private(tc.ip)}); got != tc.want {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestCampaign(t *testing.T) {
	for query, want := range map[string]string{
		"":                                       "",
		"?ref=rss":                               "rss",
		"utm_source=newsletter&ref=x":            "newsletter",
		"?utm_source=n&utm_campaign=summer":      "summer",
		"?utm_campaign=%20&ref=x":                "x",
		"?email=a@b.example&token=1":             "",
		"?ref=a%0Ab":                             "ab",
		"?bad=%zz&ref=ok":                        "ok",
		"?ref=" + strings.Repeat("a", 200):       strings.Repeat("a", MaxEventRunes),
		"?utm_source=%EB%89%B4%EC%8A%A4&other=1": "뉴스",
	} {
		if got := campaign(query); got != want {
			t.Errorf("campaign(%q) = %q, want %q", query, got, want)
		}
	}
}
