package hit

import (
	"strings"
	"unicode/utf8"

	"github.com/gtcheols/rcnd-licnt/internal/base/model"
)

// 글자 수 상한. 넘으면 잘라 저장한다.
const (
	MaxPathRunes  = 1024
	MaxEventRunes = 100
)

func badRequest(msg string) error { return model.NewError(model.CodeBadRequest, msg, nil) }

// normalize 는 수집 요청의 경로(이벤트이면 이름)를 저장하는 값으로 바꾼다.
// 페이지 경로 : 쿼리 문자열과 fragment 를 제거하고, 루트가 아니면 끝의 `/` 를 제거한다. 대소문자는 구분한다.
// 이벤트 이름 : 앞뒤 공백만 제거한다.
func normalize(raw string, event bool) (string, error) {
	if !utf8.ValidString(raw) {
		raw = strings.ToValidUTF8(raw, "")
	}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", badRequest("path is required")
	}
	for _, r := range raw {
		if r < 0x20 || r == 0x7f {
			return "", badRequest("path has control characters")
		}
	}
	if event {
		return truncate(raw, MaxEventRunes), nil
	}
	if i := strings.IndexAny(raw, "#?"); i >= 0 {
		raw = raw[:i]
	}
	if !strings.HasPrefix(raw, "/") {
		raw = "/" + raw
	}
	if raw != "/" {
		raw = strings.TrimRight(raw, "/")
		if raw == "" {
			raw = "/"
		}
	}
	return truncate(raw, MaxPathRunes), nil
}

// NormalizePath 는 조회 조건의 페이지 경로를 수집과 같은 규칙으로 바꾼다.
func NormalizePath(raw string) (string, error) { return normalize(raw, false) }

func truncate(s string, maxRunes int) string {
	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	return string([]rune(s)[:maxRunes])
}
