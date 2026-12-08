package hit

import "testing"

func TestClassify(t *testing.T) {
	for _, tc := range []struct{ ua, browser, os string }{
		{"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0 Safari/537.36 Edg/140.0", "Edge", "Windows"},
		{"Mozilla/5.0 (iPhone; CPU iPhone OS 19_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/19.0 Mobile/15E148 Safari/604.1", "Safari", "iOS"},
		{"Mozilla/5.0 (Linux; Android 15) AppleWebKit/537.36 (KHTML, like Gecko) SamsungBrowser/27.0 Chrome/125.0 Mobile Safari/537.36", "Samsung Internet", "Android"},
		{"Mozilla/5.0 (Macintosh; Intel Mac OS X 10.15; rv:140.0) Gecko/20100101 Firefox/140.0", "Firefox", "macOS"},
		{"Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0 Safari/537.36", "Chrome", "Linux"},
		{"something else", Other, Other},
	} {
		if b, o := classify(tc.ua, browserRules), classify(tc.ua, osRules); b != tc.browser || o != tc.os {
			t.Errorf("%s = %s/%s, want %s/%s", tc.ua, b, o, tc.browser, tc.os)
		}
		if tc.browser != Other && isBot(tc.ua) {
			t.Errorf("브라우저를 봇으로 봄: %s", tc.ua)
		}
	}
	for _, ua := range []string{"", "curl/8.7.1", "Go-http-client/2.0", "Mozilla/5.0 HeadlessChrome/140.0", "Twitterbot/1.0"} {
		if !isBot(ua) {
			t.Errorf("봇이 아니라고 봄: %q", ua)
		}
	}
}

func TestReferrer(t *testing.T) {
	for in, want := range map[string]string{
		"":                                    "",
		"not a url":                           "",
		"https://a.example/":                  "https://a.example",
		"https://u:p@a.example/x?token=1#top": "https://a.example/x",
		"https://blog.example/other":          "", // 자기 사이트
		"android-app://com.example.app":       "android-app://com.example.app",
	} {
		if got := referrer(in, "", "blog.example"); got != want {
			t.Errorf("referrer(%q) = %q, want %q", in, got, want)
		}
	}
}
