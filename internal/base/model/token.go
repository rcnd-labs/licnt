package model

import (
	"crypto/sha256"
	"time"
)

// TokenPrefix 는 API 토큰 원문의 앞부분이다. 유출된 값이 무엇인지 알아보게 한다.
const TokenPrefix = "licnt_"

// Token 은 통계 조회용 API 토큰이다. 원문은 저장하지 않는다.
type Token struct {
	TokenID   string
	SiteID    string
	Name      string
	Hash      []byte
	CreatedAt time.Time
	RevokedAt time.Time // 0 값이면 사용 중
}

// HashToken 은 저장하고 찾는 데 쓰는 해시이다. 원문이 256비트 난수라 느린 해시는 필요 없다.
func HashToken(raw string) []byte {
	sum := sha256.Sum256([]byte(raw))
	return sum[:]
}
