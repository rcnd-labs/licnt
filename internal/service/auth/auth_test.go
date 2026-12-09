package auth

import (
	"strings"
	"testing"
	"time"

	"github.com/rcnd-labs/rcnd-common/clocks"

	"github.com/gtcheols/rcnd-licnt/internal/base/model"
)

func TestSession(t *testing.T) {
	hash, err := HashPassword([]byte("password-1"))
	if err != nil {
		t.Fatal(err)
	}
	other, _ := HashPassword([]byte("password-2"))
	clock := clocks.NewFakeClock(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))
	key := model.Private(strings.Repeat("k", 32))
	make := func(h string, k model.Private) *Service {
		s, err := New(Options{PasswordHash: model.Private(h), SessionKey: k, SessionTTL: time.Hour, Clock: clock})
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	s := make(hash, key)
	if _, err := s.Login("password-2"); model.CodeOf(err) != model.CodeUnauthorized {
		t.Fatalf("틀린 비밀번호: %v", err)
	}
	session, err := s.Login("password-1")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Verify(session); err != nil {
		t.Fatal(err)
	}
	for name, bad := range map[string]string{
		"빈 값": "", "점 없음": "abc", "만료 시각을 늘림": "9" + session, "서명을 바꿈": session[:len(session)-2] + "zz",
	} {
		if s.Verify(bad) == nil {
			t.Errorf("%s: 통과했다", name)
		}
	}
	if make(other, key).Verify(session) == nil {
		t.Error("비밀번호를 바꿨는데 세션이 남았다")
	}
	if make(hash, model.Private(strings.Repeat("z", 32))).Verify(session) == nil {
		t.Error("키를 바꿨는데 세션이 남았다")
	}
	clock.Advance(time.Hour)
	if s.Verify(session) == nil {
		t.Error("만료한 세션이 통과했다")
	}
}

func TestOptions(t *testing.T) {
	hash, _ := HashPassword([]byte("password-1"))
	key := model.Private(strings.Repeat("k", 32))
	for name, o := range map[string]Options{
		"해시만": {PasswordHash: model.Private(hash)}, "키만": {SessionKey: key},
		"해시가 아님": {PasswordHash: "password-1", SessionKey: key}, "짧은 키": {PasswordHash: model.Private(hash), SessionKey: "short"},
	} {
		if _, err := New(o); err == nil {
			t.Errorf("%s: 오류가 나와야 한다", name)
		}
	}
	off, err := New(Options{})
	if err != nil || off.Enabled() {
		t.Fatalf("설정 없음: %v", err)
	}
	if _, err := off.Login(""); err == nil {
		t.Fatal("설정 없이 로그인했다")
	}
	for _, p := range []string{"short", strings.Repeat("a", 73)} {
		if _, err := HashPassword([]byte(p)); err == nil {
			t.Errorf("길이 %d: 오류가 나와야 한다", len(p))
		}
	}
}
