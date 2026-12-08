package handlers

import (
	"context"
	"net/http"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/gtcheols/rcnd-licnt/internal/base/model"
)

// TokenAdmin 은 API 토큰 관리이다. *admin.Service 가 구현한다.
type TokenAdmin interface {
	Tokens(ctx context.Context) ([]model.Token, error)
	CreateToken(ctx context.Context, name, siteID string) (model.Token, string, error)
	RevokeToken(ctx context.Context, tokenID string) error
}

// Tokens 는 관리(admin) 그룹의 토큰 핸들러이다.
type Tokens struct{ tokens TokenAdmin }

// NewTokenAdmin 은 토큰 핸들러를 만든다.
func NewTokenAdmin(t TokenAdmin) *Tokens { return &Tokens{tokens: t} }

type tokenJSON struct {
	TokenID   string     `json:"token_id"`
	Name      string     `json:"name"`
	SiteID    string     `json:"site_id"`
	CreatedAt time.Time  `json:"created_at"`
	RevokedAt *time.Time `json:"revoked_at"`
	Token     string     `json:"token,omitempty"` // 발급 응답에만 담는다
}

func toToken(t model.Token) tokenJSON {
	out := tokenJSON{TokenID: t.TokenID, Name: t.Name, SiteID: t.SiteID, CreatedAt: t.CreatedAt.UTC()}
	if !t.RevokedAt.IsZero() {
		at := t.RevokedAt.UTC()
		out.RevokedAt = &at
	}
	return out
}

// ListTokens 는 토큰 목록을 돌려준다.
func (h *Tokens) ListTokens(c *echo.Context) error {
	tokens, err := h.tokens.Tokens(c.Request().Context())
	if err != nil {
		return WriteError(c, err)
	}
	items := make([]tokenJSON, 0, len(tokens))
	for _, t := range tokens {
		items = append(items, toToken(t))
	}
	return c.JSON(http.StatusOK, map[string]any{"items": items})
}

// CreateToken 은 토큰을 발급한다. 원문은 이 응답에만 있다.
func (h *Tokens) CreateToken(c *echo.Context) error {
	var in struct {
		Name   string `json:"name"`
		SiteID string `json:"site_id"`
	}
	if err := readJSON(c, &in); err != nil {
		return WriteError(c, err)
	}
	token, raw, err := h.tokens.CreateToken(c.Request().Context(), in.Name, in.SiteID)
	if err != nil {
		return WriteError(c, err)
	}
	out := toToken(token)
	out.Token = raw
	return c.JSON(http.StatusCreated, out)
}

// RevokeToken 은 토큰을 폐기한다.
func (h *Tokens) RevokeToken(c *echo.Context) error {
	if err := h.tokens.RevokeToken(c.Request().Context(), c.Param("tokenId")); err != nil {
		return WriteError(c, err)
	}
	return c.NoContent(http.StatusNoContent)
}
