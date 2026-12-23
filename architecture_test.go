package bookmark_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

const project = "github.com/FleyX/bookmark/"

type layer struct {
	module, role string
}

// Business modules must declare a layer unless explicitly classified below.
func classify(dir string) layer {
	dir = strings.TrimPrefix(dir, "internal/")
	module, rest, _ := strings.Cut(dir, "/")
	switch dir {
	case "api":
		return layer{module, "handler"}
	// Site services expose their public API at the module root.
	case "site", "siteicons":
		return layer{module, "service"}
	case "accounts/remote", "site/remote", "siteicons/remote":
		return layer{module, "remote"}
	case "apperr":
		return layer{module, "shared"}
	case "postgres", "migration":
		return layer{module, "infrastructure"}
	}
	role, _, _ := strings.Cut(rest, "/")
	switch role {
	case "handler", "service", "domain", "repository":
		return layer{module, role}
	}
	return layer{module, "unknown"}
}

var database = regexp.MustCompile(`^(database/sql|github\.com/(jackc/pgx|go-sql-driver/mysql)|modernc\.org/sqlite)(/|$)`)
var pure = regexp.MustCompile(`^(bytes|cmp|context|crypto/(hmac|md5|pbkdf2|sha1|sha256)|encoding|errors|fmt|hash|html|iter|maps|math|net/mail|net/url|net/netip|path|reflect|regexp|slices|sort|strconv|strings|time|unicode)(/|$)`)

func (from layer) permits(to layer) bool {
	if to.role == "shared" {
		return true
	}
	if from.module == to.module && from.role == to.role {
		return true
	}
	switch from.role {
	case "infrastructure":
		return from.module == "migration" && (to.module == "postgres" || to.role == "service")
	case "handler":
		return to.role == "service"
	case "service":
		return to.role == "service" || (from.module == to.module && (to.role == "domain" || to.role == "repository"))
	case "remote":
		return from.module == to.module && to.role == "domain"
	case "repository":
		return to.module == "postgres" || (from.module == to.module && to.role == "domain")
	}
	return false
}

func (from layer) importRule(pkg string) string {
	if (from.role == "handler" || from.role == "service" || from.role == "remote") &&
		(database.MatchString(pkg) || pkg == project+"internal/postgres") {
		return "Handler、Service 和网络适配器禁止访问数据库"
	}
	if (from.role == "service" || from.role == "repository") && (pkg == "net/http" || strings.HasPrefix(pkg, "net/http/")) {
		return "Service 和 Repository 禁止处理 HTTP"
	}
	if !strings.HasPrefix(pkg, project) {
		if (from.role == "domain" || from.role == "shared") && (!pure.MatchString(pkg) || pkg == "path/filepath") {
			return "Domain 和共享错误不能依赖外部设施"
		}
		return ""
	}
	to := classify(strings.TrimPrefix(pkg, project))
	if to.role == "repository" && from.module != to.module {
		return "禁止跨模块访问 Repository"
	}
	if !from.permits(to) {
		return "非法依赖方向 " + from.role + " -> " + to.role
	}
	return ""
}

// Match SQL statements, including raw strings and fragments split before
// their arguments. HTTP route keys such as "DELETE /user" are not SQL.
var statement = regexp.MustCompile(`(?i)^\s*(select\b|insert\s+into\b|update\s+\S+\s+set\b|delete\s+from\b|with\s+\S+\s+as\b|merge\s+into\b|truncate\b|(create|alter|drop)\s+(table|index|schema|view)\b)`)
var dbMethod = regexp.MustCompile(`^(Exec|QueryRow|BeginTx|CopyFrom|SendBatch|QueryContext|ExecContext|QueryRowContext|PrepareContext)$`)

// Query and Prepare are also common business method names. Restrict those
// matches to database receivers, so URL.Query and service.Query remain legal.
func databaseAccess(sel *ast.SelectorExpr) bool {
	if sel.Sel.Name == "DB" || dbMethod.MatchString(sel.Sel.Name) {
		return true
	}
	switch sel.Sel.Name {
	case "Query", "Prepare", "Begin", "Commit", "Rollback", "Acquire", "Ping":
		var receiver string
		switch x := sel.X.(type) {
		case *ast.Ident:
			receiver = x.Name
		case *ast.SelectorExpr:
			receiver = x.Sel.Name
		}
		switch strings.ToLower(receiver) {
		case "db", "conn", "tx", "pool", "database":
			return true
		}
	}
	return false
}

