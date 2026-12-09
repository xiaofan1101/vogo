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
// 用 RegisterGeneratedRoute 登记路由前缀和处理方法、用 middleware.RegisterPermissionRule 登记权限、用
// middleware.RegisterDeletedDataResource 让回收站接口认它的 :deleted:list|restore|purge，路由启动时遍历
// admin.GeneratedRoutes() 挂到后台分组下。接口契约和权限矩阵按同样的写法读出这些接口和权限，生成模块和手写模块一样进
// 接口文档、权限矩阵和字段权限目录。
var (
	generatedRoutesPattern       = regexp.MustCompile(`\bGeneratedRoutes\(\)`)
	generatedRoutePattern        = regexp.MustCompile(`(?s)RegisterGeneratedRoute\("([^"]+)",(.*?)\)`)
	generatedHandlerPattern      = regexp.MustCompile(`(\w+)\.(\w+)\s*,`)
	generatedPermissionPattern   = regexp.MustCompile(`RegisterPermissionRule\("([A-Z]+)",\s*"([^"]+)",\s*(nil|\[\]string\{[^}]*\}),\s*"([^"]*)",\s*"([^"]*)"\)`)
	generatedDeletedDataPattern  = regexp.MustCompile(`RegisterDeletedDataResource\("([^"]+)"\)`)
	permissionMatrixRoutePattern = regexp.MustCompile(`^([A-Z]+) (/.*)$`)
)

// DeletedDataRouteActions 是回收站接口各认的权限动作，与 middleware 的 deletedDataRouteActions 一致（middleware 的测试核对）：
// 查看和预览认 :deleted:list，恢复、永久删除各认自己的动作。
var DeletedDataRouteActions = map[string]string{
	"GET /admin/deleted-data/list":     "list",
	"POST /admin/deleted-data/preview": "list",
	"POST /admin/deleted-data/restore": "restore",
	"POST /admin/deleted-data/purge":   "purge",
}

// GeneratedModule 是一个生成的控制器里登记的路由绑定、权限规则（写法同 permission.go 解析出的结果）和回收站资源。
type GeneratedModule struct {
	Bindings             []GeneratedBinding
	Permissions          map[string]string
	DeletedDataResources []string
}

// GeneratedBinding 是生成模块的一个处理方法：路由前缀（相对后台分组）、控制器变量和方法名。
type GeneratedBinding struct {
	Prefix     string
	Controller string
	Method     string
}

// ParseGeneratedController 从生成的控制器源码里读出路由绑定、权限规则和回收站资源。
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
	for _, resource := range generatedDeletedDataPattern.FindAllStringSubmatch(source, -1) {
		module.DeletedDataResources = append(module.DeletedDataResources, resource[1])
	}
	return module
}

// generatedModuleFile 是一个生成的控制器文件和读出的内容。
type generatedModuleFile struct {
	name   string
	module GeneratedModule
}

// readGeneratedModules 按文件名顺序读 controllerDir 下全部生成的控制器；登记不出路由的文件报错。
func readGeneratedModules(controllerDir string) ([]generatedModuleFile, error) {
	files, err := filepath.Glob(filepath.Join(controllerDir, "generated_*.go"))
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	var modules []generatedModuleFile
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		raw, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		module := ParseGeneratedController(string(raw))
		if len(module.Bindings) == 0 {
			return nil, fmt.Errorf("generated controller %s registers no routes", filepath.Base(file))
		}
		modules = append(modules, generatedModuleFile{name: filepath.Base(file), module: module})
	}
	return modules, nil
}

// generatedRouteBindings 返回生成模块挂在 generatedPrefix 下的路由绑定。有生成的控制器、路由源码里却没有挂载生成模块的
// 地方时报错。
func generatedRouteBindings(modules []generatedModuleFile, generatedPrefix string) ([]routeBinding, error) {
	var bindings []routeBinding
	for _, file := range modules {
		if generatedPrefix == "" {
			return nil, fmt.Errorf("generated controller %s exists but internal/router never mounts admin.GeneratedRoutes()", file.name)
		}
		for _, binding := range file.module.Bindings {
			bindings = append(bindings, routeBinding{
				Prefix:     joinRoute(generatedPrefix, binding.Prefix),
				Controller: binding.Controller,
				Method:     binding.Method,
			})
		}
	}
	return bindings, nil
}

// permissionRules 返回全部接口的权限：permission.go 里的规则，加上生成模块登记的规则，回收站接口再加上生成模块的
// :deleted:<动作>（与运行时 middleware.RegisterDeletedDataResource 的结果一致）。
func permissionRules(permissionFile string, modules []generatedModuleFile) (map[string]string, error) {
	rules, err := parsePermissionRules(permissionFile)
	if err != nil {
		return nil, err
	}
	for _, file := range modules {
		for key, permission := range file.module.Permissions {
			rules[key] = permission
		}
		for _, resource := range file.module.DeletedDataResources {
			for key, action := range DeletedDataRouteActions {
				code := resource + ":deleted:" + action
				if rules[key] == "" {
					rules[key] = code
					continue
				}
				rules[key] += "," + code
			}
		}
	}
	return rules, nil
}

// PermissionMatrixRow 是权限矩阵的一行：方法、接口路径（不带 /api/v1）和权限。
type PermissionMatrixRow struct {
	Method      string
	Path        string
	Permissions string
}

// PermissionMatrix 返回权限矩阵的全部行（permission.go 的规则和生成模块登记的规则），按路径、方法排序。
func PermissionMatrix(serverRoot string) ([]PermissionMatrixRow, error) {
	modules, err := readGeneratedModules(filepath.Join(serverRoot, "internal", "controller", "admin"))
	if err != nil {
		return nil, err
	}
	rules, err := permissionRules(filepath.Join(serverRoot, "internal", "middleware", "permission.go"), modules)
	if err != nil {
		return nil, err
	}
	rows := make([]PermissionMatrixRow, 0, len(rules))
	for key, permissions := range rules {
		match := permissionMatrixRoutePattern.FindStringSubmatch(key)
		if len(match) != 3 {
			return nil, fmt.Errorf("unexpected permission rule key %q", key)
		}
		rows = append(rows, PermissionMatrixRow{Method: match[1], Path: match[2], Permissions: permissions})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Path == rows[j].Path {
			return rows[i].Method < rows[j].Method
		}
		return rows[i].Path < rows[j].Path
	})
	return rows, nil
}
