package litestream

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"cloud.google.com/go/storage"
	ls "github.com/benbjohnson/litestream"
	"google.golang.org/api/iterator"

	"github.com/gtcheols/rcnd-licnt/internal/repository/replica"
)

const archiveExt = ".db"

var monthPattern = regexp.MustCompile(`^\d{4}-(0[1-9]|1[0-2])$`)

// ArchiveURL 은 보관 위치를 정한다. url 이 비어 있으면 복제본 위치 뒤에 "-archive" 를 붙인다.
// 보관하지 않는 경우(url 이 "off", 복제본 위치 없음)는 빈 문자열이다.
func ArchiveURL(url, replicaURL string) string {
	switch {
	case url == "off":
		return ""
	case url != "":
		return url
	case replicaURL == "":
		return ""
	default:
		return strings.TrimRight(replicaURL, "/") + "-archive"
	}
}

// NewArchive 는 보관 위치에 맞는 저장소를 만든다. gs:// 는 GCS, 그 밖의 파일 경로는 로컬 디렉터리이다.
func NewArchive(rawURL string) (replica.Archive, error) {
	scheme, host, urlPath, err := ls.ParseReplicaURL(rawURL)
	if err != nil {
		return nil, fmt.Errorf("litestream: archive url: %w", err)
	}
	switch scheme {
	case "gs":
		c, err := storage.NewClient(context.Background())
		if err != nil {
			return nil, fmt.Errorf("litestream: gcs client: %w", err)
		}
		return &gcsArchive{bkt: c.Bucket(host), prefix: strings.Trim(urlPath, "/")}, nil
	case "file":
		return &fileArchive{dir: urlPath}, nil
	default:
		return nil, fmt.Errorf("litestream: unsupported archive url scheme %q", scheme)
	}
}

func checkMonth(month string) error {
	if !monthPattern.MatchString(month) {
		return fmt.Errorf("litestream: bad archive month %q", month)
	}
	return nil
}

func monthOf(name string) (string, bool) {
	m, ok := strings.CutSuffix(name, archiveExt)
	return m, ok && monthPattern.MatchString(m)
}

// gcsArchive 는 GCS 버킷의 접두어 아래에 보관 파일을 둔다.
type gcsArchive struct {
	bkt    *storage.BucketHandle
	prefix string
}

var _ replica.Archive = (*gcsArchive)(nil)

func (a *gcsArchive) name(month string) string { return path.Join(a.prefix, month+archiveExt) }

func (a *gcsArchive) Put(ctx context.Context, month, localPath string) (bool, error) {
	if err := checkMonth(month); err != nil {
		return false, err
	}
	f, err := os.Open(localPath)
	if err != nil {
		return false, err
	}
	defer func() { _ = f.Close() }()
	w := a.bkt.Object(a.name(month)).If(storage.Conditions{DoesNotExist: true}).NewWriter(ctx)
	if _, err := io.Copy(w, f); err != nil {
		_ = w.Close()
		return false, err
	}
	if err := w.Close(); err != nil {
		if isPrecondition(err) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func (a *gcsArchive) List(ctx context.Context) ([]string, error) {
	q := &storage.Query{Prefix: a.prefix + "/", Delimiter: "/"}
	if a.prefix == "" {
		q.Prefix = ""
	}
	it := a.bkt.Objects(ctx, q)
	var out []string
	for {
		o, err := it.Next()
		if errors.Is(err, iterator.Done) {
			break
		}
		if err != nil {
			return nil, err
		}
		if m, ok := monthOf(path.Base(o.Name)); ok {
			out = append(out, m)
		}
	}
	sort.Strings(out)
	return out, nil
}

func (a *gcsArchive) Get(ctx context.Context, month, out string) error {
	if err := checkMonth(month); err != nil {
		return err
	}
	r, err := a.bkt.Object(a.name(month)).NewReader(ctx)
	if err != nil {
		return fmt.Errorf("litestream: archive %s: %w", month, err)
	}
	defer func() { _ = r.Close() }()
	return writeNew(out, r)
}

// writeNew 는 r 의 내용을 새 파일 out 에 쓴다. 이미 있으면 덮어쓰지 않는다.
func writeNew(out string, r io.Reader) error {
	f, err := os.OpenFile(out, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, r); err != nil {
		_ = f.Close()
		_ = os.Remove(out)
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(out)
		return err
	}
	return nil
}

// fileArchive 는 로컬 디렉터리에 보관 파일을 둔다. (개발과 시험)
type fileArchive struct{ dir string }

var _ replica.Archive = (*fileArchive)(nil)

func (a *fileArchive) file(month string) string { return filepath.Join(a.dir, month+archiveExt) }

func (a *fileArchive) Put(_ context.Context, month, localPath string) (bool, error) {
	if err := checkMonth(month); err != nil {
		return false, err
	}
	if err := os.MkdirAll(a.dir, 0o755); err != nil {
		return false, err
	}
	tmp, err := os.CreateTemp(a.dir, ".put-*")
	if err != nil {
		return false, err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	src, err := os.Open(localPath)
	if err != nil {
		_ = tmp.Close()
		return false, err
	}
	defer func() { _ = src.Close() }()
	if _, err := io.Copy(tmp, src); err != nil {
		_ = tmp.Close()
		return false, err
	}
	if err := tmp.Close(); err != nil {
		return false, err
	}
	// 링크는 대상이 있으면 실패하므로, 덮어쓰지 않고 한 번에 나타난다.
	if err := os.Link(tmp.Name(), a.file(month)); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func (a *fileArchive) List(_ context.Context) ([]string, error) {
	entries, err := os.ReadDir(a.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if m, ok := monthOf(e.Name()); ok && !e.IsDir() {
			out = append(out, m)
		}
	}
	sort.Strings(out)
	return out, nil
}

func (a *fileArchive) Get(_ context.Context, month, out string) error {
	if err := checkMonth(month); err != nil {
		return err
	}
	f, err := os.Open(a.file(month))
	if err != nil {
		return fmt.Errorf("litestream: archive %s: %w", month, err)
	}
	defer func() { _ = f.Close() }()
	return writeNew(out, f)
}
