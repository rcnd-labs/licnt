package sqlite

import (
	"context"
	"errors"
	"time"

	"github.com/rcnd-labs/rcnd-common/dbs"

	"github.com/gtcheols/rcnd-licnt/internal/base/model"
)

type tokenRow struct {
	TokenID   string `db:"token_id"`
	TokenHash []byte `db:"token_hash"`
	Name      string `db:"name"`
	SiteID    string `db:"site_id"`
	CreatedAt int64  `db:"created_at"`
	RevokedAt int64  `db:"revoked_at"`
}

func (r tokenRow) token() model.Token {
	t := model.Token{TokenID: r.TokenID, Hash: r.TokenHash, Name: r.Name, SiteID: r.SiteID, CreatedAt: time.Unix(r.CreatedAt, 0).UTC()}
	if r.RevokedAt != 0 {
		t.RevokedAt = time.Unix(r.RevokedAt, 0).UTC()
	}
	return t
}

const selectToken = `SELECT token_id, token_hash, name, site_id, created_at, revoked_at FROM api_token`

// SelectTokens 는 모든 토큰을 새 것부터 읽는다.
func (q *queries) SelectTokens(ctx context.Context) ([]model.Token, error) {
	rows, err := dbs.Select[tokenRow](ctx, q.db, selectToken+` ORDER BY created_at DESC, token_id`, nil)
	if err != nil {
		return nil, err
	}
	out := make([]model.Token, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.token())
	}
	return out, nil
}

// GetTokenByHash 는 해시가 같은 토큰을 읽는다. 없으면 found 가 거짓이다.
func (q *queries) GetTokenByHash(ctx context.Context, hash []byte) (model.Token, bool, error) {
	row, err := dbs.SelectOne[tokenRow](ctx, q.db, selectToken+` WHERE token_hash = :hash`, dbs.P{"hash": hash})
	if errors.Is(err, dbs.ErrNotFound) {
		return model.Token{}, false, nil
	}
	if err != nil {
		return model.Token{}, false, err
	}
	return row.token(), true, nil
}

// InsertToken 은 새 토큰을 넣는다.
func (q *queries) InsertToken(ctx context.Context, t model.Token) error {
	_, err := dbs.Exec(ctx, q.db, `
		INSERT INTO api_token (token_id, token_hash, name, site_id, created_at, revoked_at)
		VALUES (:token_id, :token_hash, :name, :site_id, :created_at, 0)`,
		tokenRow{TokenID: t.TokenID, TokenHash: t.Hash, Name: t.Name, SiteID: t.SiteID, CreatedAt: t.CreatedAt.Unix()})
	return err
}

// RevokeToken 은 사용 중인 토큰을 폐기한다. 없거나 이미 폐기한 토큰이면 아무것도 바꾸지 않는다.
func (q *queries) RevokeToken(ctx context.Context, tokenID string, at time.Time) error {
	_, err := dbs.Exec(ctx, q.db, `UPDATE api_token SET revoked_at = :at WHERE token_id = :id AND revoked_at = 0`,
		dbs.P{"id": tokenID, "at": at.Unix()})
	return err
}
