package m1

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"testing"
)

// hasFiles 는 어느 레벨에든 LTX 파일이 하나라도 있는지 본다.
func hasFiles(t testing.TB, c *client) bool {
	t.Helper()
	m, err := filepath.Glob(filepath.Join(c.root, "ltx", "*", "*.ltx"))
	if err != nil {
		t.Fatal(err)
	}
	return len(m) > 0
}

// E13. 손상된 복제본이 "복제본 없음"과 같은 오류를 내는 경우가 있는가. (NFR-R3)
func TestMissingHead(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name string
		drop func(files []string) []string
	}{
		{"첫 파일 삭제", func(f []string) []string { return f[:1] }},
		{"앞의 두 파일 삭제", func(f []string) []string { return f[:2] }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newClient(t.TempDir())
			n := mustStart(t, c)
			for range 4 {
				n.write(t, 10, 200)
				n.sync(t)
			}
			_ = n.close(ctx)
			files, _ := filepath.Glob(filepath.Join(c.root, "ltx", "0", "*.ltx"))
			sort.Strings(files)
			for _, f := range tc.drop(files) {
				if err := os.Remove(f); err != nil {
					t.Fatal(err)
				}
			}
			found, err := restore(ctx, c, filepath.Join(t.TempDir(), "a.db"))
			t.Logf("남은 파일 있음=%v : restore found=%v err=%v", hasFiles(t, c), found, err)
			if !found && err == nil {
				t.Log("→ 오류 종류만으로 판단하면 손상된 복제본을 '복제본 없음'으로 본다")
			}
		})
	}
}
