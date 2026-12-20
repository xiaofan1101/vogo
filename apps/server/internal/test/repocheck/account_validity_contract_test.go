package repocheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAccountValidityCoversAuthenticationAndSessionLifecycle(t *testing.T) {
	authSource := readAccountValiditySource(t, "../../service/system/auth/auth.go")
	userSource := readPackageSource(t, "../../service/system/user")
	middlewareSource := readPackageSource(t, "../../middleware")
	cmdSource := readAccountValiditySource(t, "../../router/admin/admin.go")

	if !strings.Contains(authSource, "AccountEffectiveStatusAt(") {
		t.Fatal("login must enforce account validity")
	}
	for _, snippet := range []string{"ValidateAccountValidityWindow", "ValidFrom", "ValidUntil"} {
		if !strings.Contains(userSource, snippet) {
			t.Fatalf("user lifecycle is missing %q", snippet)
		}
	}
	for _, snippet := range []string{"generateAccessToken", "capAccountLifetimeSeconds", "validUntil", "SessionMaxAge"} {
		if !strings.Contains(authSource, snippet) {
			t.Fatalf("authentication must cap the token and online-session lifetime by account validity: missing %q", snippet)
		}
	}
	if !strings.Contains(middlewareSource, "func AccountGuard") ||
		!strings.Contains(middlewareSource, "AccountEffectiveStatusAt(") ||
		!strings.Contains(middlewareSource, "SessionVersionsMatch(") {
		t.Fatal("authenticated requests must enforce current account validity and database session version")
	}
	if !strings.Contains(cmdSource, "middleware.AccountGuard") {
		t.Fatal("account guard must be registered in the admin middleware chain")
	}
	authIndex := strings.Index(cmdSource, "group.Middleware(middleware.AdminAuth)")
	guardIndex := strings.Index(cmdSource, "group.Middleware(middleware.AccountGuard)")
	permissionIndex := strings.Index(cmdSource, "group.Middleware(middleware.Permission)")
	if authIndex < 0 || guardIndex < authIndex || permissionIndex < guardIndex {
		t.Fatal("all protected admin routes must validate the database session version before permission checks")
	}
}

func TestRoleValidityCoversPermissionAndManagementLifecycle(t *testing.T) {
	roleSource := readAccountValiditySource(t, "../../service/system/role/role.go")
	accessCodeSource := readAccountValiditySource(t, "../../service/system/access/access_code.go")

	for _, snippet := range []string{"ValidateRoleValidityWindow", "ValidFrom", "ValidUntil"} {
		if !strings.Contains(roleSource, snippet) {
			t.Fatalf("role management lifecycle is missing %q", snippet)
		}
	}
	for _, snippet := range []string{
		"(r.valid_from IS NULL OR r.valid_from <= NOW())",
		"(r.valid_until IS NULL OR r.valid_until >= NOW())",
	} {
		if !strings.Contains(accessCodeSource, snippet) {
			t.Fatalf("role permission lifecycle is missing %q", snippet)
		}
	}
}

func TestManagementContractsDoNotExposeDerivedEffectiveStatus(t *testing.T) {
	for name, path := range map[string]string{
		"user API":          "../../../api/admin/system/user/v1",
		"role API":          "../../../api/admin/system/role/v1",
		"management model":  "../../model",
		"bulk export model": "../../model/bulk_data.go",
		"user mapping":      "../../controller/admin/system/user",
		"role mapping":      "../../controller/admin/system/role",
		"user service":      "../../service/system/user",
		"role service":      "../../service/system/role/role.go",
		"export task":       "../../service/system/exporttask",
	} {
		source := readSourceOrPackage(t, path)
		for _, forbidden := range []string{"effectiveStatus", "EffectiveStatus", "effective_status"} {
			if strings.Contains(source, forbidden) {
				t.Fatalf("%s still exposes derived effective status through %q", name, forbidden)
			}
		}
	}

	for name, path := range map[string]string{
		"public schema":   "../../../manifest/sql/public.sql",
		"shared schema":   "../../../manifest/sql/shared.sql",
		"runtime OpenAPI": "../../router/admin-openapi.json",
	} {
		source := readAccountValiditySource(t, path)
		for _, forbidden := range []string{"effectiveStatus", "effective_status"} {
			if strings.Contains(source, forbidden) {
				t.Fatalf("%s still contains derived effective status through %q", name, forbidden)
			}
		}
	}
}

func readAccountValiditySource(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

// readPackageSource 读一个包里全部非测试 Go 文件：函数在包内按主题分文件，检查不依赖它落在哪个文件。
func readPackageSource(t *testing.T, dir string) string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	var source strings.Builder
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		source.WriteString(readAccountValiditySource(t, path))
		source.WriteString("\n")
	}
	if source.Len() == 0 {
		t.Fatalf("no Go source in %s", dir)
	}
	return source.String()
}

// readDeclaringFile 在包里找到声明 name 函数的那个文件并返回其内容，供需要按单个文件解析的检查使用。
func readDeclaringFile(t *testing.T, dir, name string) string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		if source := readAccountValiditySource(t, path); strings.Contains(source, "\nfunc "+name+"(") {
			return source
		}
	}
	t.Fatalf("function %s not found in %s", name, dir)
	return ""
}

// readSourceOrPackage 读一个文件，或一个目录下的整个包。
func readSourceOrPackage(t *testing.T, path string) string {
	t.Helper()
	if strings.HasSuffix(path, ".go") {
		return readAccountValiditySource(t, path)
	}
	return readPackageSource(t, path)
}
