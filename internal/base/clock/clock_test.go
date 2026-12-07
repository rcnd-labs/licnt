package clock

import (
	"testing"
	"time"
)

func TestFake(t *testing.T) {
	start := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	f := NewFake(start)
	if !f.Now().Equal(start) {
		t.Fatalf("Now = %v, want %v", f.Now(), start)
	}
	f.Advance(90 * time.Minute)
	if want := start.Add(90 * time.Minute); !f.Now().Equal(want) {
		t.Fatalf("Advance 뒤 Now = %v, want %v", f.Now(), want)
	}
	f.Set(start)
	if !f.Now().Equal(start) {
		t.Fatalf("Set 뒤 Now = %v, want %v", f.Now(), start)
	}
}

func TestSystemMovesForward(t *testing.T) {
	c := System()
	a := c.Now()
	if b := c.Now(); b.Before(a) {
		t.Fatalf("시계가 거꾸로 감: %v < %v", b, a)
	}
}
