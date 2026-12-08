package middleware

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var deletedPermissionCodePattern = regexp.MustCompile(`^(.+):deleted:(list|restore|purge)$`)

// 接口要求的权限码必须在初始化 SQL 里有对应的菜单或按钮，否则除平台超级管理员外无法授予任何角色。
// 回收站权限由初始化 SQL 按资源批量生成，只要资源已登记即可。
func TestRoutePermissionCodesAreSeeded(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("..", "..", "manifest", "sql", "*.sql"))
	if err != nil || len(files) == 0 {
		t.Fatalf("read init sql: %v", err)
	}
	var sql strings.Builder
	for _, file := range files {
		content, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		sql.Write(content)
	}
	seeded := sql.String()
	permissionRulesMu.RLock()
	defer permissionRulesMu.RUnlock()
	for route, rule := range permissionRules {
		for _, code := range append(append([]string{}, rule.codes...), rule.createCode, rule.updateCode) {
			if code == "" || strings.Contains(seeded, "'"+code+"'") {
				continue
			}
			if match := deletedPermissionCodePattern.FindStringSubmatch(code); match != nil && strings.Contains(seeded, "('"+match[1]+"',") {
				continue
			}
			t.Errorf("%s requires %s, which has no seeded menu or button", route, code)
		}
	}
}

// 强制改密页面要先读取个人资料判断是否由企业目录管理密码，这个只读接口不能被强制改密拦截。
func TestForcePasswordChangeAllowsReadingOwnProfile(t *testing.T) {
	if !isForcePasswordChangeExemptRoute("GET", "/admin/user/profile") {
		t.Fatal("GET /admin/user/profile must stay reachable while a password change is required")
	}
}

// 会话版本过期的旧请求只清理自己的在线标记，不能把同账号重新登录的新会话一起踢掉。
func TestStaleSessionVersionRemovesOnlyItsOwnMarker(t *testing.T) {
	source, err := os.ReadFile("permission.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(source)
	start := strings.Index(text, "if !systemsession.SessionVersionsMatch(")
	if start < 0 {
		t.Fatal("AccountGuard session version check not found")
	}
	branch := text[start : start+strings.Index(text[start:], "return\n\t}")]
	if strings.Contains(branch, "CleanupSession(") || !strings.Contains(branch, "RemoveStaleSession(") {
		t.Fatalf("a stale session must remove only its own marker:\n%s", branch)
	}
}