func checkFile(name string, src any) ([]string, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, name, src, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	from := classify(path.Dir(name))
	var issues []string
	report := func(n ast.Node, rule string) {
		issues = append(issues, fmt.Sprintf("%s: %s", fset.Position(n.Pos()), rule))
	}
	if from.role == "unknown" {
		report(file, "新增业务包必须放入 handler、service、domain 或 repository")
	}
	for _, imp := range file.Imports {
		pkg, _ := strconv.Unquote(imp.Path.Value)
		if rule := from.importRule(pkg); rule != "" {
			report(imp, rule+" ("+pkg+")")
		}
	}
	switch from.role {
	case "handler", "service", "domain", "remote":
		ast.Inspect(file, func(n ast.Node) bool {
			switch v := n.(type) {
			case *ast.BasicLit:
				if v.Kind == token.STRING {
					value, _ := strconv.Unquote(v.Value)
					if statement.MatchString(value) {
						report(v, from.role+" 禁止编写 SQL")
					}
				}
			case *ast.SelectorExpr:
				if databaseAccess(v) {
					report(v, from.role+" 禁止访问数据库")
				}
			}
			return true
		})
	}
	return issues, nil
}

func TestArchitecture(t *testing.T) {
	err := filepath.WalkDir("internal", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && entry.Name() == "testdata" {
			return filepath.SkipDir
		}
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			return nil
		}
		issues, err := checkFile(filepath.ToSlash(name), nil)
		for _, issue := range issues {
			t.Error(issue)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestBusinessModulesRequireLayers(t *testing.T) {
	for _, module := range []string{"accounts", "bookmarks", "sync"} {
		name := "internal/" + module + "/example.go"
		if got, err := checkFile(name, "package "+module); err != nil || len(got) != 1 || !strings.Contains(got[0], name+":1:1: 新增业务包") {
			t.Fatalf("unexpected flat module: %v, %v", got, err)
		}
	}
}

func TestArchitectureExamples(t *testing.T) {
	if rule := classify("internal/oldmodule").importRule(project + "internal/tree/repository"); !strings.Contains(rule, "跨模块访问 Repository") {
		t.Errorf("unclassified module accessed another module's repository: %s", rule)
	}

	if got, err := checkFile("internal/newmodule/file.go", "package newmodule"); err != nil || len(got) != 1 ||
		!strings.Contains(got[0], "internal/newmodule/file.go:1:1: 新增业务包") {
		t.Fatalf("unclassified module: %v, %v", got, err)
	}

	for _, tc := range []struct{ dir, source, want string }{
		{"tree/handler", `import "github.com/FleyX/bookmark/internal/tree/service"`, ""},
		{"tree/handler", "func f(){ r.URL.Query(); service.Query(ctx) }", ""},
		{"tree/handler", "func f(){ h.pool.Query(ctx, q) }", "禁止访问数据库"},
		{"tree/service", `import "github.com/FleyX/bookmark/internal/sync/service"; func f(){ service.Prune() }`, ""},
		{"tree/service", `import "github.com/FleyX/bookmark/internal/tree/repository"`, ""},
		{"site", `import "net/http"`, "禁止处理 HTTP"},
		{"siteicons", `const q = "SELECT 1"`, "禁止编写 SQL"},
		{"bookmarks/service", `import "github.com/FleyX/bookmark/internal/siteicons"`, ""},
		{"siteicons/remote", `import "net/http"`, ""},
		{"site/remote", `import "github.com/jackc/pgx/v5"`, "禁止访问数据库"},
		{"tree/domain", `import "strings"`, ""},
		{"sync/domain", `import "crypto/sha256"`, ""},
		{"sync/domain", `import "crypto/rand"`, "Domain"},
		{"tree/domain", `import "net/netip"`, ""},
		{"tree/domain", `import "net"`, "Domain"},
		{"tree/domain", `import "github.com/FleyX/bookmark/internal/apperr"`, ""},
		{"tree/repository", `import "github.com/FleyX/bookmark/internal/postgres"`, ""},
		{"tree/repository", `import "github.com/FleyX/bookmark/internal/tree/domain"; const q = "SELECT 1"`, ""},
		{"postgres", `import "github.com/jackc/pgx/v5"; func f(){ tx.Exec(ctx, "SELECT 1") }`, ""},
		{"migration", `import "github.com/FleyX/bookmark/internal/postgres"`, ""},
		{"migration", `import "github.com/FleyX/bookmark/internal/bookmarks/service"`, ""},
		{"migration", `import "github.com/FleyX/bookmark/internal/sync/service"`, ""},
		{"migration", `import "github.com/FleyX/bookmark/internal/sync/domain"`, "非法依赖方向"},
		{"migration", `import "github.com/FleyX/bookmark/internal/bookmarks/repository"`, "跨模块访问 Repository"},
		{"migration", `import "database/sql"; func f(){ db.Exec("INSERT INTO t VALUES (1)") }`, ""},
		{"api", `import alias "github.com/jackc/pgx/v5/pgxpool"`, "禁止访问数据库"},
		{"tree/handler", "func f(){ h.Accounts.DB.QueryRow(ctx, q) }", "禁止访问数据库"},
		{"tree/handler", `import "github.com/FleyX/bookmark/internal/tree/repository"`, "非法依赖方向"},
		{"bookmarks/service", "const q = `\n  sElEcT 1`", "禁止编写 SQL"},
		{"tree/service", `import "net/http"`, "禁止处理 HTTP"},
		{"tree/domain", `import "os"`, "Domain"},
		{"tree/domain", `import "net/http"`, "Domain"},
		{"tree/domain", `import "github.com/FleyX/bookmark/internal/postgres"`, "非法依赖方向"},
		{"sync/service", `import "github.com/FleyX/bookmark/internal/tree/repository/sql"`, "跨模块访问 Repository"},
		{"tree/repository", `import "github.com/FleyX/bookmark/internal/tree/service"`, "非法依赖方向"},
		{"tree/service", `import "github.com/FleyX/bookmark/internal/tree/handler"`, "非法依赖方向"},
		{"tree/service", `import "github.com/FleyX/bookmark/internal/sync/domain"`, "非法依赖方向"},
		{"accounts/remote", `import "net/http"; import "net/smtp"; import "github.com/FleyX/bookmark/internal/accounts/domain"`, ""},
		{"accounts/remote", `import "github.com/FleyX/bookmark/internal/accounts/service"`, "非法依赖方向"},
		{"accounts/remote", `import "github.com/FleyX/bookmark/internal/accounts/repository"`, "非法依赖方向"},
		{"accounts/remote", `import "github.com/jackc/pgx/v5"`, "禁止访问数据库"},
		{"accounts/remote", `const q = "SELECT 1"`, "禁止编写 SQL"},
		{"accounts/service", `import "github.com/FleyX/bookmark/internal/accounts/remote"`, "非法依赖方向"},
		{"accounts/handler", `import "github.com/FleyX/bookmark/internal/accounts/remote"`, "非法依赖方向"},
		{"accounts/domain", `import "crypto/rand"`, "Domain"},
		{"accounts/domain", `import "net/smtp"`, "Domain"},
		{"accounts/domain", `import "crypto/pbkdf2"; import "net/mail"`, ""},
		{"accounts/service", `import "github.com/FleyX/bookmark/internal/tree/repository"`, "跨模块访问 Repository"},
	} {
		name := "internal/" + tc.dir + "/example.go"
		got, err := checkFile(name, "package example\n"+tc.source)
		if err != nil {
			t.Fatal(err)
		}
		if tc.want == "" && len(got) != 0 || tc.want != "" && (len(got) == 0 ||
			!strings.Contains(got[0], tc.want) || !strings.HasPrefix(got[0], name+":2:")) {
			t.Errorf("%s %s: want %q, got %v", tc.dir, tc.source, tc.want, got)
		}
	}
}
