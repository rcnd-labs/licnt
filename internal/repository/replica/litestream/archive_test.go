package litestream

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestFileArchivePutOnceListGet(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	a, err := NewArchive("file://" + filepath.Join(dir, "arc"))
	if err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(dir, "src.db")
	if err := os.WriteFile(src, []byte("first"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := a.List(ctx); err != nil || len(got) != 0 {
		t.Fatalf("empty list = %v, %v", got, err)
	}
	if ok, err := a.Put(ctx, "2026-11", src); err != nil || !ok {
		t.Fatalf("first put = %v, %v", ok, err)
	}
	if err := os.WriteFile(src, []byte("second"), 0o600); err != nil {
		t.Fatal(err)
	}
	if ok, err := a.Put(ctx, "2026-11", src); err != nil || ok { // 덮어쓰지 않는다
		t.Fatalf("second put = %v, %v", ok, err)
	}
	if _, err := a.Put(ctx, "2026-10", src); err != nil {
		t.Fatal(err)
	}
	if got, _ := a.List(ctx); len(got) != 2 || got[0] != "2026-10" || got[1] != "2026-11" {
		t.Fatalf("list = %v", got)
	}
	out := filepath.Join(dir, "got.db")
	if err := a.Get(ctx, "2026-11", out); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(out); string(b) != "first" {
		t.Fatalf("content = %q", b)
	}
	if err := a.Get(ctx, "2026-11", out); err == nil { // 있는 파일은 덮어쓰지 않는다
		t.Fatal("get must not overwrite")
	}
	if _, err := a.Put(ctx, "../x", src); err == nil {
		t.Fatal("bad month must fail")
	}
}

func TestArchiveURL(t *testing.T) {
	for _, c := range []struct{ url, repl, want string }{
		{"", "gs://b/blog", "gs://b/blog-archive"},
		{"", "gs://b/blog/", "gs://b/blog-archive"},
		{"gs://b/arc", "gs://b/blog", "gs://b/arc"},
		{"off", "gs://b/blog", ""},
		{"", "", ""},
	} {
		if got := ArchiveURL(c.url, c.repl); got != c.want {
			t.Errorf("ArchiveURL(%q,%q) = %q, want %q", c.url, c.repl, got, c.want)
		}
	}
}
