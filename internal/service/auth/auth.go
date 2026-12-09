// Package auth 는 관리자 비밀번호와 세션 값을 다룬다. 쿠키를 설정하는 일은 server 가 한다.
//
// 세션은 서명한 값이며 서버에 저장하지 않는다. 인스턴스가 다시 떠도 유지되고 확인에 DB 가 필요 없다.
// 대신 로그아웃은 브라우저의 값을 지우는 것이며, 값을 따로 복사해 둔 사람은 만료까지 쓸 수 있다.
// 비밀번호나 서명 키를 바꾸면 모든 세션이 무효가 된다.
package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/rcnd-labs/rcnd-common/clocks"
	"golang.org/x/crypto/bcrypt"

	"github.com/gtcheols/rcnd-licnt/internal/base/model"
)

// 비밀번호와 키의 길이 제한. bcrypt 는 72바이트까지만 쓴다.
const (
	MinPasswordBytes = 8
	MaxPasswordBytes = 72
	MinKeyBytes      = 32
)

// DefaultSessionTTL 은 세션 유효 시간이다.
const DefaultSessionTTL = 720 * time.Hour

// Options 는 Service 의 설정이다. PasswordHash 와 SessionKey 가 모두 비어 있으면 로그인할 수 없다.
type Options struct {
	PasswordHash model.Private // bcrypt 해시
	SessionKey   model.Private // 세션 서명 키
	SessionTTL   time.Duration
	Clock        clocks.Clock
}

// Service 는 관리자 인증이다.
type Service struct {
	hash  []byte
	key   []byte
	ttl   time.Duration
	clock clocks.Clock
}

// New 는 설정 값을 검사해 Service 를 만든다.
func New(o Options) (*Service, error) {
	if o.SessionTTL <= 0 {
		o.SessionTTL = DefaultSessionTTL
	}
	if o.Clock == nil {
		o.Clock = clocks.SystemClock()
	}
	s := &Service{ttl: o.SessionTTL, clock: o.Clock}
	hash, key := string(o.PasswordHash), string(o.SessionKey)
	if hash == "" && key == "" {
		return s, nil
	}
	if hash == "" || key == "" {
		return nil, errors.New("auth: password hash and session key must be set together")
	}
	if _, err := bcrypt.Cost([]byte(hash)); err != nil {
		return nil, errors.New("auth: password hash is not a bcrypt hash (make one with licnt-tool hash-password)")
	}
	if len(key) < MinKeyBytes {
		return nil, fmt.Errorf("auth: session key must be at least %d bytes", MinKeyBytes)
	}
	s.hash, s.key = []byte(hash), []byte(key)
	return s, nil
}

// Enabled 는 로그인할 수 있게 설정되어 있으면 참이다.
func (s *Service) Enabled() bool { return len(s.hash) > 0 }

// TTL 은 세션 유효 시간이다.
func (s *Service) TTL() time.Duration { return s.ttl }

// HashPassword 는 설정에 넣을 비밀번호 해시를 만든다.
func HashPassword(password []byte) (string, error) {
	if len(password) < MinPasswordBytes || len(password) > MaxPasswordBytes {
		return "", fmt.Errorf("auth: password must be %d..%d bytes", MinPasswordBytes, MaxPasswordBytes)
	}
	h, err := bcrypt.GenerateFromPassword(password, bcrypt.DefaultCost)
	return string(h), err
}

func unauthorized(msg string) error { return model.NewError(model.CodeUnauthorized, msg, nil) }

// Login 은 비밀번호가 맞으면 세션 값을 만든다.
func (s *Service) Login(password string) (string, error) {
	if !s.Enabled() || bcrypt.CompareHashAndPassword(s.hash, []byte(password)) != nil {
		return "", unauthorized("login failed")
	}
	return s.sign(strconv.FormatInt(s.clock.Now().Add(s.ttl).Unix(), 10)), nil
}

// sign 은 만료 시각에 서명을 붙인다. 비밀번호 해시를 서명에 넣어 비밀번호를 바꾸면 무효가 되게 한다.
func (s *Service) sign(expiry string) string {
	mac := hmac.New(sha256.New, s.key)
	mac.Write([]byte("licnt-session-v1\x00" + expiry + "\x00"))
	mac.Write(s.hash)
	return expiry + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// Verify 는 세션 값이 이 서비스가 만든 것이고 만료되지 않았는지 확인한다.
func (s *Service) Verify(session string) error {
	expiry, _, ok := strings.Cut(session, ".")
	if !s.Enabled() || !ok || !hmac.Equal([]byte(s.sign(expiry)), []byte(session)) {
		return unauthorized("login required")
	}
	unix, err := strconv.ParseInt(expiry, 10, 64)
	if err != nil || !s.clock.Now().Before(time.Unix(unix, 0)) {
		return unauthorized("session expired")
	}
	return nil
}
