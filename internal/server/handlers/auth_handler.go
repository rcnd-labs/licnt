package handlers

import (
	"net/http"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/gtcheols/rcnd-licnt/internal/base/model"
)

// SessionCookie 는 관리자 세션 쿠키의 이름이다. 방문자 브라우저에는 저장하지 않는다.
const SessionCookie = "licnt_session"

// Authenticator 는 로그인과 세션 확인이다. *auth.Service 가 구현한다.
type Authenticator interface {
	Login(password string) (string, error)
	Verify(session string) error
	TTL() time.Duration
}

// Auth 는 인증(auth) 그룹의 핸들러이다.
type Auth struct {
	auth   Authenticator
	secure bool // 쿠키를 HTTPS 로만 보낸다
}

// NewAuth 는 인증 핸들러를 만든다.
func NewAuth(a Authenticator, secure bool) *Auth { return &Auth{auth: a, secure: secure} }

func (h *Auth) cookie(value string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name: SessionCookie, Value: value, Path: "/", MaxAge: maxAge,
		HttpOnly: true, Secure: h.secure, SameSite: http.SameSiteStrictMode,
	}
}

// Login 은 비밀번호를 확인하고 세션 쿠키를 발급한다.
func (h *Auth) Login(c *echo.Context) error {
	var in struct {
		Password string `json:"password"`
	}
	if err := readJSON(c, &in); err != nil {
		return WriteError(c, err)
	}
	if h.auth == nil {
		return WriteError(c, model.NewError(model.CodeUnauthorized, "login failed", nil))
	}
	session, err := h.auth.Login(in.Password)
	if err != nil {
		return WriteError(c, err)
	}
	c.SetCookie(h.cookie(session, int(h.auth.TTL().Seconds())))
	return c.NoContent(http.StatusNoContent)
}

// Logout 은 세션 쿠키를 지운다.
func (h *Auth) Logout(c *echo.Context) error {
	c.SetCookie(h.cookie("", -1))
	return c.NoContent(http.StatusNoContent)
}
