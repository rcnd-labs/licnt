package stats

import (
	"testing"
	"time"
)

func TestPeriod(t *testing.T) {
	seoul, err := time.LoadLocation("Asia/Seoul")
	if err != nil {
		t.Fatal(err)
	}
	// UTC 12월 1일 20시는 서울의 12월 2일이다.
	now := time.Date(2026, 12, 1, 20, 0, 0, 0, time.UTC)
	p, err := newPeriod(now, seoul, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if p.first.Format(time.DateOnly) != "2026-11-26" || p.last.Format(time.DateOnly) != "2026-12-02" || p.hourly() {
		t.Fatalf("기본 기간 = %v ~ %v", p.first, p.last)
	}
	p, _ = newPeriod(now, seoul, "2026-12-01", "2026-12-02")
	if !p.hourly() {
		t.Fatal("2일은 시간 단위이다")
	}
	// 서울의 12월 1일 0시는 UTC 11월 30일 15시이다.
	start := time.Date(2026, 11, 30, 15, 0, 0, 0, time.UTC)
	if !p.contains(start.Unix()) || p.contains(start.Add(-time.Hour).Unix()) || p.contains(start.Add(48*time.Hour).Unix()) {
		t.Fatal("경계가 다르다")
	}
	for name, v := range map[string][2]string{
		"형식": {"12/01", ""}, "순서": {"2026-12-03", "2026-12-02"}, "너무 긺": {"2000-01-01", "2026-12-02"},
	} {
		if _, err := newPeriod(now, seoul, v[0], v[1]); err == nil {
			t.Errorf("%s: 오류가 나와야 한다", name)
		}
	}
}
