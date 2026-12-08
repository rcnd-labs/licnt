package admin

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gtcheols/rcnd-licnt/internal/base/model"
	"github.com/gtcheols/rcnd-licnt/internal/repository/store"
)

const (
	tokenIDLen     = 12
	tokenSecretLen = 32
)

// Tokens 는 모든 API 토큰을 새 것부터 돌려준다.
func (s *Service) Tokens(ctx context.Context) (tokens []model.Token, err error) {
	err = s.repo.Read(ctx, func(ctx context.Context, rd store.Reader) error {
		tokens, err = rd.SelectTokens(ctx)
		return err
	})
	return tokens, err
}

// CreateToken 은 사이트의 API 토큰을 발급한다. 원문(raw)은 이때만 돌려주며, 저장에 실패하면 돌려주지 않는다.
func (s *Service) CreateToken(ctx context.Context, name, siteID string) (model.Token, string, error) {
	name = strings.TrimSpace(name)
	if name == "" || !utf8.ValidString(name) || utf8.RuneCountInString(name) > MaxNameRunes {
		return model.Token{}, "", badRequest("name must be 1..100 characters")
	}
	if siteID == "" {
		return model.Token{}, "", badRequest("site_id is required")
	}
	secret := make([]byte, tokenSecretLen)
	_, _ = rand.Read(secret) // crypto/rand.Read 는 실패하지 않는다
	raw := model.TokenPrefix + base64.RawURLEncoding.EncodeToString(secret)
	token := model.Token{
		TokenID: randomID(tokenIDLen), SiteID: siteID, Name: name, Hash: model.HashToken(raw),
		CreatedAt: s.opts.Clock.Now().UTC().Truncate(time.Second),
	}
	err := s.repo.Write(ctx, func(ctx context.Context, tx store.Tx) error {
		if _, err := tx.GetSite(ctx, siteID); err != nil {
			return err
		}
		return tx.InsertToken(ctx, token)
	})
	if err != nil {
		return model.Token{}, "", err
	}
	return token, raw, nil
}

// RevokeToken 은 토큰을 폐기한다. 없거나 이미 폐기한 토큰도 성공이다.
func (s *Service) RevokeToken(ctx context.Context, tokenID string) error {
	return s.repo.Write(ctx, func(ctx context.Context, tx store.Tx) error {
		return tx.RevokeToken(ctx, tokenID, s.opts.Clock.Now())
	})
}
