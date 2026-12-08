package admin

import (
	"regexp"
	"strings"
	"testing"
)

// routeGroupBodies 返回 路由源码中所有指定前缀路由组的源码；同一前缀可以拆成多个组以使用不同中间件。
func routeGroupBodies(t *testing.T, source, prefix string) []string {
	t.Helper()
	var bodies []string
	pattern := regexp.MustCompile(`group\.Group\("` + regexp.QuoteMeta(prefix) + `", func\(group \*ghttp\.RouterGroup\) \{`)
	for _, match := range pattern.FindAllStringIndex(source, -1) {
		depth := 1
		for i := match[1]; i < len(source) && depth > 0; i++ {
			switch source[i] {
			case '{':
				depth++
			case '}':
				depth--
				if depth == 0 {
					bodies = append(bodies, source[match[1]:i])
				}
			}
		}
	}
	if len(bodies) == 0 {
		t.Fatalf("route group %s not found", prefix)
	}
	return bodies
}

// routeGroupBinding 返回绑定了指定控制器方法的路由组源码。
func routeGroupBinding(t *testing.T, source, prefix, handler string) string {
	t.Helper()
	for _, body := range routeGroupBodies(t, source, prefix) {
		if strings.Contains(body, handler) {
			return body
		}
	}
	t.Fatalf("%s is not bound under %s", handler, prefix)
	return ""
}

func TestPlatformOnlySystemRoutes(t *testing.T) {
	raw, err := readAdminSource()
	if err != nil {
		t.Fatal(err)
	}
	source := string(raw)
	const platformOnly = "group.Middleware(middleware.PlatformOnly)"
	for prefix, handlers := range map[string][]string{
		"/cron": {"monitor.Cron.List", "monitor.Cron.Edit", "monitor.Cron.RunNow", "monitor.Cron.LogClear"},
		"/menu": {"system.Menu.List", "system.Menu.Edit", "system.Menu.Delete", "system.Menu.SetStatus"},
	} {
		for _, handler := range handlers {
			if !strings.Contains(routeGroupBinding(t, source, prefix, handler), platformOnly) {
				t.Fatalf("%s must be platform only", handler)
			}
		}
	}
	if strings.Contains(routeGroupBinding(t, source, "/menu", "system.Menu.GetAllMenus"), platformOnly) {
		t.Fatal("every tenant must still load its own menu tree")
	}
}
