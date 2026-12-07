// Package noop 은 복제하지 않는 구현이다. 로컬 개발에서 쓴다.
package noop

import (
	"context"
	"time"

	"github.com/gtcheols/rcnd-licnt/internal/repository/replica"
)

// Replicator 는 아무것도 복원하거나 복제하지 않는다. 로컬 DB 파일을 그대로 쓴다.
type Replicator struct{}

var _ replica.Replicator = Replicator{}

func (Replicator) Restore(context.Context, string) (replica.RestoreResult, error) {
	return replica.RestoreResult{}, nil
}
func (Replicator) Changed(context.Context) (bool, error) { return false, nil }
func (Replicator) Start(context.Context, string) error   { return nil }
func (Replicator) Sync(context.Context) error            { return nil }
func (Replicator) Maintain(context.Context) error        { return nil }
func (Replicator) Close(context.Context, bool) error     { return nil }

// Lease 는 항상 권한을 가진다.
type Lease struct{}

var _ replica.Lease = Lease{}

func (Lease) Acquire(context.Context) (bool, error) { return true, nil }
func (Lease) Renew(context.Context) error           { return nil }
func (Lease) Held() bool                            { return true }
func (Lease) Remaining() time.Duration              { return time.Hour }
func (Lease) Release(context.Context) error         { return nil }
