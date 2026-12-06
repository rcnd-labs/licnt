package sqlite

import (
	"context"
	"embed"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/gtcheols/rcnd-common/dbs"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

type migration struct {
	version int
	name    string
	sql     string
}

func loadMigrations() ([]migration, error) {
	entries, err := migrationFiles.ReadDir("migrations")
	if err != nil {
		return nil, err
	}
	var out []migration
	for _, e := range entries {
		num, _, ok := strings.Cut(e.Name(), "_")
		v, err := strconv.Atoi(num)
		if !ok || err != nil {
			return nil, fmt.Errorf("sqlite: bad migration file name %q", e.Name())
		}
		b, err := migrationFiles.ReadFile("migrations/" + e.Name())
		if err != nil {
			return nil, err
		}
		out = append(out, migration{version: v, name: e.Name(), sql: string(b)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].version < out[j].version })
	for i, m := range out {
		if m.version != i+1 {
			return nil, fmt.Errorf("sqlite: migration numbers must be 1,2,3...: %s", m.name)
		}
	}
	return out, nil
}

type versionRow struct {
	UserVersion int `db:"user_version"`
}

// migrate 는 PRAGMA user_version 보다 큰 번호의 파일을 차례로 적용한다.
func migrate(ctx context.Context, db *dbs.DB) error {
	all, err := loadMigrations()
	if err != nil {
		return err
	}
	cur, err := dbs.SelectOne[versionRow](ctx, db, `PRAGMA user_version`, nil)
	if err != nil {
		return fmt.Errorf("sqlite: read schema version: %w", err)
	}
	if cur.UserVersion > len(all) {
		return fmt.Errorf("sqlite: db schema version %d is newer than this binary knows (%d)", cur.UserVersion, len(all))
	}
	for _, m := range all[cur.UserVersion:] {
		err := dbs.RunTx(ctx, db, func(ctx context.Context) error {
			if _, err := dbs.Exec(ctx, db, m.sql, nil); err != nil {
				return err
			}
			_, err := dbs.Exec(ctx, db, fmt.Sprintf("PRAGMA user_version = %d", m.version), nil)
			return err
		})
		if err != nil {
			return fmt.Errorf("sqlite: apply migration %s: %w", m.name, err)
		}
	}
	return nil
}
