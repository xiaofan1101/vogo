package contract

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// 路由注册分散在 internal/router 及其子包里：routes.go 的 Bind 是入口，拆出去的
// func Xxx(group *ghttp.RouterGroup) 在所属分组里以单独一行 Xxx(group) 或 pkg.Xxx(group) 调用。
// 生成接口契约前把这些调用原地展开成一份源码，前缀仍按分组的嵌套层级推算。
var (
	routePackagePattern = regexp.MustCompile(`(?m)^package (\w+)$`)
	routeFuncPattern    = regexp.MustCompile(`(?ms)^func (\w+)\(group \*ghttp\.RouterGroup\) \{\n(.*?)^\}`)
	routeCallPattern    = regexp.MustCompile(`^\s*(?:(\w+)\.)?(\w+)\(group\)$`)
)

const maxRouteFuncDepth = 8

// routeFunc 是一个路由函数的函数体及其所在的包，展开函数体里不带包名的调用时按这个包查找。
type routeFunc struct {
	pkg  string
	body string
}

// expandRouterSource 返回 routes.go 展开全部路由函数调用后的源码行。
func expandRouterSource(routerDir string) ([]string, error) {
	funcs, err := readRouteFuncs(routerDir)
	if err != nil {
		return nil, err
	}
	entry, err := os.ReadFile(filepath.Join(routerDir, "routes.go"))
	if err != nil {
		return nil, err
	}
	used := map[string]bool{}
	lines, err := expandRouteLines(strings.Split(string(entry), "\n"), "router", funcs, used, 0)
	if err != nil {
		return nil, err
	}
	var unused []string
	for key := range funcs {
		if !used[key] {
			unused = append(unused, key)
		}
	}
	if len(unused) > 0 {
		sort.Strings(unused)
		return nil, fmt.Errorf("route functions are never called from routes.go: %s", strings.Join(unused, ", "))
	}
	return lines, nil
}

// readRouteFuncs 读取 routerDir 及其子目录里的路由函数，键为“包名.函数名”。
func readRouteFuncs(routerDir string) (map[string]routeFunc, error) {
	funcs := map[string]routeFunc{}
	err := filepath.WalkDir(routerDir, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil || entry.IsDir() || filepath.Ext(path) != ".go" || strings.HasSuffix(path, "_test.go") {
			return walkErr
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		pkg := routePackagePattern.FindStringSubmatch(string(raw))
		if len(pkg) != 2 {
			return fmt.Errorf("%s has no package clause", path)
		}
		for _, match := range routeFuncPattern.FindAllStringSubmatch(string(raw), -1) {
			key := pkg[1] + "." + match[1]
			if _, duplicate := funcs[key]; duplicate {
				return fmt.Errorf("route function %s is defined twice", key)
			}
			funcs[key] = routeFunc{pkg: pkg[1], body: match[2]}
		}
		return nil
	})
	return funcs, err
}

func expandRouteLines(lines []string, pkg string, funcs map[string]routeFunc, used map[string]bool, depth int) ([]string, error) {
	if depth > maxRouteFuncDepth {
		return nil, fmt.Errorf("route functions nest deeper than %d calls", maxRouteFuncDepth)
	}
	var result []string
	for _, line := range lines {
		match := routeCallPattern.FindStringSubmatch(line)
		if len(match) != 3 {
			result = append(result, line)
			continue
		}
		calleePkg := match[1]
		if calleePkg == "" {
			calleePkg = pkg
		}
		key := calleePkg + "." + match[2]
		callee, isRouteFunc := funcs[key]
		if !isRouteFunc {
			result = append(result, line)
			continue
		}
		used[key] = true
		expanded, err := expandRouteLines(strings.Split(strings.TrimSuffix(callee.body, "\n"), "\n"), callee.pkg, funcs, used, depth+1)
		if err != nil {
			return nil, err
		}
		result = append(result, expanded...)
	}
	return result, nil
}
