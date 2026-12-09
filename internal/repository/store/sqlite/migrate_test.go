package sqlite

import (
	"context"
	"fmt"
	"testing"

	"github.com/rcnd-labs/rcnd-common/dbs"
)

// 번호가 이어지지 않는 목록(오래된 파일을 지우고 기준 스키마로 합친 경우)을 흉내 낸다. 각 파일은 번호별 표를 만든다.
func fakeMigrations(versions ...int) []migration {
	var out []migration
	for _, v := range versions {
		out = append(out, migration{version: v, name: fmt.Sprintf("%04d_fake.sql", v), sql: fmt.Sprintf("CREATE TABLE fake_%d (id INTEGER)", v)})
	}
	return out
}

func versionOf(t *testing.T, ctx context.Context, db *dbs.DB) int {
	t.Helper()
	r, err := dbs.SelectOne[versionRow](ctx, db, `PRAGMA user_version`, nil)
	if err != nil {
		t.Fatal(err)
	}
	return r.UserVersion
}

func tableExists(t *testing.T, ctx context.Context, db *dbs.DB, name string) bool {
	t.Helper()
	_, err := dbs.SelectOne[versionRow](ctx, db, `SELECT 1 AS user_version FROM sqlite_master WHERE type = 'table' AND name = :n`, dbs.P{"n": name})
	return err == nil
}

func TestApplyMigrationsUsesVersionNumbers(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name    string
		cur     int
		all     []migration
		wantErr bool
		want    int   // 적용 뒤 버전
		applied []int // 새로 만들어진 표의 번호
	}{
		{"번호가 중간부터 시작하는 새 DB", 0, fakeMigrations(5, 6), false, 6, []int{5, 6}},
		{"기준 스키마 바로 앞 버전의 DB", 4, fakeMigrations(5, 6), false, 6, []int{5, 6}},
		{"기준 스키마를 이미 적용한 DB", 5, fakeMigrations(5, 6), false, 6, []int{6}},
		{"최신 DB", 6, fakeMigrations(5, 6), false, 6, nil},
		{"건너뛴 변경이 있는 오래된 DB", 2, fakeMigrations(5, 6), true, 2, nil},
		{"더 새로운 스키마의 DB", 7, fakeMigrations(5, 6), true, 7, nil},
		{"이어지는 번호", 1, fakeMigrations(1, 2, 3), false, 3, []int{2, 3}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s, _ := open(t)
			defer s.Close()
			if _, err := dbs.Exec(ctx, s.db, fmt.Sprintf(`PRAGMA user_version = %d`, tc.cur), nil); err != nil {
				t.Fatal(err)
			}
			err := applyMigrations(ctx, s.db, tc.all)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr = %v", err, tc.wantErr)
			}
			if got := versionOf(t, ctx, s.db); got != tc.want {
				t.Fatalf("버전 = %d, 기대 %d", got, tc.want)
			}
			for _, v := range tc.applied {
				if !tableExists(t, ctx, s.db, fmt.Sprintf("fake_%d", v)) {
					t.Fatalf("fake_%d 가 적용되지 않았다", v)
				}
			}
			for _, m := range tc.all {
				applied := false
				for _, v := range tc.applied {
					applied = applied || v == m.version
				}
				if !applied && tableExists(t, ctx, s.db, fmt.Sprintf("fake_%d", m.version)) {
					t.Fatalf("fake_%d 를 다시 적용했다", m.version)
				}
			}
		})
	}
}

func TestCheckMigrations(t *testing.T) {
	bad := [][]migration{
		fakeMigrations(0, 1),
		fakeMigrations(2, 2),
		fakeMigrations(3, 2),
	}
	for i, all := range bad {
		if err := checkMigrations(all); err == nil {
			t.Fatalf("잘못된 목록 %d 이 통과했다", i)
		}
	}
	if err := checkMigrations(fakeMigrations(5, 7, 8)); err != nil {
		t.Fatalf("번호가 이어지지 않아도 통과해야 한다: %v", err)
	}
	if err := applyMigrations(context.Background(), nil, nil); err == nil {
		t.Fatal("빈 목록이 통과했다")
	}
}
