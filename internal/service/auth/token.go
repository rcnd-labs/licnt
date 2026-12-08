package auth

import (
	"context"
	"strings"

	"github.com/gtcheols/rcnd-licnt/internal/base/model"
	"github.com/gtcheols/rcnd-licnt/internal/repository/store"
)

// Repo 는 토큰을 읽는다.
type Repo interface {
	Read(ctx context.Context, fn func(ctx context.Context, rd store.Reader) error) error
}

// Tokens 는 API 토큰을 확인한다.
type Tokens struct{ repo Repo }

// NewTokens 는 Tokens 를 만든다.
func NewTokens(repo Repo) *Tokens { return &Tokens{repo: repo} }

// TokenSite 는 사용 중인 토큰이면 조회할 수 있는 사이트 ID 를 돌려준다.
func (t *Tokens) TokenSite(ctx context.Context, raw string) (string, error) {
	if !strings.HasPrefix(raw, model.TokenPrefix) {
		return "", unauthorized("invalid token")
	}
	var token model.Token
	var found bool
	err := t.repo.Read(ctx, func(ctx context.Context, rd store.Reader) (err error) {
		token, found, err = rd.GetTokenByHash(ctx, model.HashToken(raw))
		return err
	})
	if err != nil {
		return "", err
	}
	if !found || !token.RevokedAt.IsZero() {
		return "", unauthorized("invalid token")
	}
	return token.SiteID, nil
}
