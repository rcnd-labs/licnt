package hit

import (
	"strings"
	"testing"

	"github.com/gtcheols/rcnd-licnt/internal/base/model"
)

func TestNormalizePage(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"/", "/"},
		{"/a", "/a"},
		{"/a/", "/a"},
		{"/a///", "/a"},
		{"a/b", "/a/b"},
		{"/a?x=1&y=2", "/a"},
		{"/a/?x=1", "/a"},
		{"/a#top", "/a"},
		{"/a?x=1#top", "/a"},
		{"/?utm_source=x", "/"},
		{"?only=query", "/"},
		{"  /spaced  ", "/spaced"},
		{"/Mixed/Case", "/Mixed/Case"}, // 대소문자는 구분한다
		{"/한글/경로", "/한글/경로"},
	} {
		got, err := normalize(tc.in, false)
		if err != nil || got != tc.want {
			t.Errorf("normalize(%q) = %q, %v; want %q", tc.in, got, err, tc.want)
		}
	}
}

func TestNormalizeEvent(t *testing.T) {
	got, err := normalize("  signup-click  ", true)
	if err != nil || got != "signup-click" {
		t.Fatalf("이벤트 이름 = %q, %v", got, err)
	}
	// 이벤트 이름은 경로 규칙을 적용하지 않는다.
	if got, _ := normalize("a/b?c", true); got != "a/b?c" {
		t.Fatalf("이벤트 이름이 바뀜: %q", got)
	}
}

func TestNormalizeRejects(t *testing.T) {
	for _, in := range []string{"", "   ", "/a\x00b", "/a\nb", "/a\x7f"} {
		for _, event := range []bool{false, true} {
			if _, err := normalize(in, event); model.CodeOf(err) != model.CodeBadRequest {
				t.Errorf("normalize(%q, %v) 오류 = %v, want BAD_REQUEST", in, event, err)
			}
		}
	}
}

func TestNormalizeTruncates(t *testing.T) {
	got, _ := normalize("/"+strings.Repeat("가", 2000), false)
	if n := len([]rune(got)); n != MaxPathRunes {
		t.Fatalf("경로 길이 = %d, want %d", n, MaxPathRunes)
	}
	ev, _ := normalize(strings.Repeat("e", 500), true)
	if len(ev) != MaxEventRunes {
		t.Fatalf("이벤트 이름 길이 = %d, want %d", len(ev), MaxEventRunes)
	}
	if bad, err := normalize("/a\xffb", false); err != nil || !strings.Contains(bad, "ab") {
		t.Fatalf("잘못된 UTF-8 = %q, %v", bad, err)
	}
}
