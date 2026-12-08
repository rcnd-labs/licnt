package hit

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"time"

	"github.com/gtcheols/rcnd-licnt/internal/base/model"
	"github.com/gtcheols/rcnd-licnt/internal/repository/store"
)

const saltBytes = 32

// judge 는 방문 판정과 합산이 쓰는 접근이다. 플러시는 쓰기 트랜잭션(store.Tx)을,
// 미반영분 조회는 DB 에 쓰지 않는 overlay 를 넘긴다. 두 경로가 같은 규칙을 쓴다.
type judge interface {
	store.Reader
	store.SessionWriter
}

// visits 는 한 번의 합산에서 방문을 판정한다.
type visits struct {
	tx            judge
	salts         []model.Salt // 새 것부터. 현재와 직전
	ttl, rotation time.Duration
}

func newVisits(ctx context.Context, tx judge, ttl, rotation time.Duration) (*visits, error) {
	salts, err := tx.SelectSalts(ctx)
	if err != nil {
		return nil, err
	}
	return &visits{tx: tx, salts: salts, ttl: ttl, rotation: rotation}, nil
}

// rotate 는 at 에 교체 시점이 지났으면 새 솔트를 만든다.
func (v *visits) rotate(ctx context.Context, at time.Time) error {
	if len(v.salts) > 0 && at.Sub(v.salts[0].CreatedAt) < v.rotation {
		return nil
	}
	s := model.Salt{Value: make([]byte, saltBytes), CreatedAt: at.UTC().Truncate(time.Second)}
	_, _ = rand.Read(s.Value) // crypto/rand.Read 는 실패하지 않는다
	if err := v.tx.InsertSalt(ctx, s); err != nil {
		return err
	}
	v.salts = append([]model.Salt{s}, v.salts...)
	if len(v.salts) > 2 {
		v.salts = v.salts[:2]
	}
	return nil
}

// visitorHash 는 솔트, 사이트, IP 주소, User-Agent 를 해시한다.
func visitorHash(salt []byte, h model.Hit) []byte {
	sum := sha256.New()
	for _, part := range [][]byte{salt, []byte(h.SiteID), []byte(string(h.IP)), []byte(string(h.UserAgent))} {
		sum.Write(part)
		sum.Write([]byte{0})
	}
	return sum.Sum(nil)
}

// isNew 는 이 히트가 path(빈 값이면 사이트 전체)의 새 방문인지 판정하고, 새 방문이면 기록한다.
// 방문 유지 시간은 첫 히트부터 잰다. 교체 직전의 방문을 잇기 위해 직전 솔트의 해시도 본다.
func (v *visits) isNew(ctx context.Context, h model.Hit, path string, event bool) (bool, error) {
	if err := v.rotate(ctx, h.At); err != nil {
		return false, err
	}
	hashes := make([][]byte, len(v.salts))
	for i, s := range v.salts {
		hashes[i] = visitorHash(s.Value, h)
	}
	seen, err := v.tx.ExistsVisit(ctx, h.SiteID, path, event, hashes, h.At)
	if err != nil || seen {
		return false, err
	}
	return true, v.tx.UpsertVisit(ctx, model.Visit{
		SiteID: h.SiteID, Path: path, IsEvent: event, Hash: hashes[0], ExpiresAt: h.At.Add(v.ttl),
	})
}
