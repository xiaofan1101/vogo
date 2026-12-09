package contract

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// 代码生成器生成的模块不在 internal/router 里写 group.Bind：生成的控制器（controller/admin/generated_*.go）在 init 里
// 用 RegisterGeneratedRoute 登记路由前缀和处理方法、用 middleware.RegisterPermissionRule 登记权限，路由启动时遍历
// admin.GeneratedRoutes() 挂到后台分组下。接口契约按同样的写法读出这些接口，生成模块和手写模块一样进接口文档和字段权限目录。
var (
	generatedRoutesPattern     = regexp.MustCompile(`\bGeneratedRoutes\(\)`)
	generatedRoutePattern      = regexp.MustCompile(`(?s)RegisterGeneratedRoute\("([^"]+)",(.*?)\)`)
	generatedHandlerPattern    = regexp.MustCompile(`(\w+)\.(\w+)\s*,`)
	generatedPermissionPattern = regexp.MustCompile(`RegisterPermissionRule\("([A-Z]+)",\s*"([^"]+)",\s*(nil|\[\]string\{[^}]*\}),\s*"([^"]*)",\s*"([^"]*)"\)`)
)

// GeneratedModule 是一个生成的控制器里登记的路由绑定和权限规则（权限的写法同 permission.go 解析出的结果）。
type GeneratedModule struct {
	Bindings    []GeneratedBinding
	Permissions map[string]string
}

// GeneratedBinding 是生成模块的一个处理方法：路由前缀（相对后台分组）、控制器变量和方法名。
type GeneratedBinding struct {
	Prefix     string
	Controller string
	Method     string
}

// ParseGeneratedController 从生成的控制器源码里读出路由绑定和权限规则。
func ParseGeneratedController(source string) GeneratedModule {
	module := GeneratedModule{Permissions: map[string]string{}}
	for _, route := range generatedRoutePattern.FindAllStringSubmatch(source, -1) {
		for _, handler := range generatedHandlerPattern.FindAllStringSubmatch(route[2]+",", -1) {
			module.Bindings = append(module.Bindings, GeneratedBinding{Prefix: route[1], Controller: handler[1], Method: handler[2]})
		}
	}
	for _, rule := range generatedPermissionPattern.FindAllStringSubmatch(source, -1) {
		body := fmt.Sprintf(`createCode: %q, updateCode: %q`, rule[4], rule[5])
		if rule[3] != "nil" {
			body = "codes: " + rule[3]
		}
		module.Permissions[rule[1]+" "+normalizeRoutePath(rule[2])] = parsePermissionBody(body)
	}
	return module
}

// parseGeneratedModules 读 controllerDir 下全部生成的控制器，返回挂在 generatedPrefix 下的路由绑定和权限规则。
// 有生成的控制器、路由源码里却没有挂载生成模块的地方时报错。
func parseGeneratedModules(controllerDir, generatedPrefix string) ([]routeBinding, map[string]string, error) {
	files, err := filepath.Glob(filepath.Join(controllerDir, "generated_*.go"))
	if err != nil {
		return nil, nil, err
	}
	sort.Strings(files)
	var bindings []routeBinding
	permissions := map[string]string{}
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		raw, err := os.ReadFile(file)
		if err != nil {
			return nil, nil, err
		}
		module := ParseGeneratedController(string(raw))
		if len(module.Bindings) == 0 {
			return nil, nil, fmt.Errorf("generated controller %s registers no routes", filepath.Base(file))
		}
		if generatedPrefix == "" {
			return nil, nil, fmt.Errorf("generated controller %s exists but internal/router never mounts admin.GeneratedRoutes()", filepath.Base(file))
		}
		for _, binding := range module.Bindings {
			bindings = append(bindings, routeBinding{
				Prefix:     joinRoute(generatedPrefix, binding.Prefix),
				Controller: binding.Controller,
				Method:     binding.Method,
			})
		}
		for key, permission := range module.Permissions {
			permissions[key] = permission
		}
	}
	return bindings, permissions, nil
}
