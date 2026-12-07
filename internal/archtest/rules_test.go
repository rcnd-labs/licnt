package archtest

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const modulePath = "github.com/gtcheols/rcnd-licnt"

const commonPath = "github.com/gtcheols/rcnd-common/"

var shared = []string{"internal/base/model", "internal/base/clock"}

func with(more ...string) []string { return append(slices.Clone(shared), more...) }

// allowed 는 internal 의 패키지마다 import 할 수 있는 internal 패키지이다. runner 는 제한이 없다.
// 패키지를 만들면 여기에 더한다. 표에 없는 패키지는 위반으로 본다.
var allowed = map[string][]string{
	// server 는 라우팅, 미들웨어(인증), 오류 처리기를 맡고 핸들러는 server/handlers 가 맡는다.
	// handlers 는 server 를 import 하지 않는다. (server 가 handlers 를 import 하므로 순환이 된다)
	"internal/server":          with("internal/server/handlers", "internal/service/auth"),
	"internal/server/handlers": with("internal/service/hit", "internal/service/stats", "internal/service/admin", "internal/service/auth"),

	"internal/service/hit":   with("internal/repository", "internal/repository/store"),
	"internal/service/stats": with("internal/repository", "internal/repository/store", "internal/service/hit"),
	"internal/service/admin": with("internal/repository", "internal/repository/store", "internal/service/hit"),
	"internal/service/auth":  with("internal/repository", "internal/repository/store"),

	"internal/repository":                    with("internal/repository/store", "internal/repository/replica"),
	"internal/repository/store":              shared,
	"internal/repository/store/sqlite":       with("internal/repository/store"),
	"internal/repository/replica":            shared,
	"internal/repository/replica/litestream": with("internal/repository/replica"),
	"internal/repository/replica/noop":       with("internal/repository/replica"),

	// base 는 base 안의 패키지만 import 한다. config 는 cmd 와 runner 만 쓴다.
	"internal/base/config": shared,
	"internal/base/model":  {"internal/base/clock"},
	"internal/base/clock":  {},
}

var implementations = []string{
	"internal/repository/store/sqlite",
	"internal/repository/replica/litestream",
	"internal/repository/replica/noop",
}

// confined 는 import 경로의 앞부분마다 그것을 쓸 수 있는 패키지(와 그 아래)이다.
var confined = map[string][]string{
	commonPath + "apps":           {"cmd", "internal/runner", "internal/base/config"},
	commonPath + "dbs":            {"internal/repository/store/sqlite"},
	"modernc.org/sqlite":          {"internal/repository/store/sqlite"},
	"github.com/benbjohnson/":     {"internal/repository/replica/litestream"},
	"cloud.google.com/go/storage": {"internal/repository/replica/litestream"},
	"github.com/labstack/echo/":   {"internal/server"},
}

func under(pkg, dir string) bool { return pkg == dir || strings.HasPrefix(pkg, dir+"/") }

// importViolation 은 pkg(모듈 기준 경로)가 imp 를 import 하는 것이 규칙에 어긋나면 이유를 돌려준다.
func importViolation(pkg, imp string) string {
	for prefix, owners := range confined {
		if strings.HasPrefix(imp, prefix) && !slices.ContainsFunc(owners, func(o string) bool { return under(pkg, o) }) {
			return fmt.Sprintf("%s 는 %v 만 쓸 수 있습니다", imp, owners)
		}
	}
	if imp == "net/http" && under(pkg, "internal/service") {
		return "service 는 net/http 를 import 하지 않습니다"
	}

	target, ok := strings.CutPrefix(imp, modulePath+"/")
	if !ok || !under(target, "internal") {
		return ""
	}
	switch {
	case under(pkg, "cmd"):
		if slices.Contains(implementations, target) && !under(pkg, "cmd/licnt-tool") {
			return "구현 패키지는 runner 와 cmd/licnt-tool 만 import 합니다"
		}
		return ""
	case pkg == "internal/runner":
		return ""
	}
	if !slices.Contains(allowed[pkg], target) {
		return fmt.Sprintf("%s 를 import 할 수 없습니다", target)
	}
	return ""
}

// check 는 root(모듈 디렉터리)의 cmd 와 internal 에서 규칙 위반을 찾는다. 테스트 파일은 보지 않는다.
func check(root string) ([]string, error) {
	var found []string
	fset := token.NewFileSet()
	for _, top := range []string{"cmd", "internal"} {
		err := filepath.WalkDir(filepath.Join(root, top), func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				if os.IsNotExist(err) {
					return nil
				}
				return err
			}
			if d.IsDir() && d.Name() == "testdata" {
				return filepath.SkipDir
			}
			if d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
				return nil
			}
			rel, err := filepath.Rel(root, p)
			if err != nil {
				return err
			}
			rel = filepath.ToSlash(rel)
			pkg := path.Dir(rel)
			file, err := parser.ParseFile(fset, p, nil, 0)
			if err != nil {
				return err
			}
			if _, known := allowed[pkg]; !known && top == "internal" && pkg != "internal/runner" && pkg != "internal/archtest" {
				found = append(found, rel+": 의존 규칙 표(allowed)에 없는 패키지입니다")
			}
			names := map[string]string{} // 파일 안의 이름 → import 경로
			for _, spec := range file.Imports {
				imp, err := strconv.Unquote(spec.Path.Value)
				if err != nil {
					return err
				}
				name := path.Base(imp)
				if spec.Name != nil {
					name = spec.Name.Name
				}
				names[name] = imp
				if why := importViolation(pkg, imp); why != "" {
					found = append(found, rel+": "+why)
				}
			}
			ast.Inspect(file, func(n ast.Node) bool {
				sel, ok := n.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				x, ok := sel.X.(*ast.Ident)
				if !ok {
					return true
				}
				switch {
				case names[x.Name] == "time" && sel.Sel.Name == "Now" &&
					(under(pkg, "internal/server") || under(pkg, "internal/service")):
					found = append(found, rel+": time.Now 대신 base/clock 을 씁니다")
				case names[x.Name] == modulePath+"/internal/repository/store" && sel.Sel.Name == "Store" &&
					under(pkg, "internal/service"):
					found = append(found, rel+": store.Store 는 repository 와 runner 만 다룹니다")
				}
				return true
			})
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return found, nil
}
