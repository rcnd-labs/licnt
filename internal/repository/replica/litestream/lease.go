package litestream

import (
	"context"
	"fmt"
	"path"
	"time"

	"cloud.google.com/go/storage"
	ls "github.com/benbjohnson/litestream"

	"github.com/gtcheols/rcnd-licnt/internal/base/clock"
	"github.com/gtcheols/rcnd-licnt/internal/repository/replica"
)

// NewLease 는 복제본 URL 에 맞는 작성 권한을 만든다. gs:// 는 GCS 객체, 그 밖의 파일 경로는 파일이다.
// owner 는 인스턴스마다 다른 값이다. clk 가 nil 이면 실제 시계를 쓴다. (파일 권한에만 쓰인다)
func NewLease(rawURL, owner string, ttl time.Duration, clk clock.Clock) (replica.Lease, error) {
	if clk == nil {
		clk = clock.System()
	}
	scheme, host, urlPath, err := ls.ParseReplicaURL(rawURL)
	if err != nil {
		return nil, fmt.Errorf("litestream: lease url: %w", err)
	}
	switch scheme {
	case "gs":
		c, err := storage.NewClient(context.Background())
		if err != nil {
			return nil, fmt.Errorf("litestream: gcs client: %w", err)
		}
		return newGCSLease(c.Bucket(host), path.Join(urlPath, "lease"), owner, ttl), nil
	case "file":
		return newFileLease(urlPath, owner, ttl, clk), nil
	default:
		return nil, fmt.Errorf("litestream: unsupported lease url scheme %q", scheme)
	}
}
