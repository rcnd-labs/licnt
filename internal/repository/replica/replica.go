// Package replica 는 복제본(복원, 복제)과 작성 권한(lease)의 인터페이스를 정의한다.
package replica

import (
	"context"
	"errors"
	"time"
)

// ErrLost 는 작성 권한을 잃었다는 오류이다. 그 사이 다른 인스턴스가 권한을 가져갔다.
var ErrLost = errors.New("replica: writer lease lost")

// RestoreResult 는 복원 결과이다.
type RestoreResult struct {
	// Found 는 복제본에 파일이 있어 복원했으면 참이다. 복제본이 완전히 비어 있으면 거짓이며 오류가 아니다.
	Found bool
	// TXID 는 복원한 위치이다.
	TXID uint64
}

// Replicator 는 DB 파일 하나의 복원과 복제를 맡는다. Restore, Start, Close 를 되풀이할 수 있다.
// 요청 밖에서 도는 작업은 없으며, 동기화와 정리는 호출할 때만 한다.
type Replicator interface {
	// Restore 는 복제본에서 dbPath 로 복원한다. dbPath 의 기존 파일은 복제본 기준으로 바뀌므로 지운다.
	// 복제본에 파일이 하나도 없으면 오류 없이 Found=false 이다. 파일이 있는데 복원할 수 없으면 오류이다.
	Restore(ctx context.Context, dbPath string) (RestoreResult, error)
	// Changed 는 복원한 뒤 복제본이 바뀌었는지 알려 준다. 바뀌었으면 이 DB 를 동기화하면 안 된다.
	Changed(ctx context.Context) (bool, error)
	// Start 는 복제 대상 DB 를 연결한다.
	Start(ctx context.Context, dbPath string) error
	// Sync 는 복제가 끝날 때까지 기다린다. 반영한 변경이 있을 때만 호출한다.
	Sync(ctx context.Context) error
	// Maintain 은 때가 된 압축, 스냅샷, 보관 정리를 한다.
	Maintain(ctx context.Context) error
	// Close 는 복제를 끝낸다. flush 가 참이면 마지막 동기화를 시도하고, 거짓이면 복제본에 아무것도 쓰지 않는다.
	// (작성 권한이 없는 인스턴스의 DB 는 복제본보다 뒤처질 수 있으므로 올리면 안 된다)
	Close(ctx context.Context, flush bool) error
}

// Lease 는 복제본에 쓸 수 있는 권한(writer lease)이다. 한 시점에 한 인스턴스만 가진다.
type Lease interface {
	// Acquire 는 권한을 얻으려 시도한다. 얻었으면 true 이다. 이미 가지고 있으면 갱신한다.
	Acquire(ctx context.Context) (bool, error)
	// Renew 는 권한을 이어 간다. 그 사이 다른 인스턴스가 가져갔으면 ErrLost 이다.
	Renew(ctx context.Context) error
	// Held 는 권한을 가지고 있으면 참이다.
	Held() bool
	// Remaining 은 마지막 갱신 기준으로 권한이 남은 시간이다.
	Remaining() time.Duration
	// Release 는 권한을 반납한다. 가지고 있지 않으면 아무것도 하지 않는다.
	Release(ctx context.Context) error
}

// Archive 는 월별 보관 파일(<위치>/<YYYY-MM>.db)의 저장소이다. 한 번 올린 파일은 바꾸거나 지우지 않는다.
type Archive interface {
	// Put 은 localPath 의 파일을 month 의 보관 파일로 올린다. 이미 있으면 덮어쓰지 않고 created 가 거짓이다.
	// (과거 시점 복원 뒤의 적은 데이터로 덮어쓰지 않게 함)
	Put(ctx context.Context, month, localPath string) (created bool, err error)
	// List 는 보관 파일이 있는 달(YYYY-MM)을 이른 달부터 돌려준다.
	List(ctx context.Context) ([]string, error)
	// Get 은 month 의 보관 파일을 out 으로 내려받는다. out 이 이미 있으면 덮어쓰지 않는다.
	Get(ctx context.Context, month, out string) error
}
