package archtest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDependencyRules(t *testing.T) {
	found, err := check(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range found {
		t.Error(v)
	}
}

// 검사기가 위반을 실제로 잡는지 확인한다.
func TestCheckFindsViolations(t *testing.T) {
	const internal = modulePath + "/internal/"
	cases := []struct {
		name, file, source, want string
	}{
		{"service 의 net/http", "internal/service/hit/a.go",
			`package hit; import _ "net/http"`, "net/http"},
		{"service 의 echo", "internal/service/hit/a.go",
			`package hit; import _ "github.com/labstack/echo/v5"`, "internal/server"},
		{"service 의 구현 import", "internal/service/stats/a.go",
			`package stats; import _ "` + internal + `repository/store/sqlite"`, "import 할 수 없습니다"},
		{"repository 의 구현 import", "internal/repository/a.go",
			`package repository; import _ "` + internal + `repository/replica/noop"`, "import 할 수 없습니다"},
		{"server 의 repository import", "internal/server/a.go",
			`package server; import _ "` + internal + `repository"`, "import 할 수 없습니다"},
		{"server 의 config import", "internal/server/a.go",
			`package server; import _ "` + internal + `base/config"`, "import 할 수 없습니다"},
		{"handlers 의 server import", "internal/server/handlers/a.go",
			`package handlers; import _ "` + internal + `server"`, "import 할 수 없습니다"},
		{"handlers 의 repository import", "internal/server/handlers/a.go",
			`package handlers; import _ "` + internal + `repository"`, "import 할 수 없습니다"},
		{"runner 를 import", "internal/server/a.go",
			`package server; import _ "` + internal + `runner"`, "import 할 수 없습니다"},
		{"cmd 의 구현 import", "cmd/licnt/a.go",
			`package main; import _ "` + internal + `repository/store/sqlite"`, "구현 패키지"},
		{"dbs 사용", "internal/repository/a.go",
			`package repository; import _ "` + commonPath + `dbs"`, "만 쓸 수 있습니다"},
		{"service 의 apps 사용", "internal/service/admin/a.go",
			`package admin; import _ "` + commonPath + `apps"`, "만 쓸 수 있습니다"},
		{"time.Now", "internal/service/hit/a.go",
			`package hit; import "time"; var _ = time.Now`, "base/clock"},
		{"server 의 time.Now", "internal/server/a.go",
			`package server; import "time"; var _ = time.Now`, "base/clock"},
		{"handlers 의 time.Now", "internal/server/handlers/a.go",
			`package handlers; import "time"; var _ = time.Now`, "base/clock"},
		{"store.Store", "internal/service/admin/a.go",
			`package admin; import "` + internal + `repository/store"; var _ store.Store`, "store.Store"},
		{"표에 없는 패키지", "internal/util/a.go",
			`package util`, "표(allowed)에 없는"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			p := filepath.Join(root, filepath.FromSlash(tc.file))
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(tc.source), 0o644); err != nil {
				t.Fatal(err)
			}
			found, err := check(root)
			if err != nil {
				t.Fatal(err)
			}
			if len(found) != 1 || !strings.Contains(found[0], tc.want) {
				t.Fatalf("위반 = %q, want %q 하나", found, tc.want)
			}
		})
	}
}

func TestCheckAcceptsAllowedImports(t *testing.T) {
	const internal = modulePath + "/internal/"
	for file, source := range map[string]string{
		"internal/service/stats/a.go":   `package stats; import "` + internal + `repository/store"; var _ store.Reader`,
		"internal/runner/a.go":          `package runner; import _ "` + internal + `repository/store/sqlite"`,
		"cmd/licnt-tool/a.go":           `package main; import _ "` + internal + `repository/replica/litestream"`,
		"internal/server/a.go":          `package server; import _ "` + internal + `server/handlers"`,
		"internal/server/handlers/a.go": `package handlers; import _ "github.com/labstack/echo/v5"; import _ "` + internal + `service/hit"`,
	} {
		root := t.TempDir()
		p := filepath.Join(root, filepath.FromSlash(file))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
		if found, err := check(root); err != nil || len(found) != 0 {
			t.Errorf("%s: 위반 = %q, err = %v", file, found, err)
		}
	}
}
