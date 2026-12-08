package handlers

import (
	"net/http"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/gtcheols/rcnd-licnt/internal/base/model"
)

// Storage 는 시스템 상태 핸들러이다. 상태는 이 인스턴스의 값이다.
type Storage struct {
	repo         func() model.RepositoryStatus
	buffer       func() model.BufferStatus
	maxSizeBytes int64
}

// NewStorage 는 시스템 상태 핸들러를 만든다.
func NewStorage(repo func() model.RepositoryStatus, buffer func() model.BufferStatus, maxSizeBytes int64) *Storage {
	return &Storage{repo: repo, buffer: buffer, maxSizeBytes: maxSizeBytes}
}

func timeOrNil(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	u := t.UTC()
	return &u
}

// GetStorage 는 DB 크기와 플러시·복제 상태를 돌려준다.
func (h *Storage) GetStorage(c *echo.Context) error {
	r, b := h.repo(), h.buffer()
	return c.JSON(http.StatusOK, map[string]any{
		"db_size_bytes":       r.DBSizeBytes,
		"max_size_bytes":      h.maxSizeBytes,
		"writer":              r.Writer,
		"last_flush_at":       timeOrNil(b.LastFlushAt),
		"last_replication_at": timeOrNil(r.LastReplicationAt),
		"replication_ok":      r.ReplicationOK,
		"buffered_hits":       b.Buffered,
		"dropped_hits":        b.Dropped,
	})
}
