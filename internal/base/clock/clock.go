// Package clock 은 시간을 주입할 수 있게 하는 시계를 정의한다.
package clock

import (
	"sync"
	"time"
)

// Clock 은 현재 시각을 돌려준다. server 와 service 는 time.Now 대신 이것을 쓴다.
type Clock interface {
	Now() time.Time
}

type system struct{}

func (system) Now() time.Time { return time.Now() }

// System 은 실제 시각을 돌려주는 시계이다.
func System() Clock { return system{} }

// Fake 는 테스트에서 시각을 직접 정하는 시계이다.
type Fake struct {
	mu  sync.Mutex
	now time.Time
}

// NewFake 는 now 에서 시작하는 시계를 만든다.
func NewFake(now time.Time) *Fake { return &Fake{now: now} }

// Now 는 정해 둔 시각을 돌려준다.
func (f *Fake) Now() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.now
}

// Set 은 시각을 정한다.
func (f *Fake) Set(t time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.now = t
}

// Advance 는 시각을 d 만큼 옮긴다.
func (f *Fake) Advance(d time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.now = f.now.Add(d)
}
