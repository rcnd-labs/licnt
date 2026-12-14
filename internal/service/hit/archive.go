package hit

import (
	"context"
	"os"
	"path/filepath"
	"time"

	"github.com/rcnd-labs/rcnd-common/logs"

	"github.com/gtcheols/rcnd-licnt/internal/repository/store"
)

const (
	// archiveGrace 는 달이 끝난 뒤 보관을 기다리는 시간이다. 사이트 시간대의 차이를 넘기기 위함이다.
	archiveGrace = 3 * 24 * time.Hour
	// archiveRetry 는 보관에 실패한 뒤 다시 시도하기까지의 간격이다.
	archiveRetry = time.Hour
	// archiveTimeout 은 보관 한 번의 마감이다. 수집 요청 안에서 돌므로 정한다.
	archiveTimeout = 30 * time.Second
	monthLayout    = "2006-01"
)

// Archive 는 월별 보관 파일의 저장소이다. replica.Archive 가 구현한다.
type Archive interface {
	// Put 은 파일을 month(YYYY-MM)의 보관 파일로 올린다. 이미 있으면 덮어쓰지 않고 created 가 거짓이다.
	Put(ctx context.Context, month, localPath string) (created bool, err error)
}

// firstUnarchived 는 상세 집계가 있는 가장 이른 달부터 보아 아직 보관하지 않은 첫 달(YYYY-MM)을 돌려준다.
// 집계가 없으면 found 가 거짓이다.
func firstUnarchived(ctx context.Context, rd store.Reader) (month string, found bool, err error) {
	sites, err := rd.SelectSites(ctx)
	if err != nil {
		return "", false, err
	}
	earliest := ""
	for _, s := range sites {
		hour, ok, err := rd.GetFirstHour(ctx, s.SiteID, time.Unix(0, 0))
		if err != nil {
			return "", false, err
		}
		if !ok {
			continue
		}
		loc, lerr := time.LoadLocation(s.Timezone)
		if lerr != nil {
			loc = time.UTC
		}
		if m := hour.In(loc).Format(monthLayout); earliest == "" || m < earliest {
			earliest = m
		}
	}
	if earliest == "" {
		return "", false, nil
	}
	done, err := rd.SelectArchives(ctx)
	if err != nil {
		return "", false, err
	}
	archived := make(map[string]bool, len(done))
	for _, m := range done {
		archived[m] = true
	}
	first, err := time.Parse(monthLayout, earliest)
	if err != nil {
		return "", false, err
	}
	for i := range 1200 { // 100년. 보관한 달이 끝없이 이어져도 멈추게 한다
		if m := first.AddDate(0, i, 0).Format(monthLayout); !archived[m] {
			return m, true, nil
		}
	}
	return "", false, nil
}

// archiveGate 는 보관을 기다리는 가장 이른 달이다. 이 달의 1일보다 앞으로는 상세 집계를 합치지 않는다.
// 보관하지 않으면 빈 값이다.
func (h *Recorder) archiveGate(ctx context.Context, rd store.Reader) (string, error) {
	if h.opts.Archive == nil {
		return "", nil
	}
	m, found, err := firstUnarchived(ctx, rd)
	if err != nil || !found {
		return "", err
	}
	return m, nil
}

// archiveNext 는 끝난 지 3일이 지난 달 가운데 가장 이른 달 하나를 보관한다. 플러시를 마친 뒤 같은 요청 안에서 부른다.
// 실패하면 오류로 기록하고 1시간 뒤의 플러시에서 다시 시도한다.
func (h *Recorder) archiveNext(ctx context.Context) {
	if h.opts.Archive == nil || !h.archiveMu.TryLock() {
		return
	}
	defer h.archiveMu.Unlock()
	now := h.opts.Clock.Now()
	if now.Before(h.archiveRetryAt) {
		return
	}
	actx, cancel := context.WithTimeout(ctx, archiveTimeout)
	defer cancel()
	month, err := h.archiveOne(actx, now)
	if err != nil {
		h.archiveRetryAt = now.Add(archiveRetry)
		logs.ErrorContext(ctx, "archive failed", "month", month, LogKeyError, err)
	}
}

// archiveOne 은 보관할 달이 있으면 파일을 만들어 올리고 기록한다. 보관한 달(없으면 빈 값)과 오류를 돌려준다.
func (h *Recorder) archiveOne(ctx context.Context, now time.Time) (string, error) {
	var month string
	var found bool
	if err := h.repo.Read(ctx, func(ctx context.Context, rd store.Reader) (err error) {
		month, found, err = firstUnarchived(ctx, rd)
		return err
	}); err != nil || !found {
		return "", err
	}
	first, err := time.Parse(monthLayout, month)
	if err != nil {
		return month, err
	}
	if now.Before(first.AddDate(0, 1, 0).Add(archiveGrace)) {
		return "", nil // 아직 끝난 지 3일이 지나지 않았다
	}

	dir, err := os.MkdirTemp(h.opts.ArchiveTmpDir, "licnt-archive-")
	if err != nil {
		return month, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	file := filepath.Join(dir, month+".db")
	var rows int
	if err := h.repo.Read(ctx, func(ctx context.Context, rd store.Reader) (err error) {
		rows, err = rd.ExportMonth(ctx, month, file)
		return err
	}); err != nil {
		return month, err
	}
	created := false
	if rows > 0 { // 집계가 없는 달은 올릴 파일이 없다. 보관한 것으로만 기록한다
		if created, err = h.opts.Archive.Put(ctx, month, file); err != nil {
			return month, err
		}
	}
	if err := h.repo.Write(ctx, func(ctx context.Context, tx store.Tx) error {
		return tx.InsertArchive(ctx, month, now)
	}); err != nil {
		return month, err
	}
	logs.InfoContext(ctx, "archived", "month", month, "rows", rows, "created", created)
	return month, nil
}
