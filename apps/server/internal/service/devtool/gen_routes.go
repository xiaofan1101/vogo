package devtool

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/format"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"vogo/internal/service/devtool/generator"
)

const goFrameInterfaceHeader = "// =================================================================================\n// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.\n"

func generatedRouterPath(root string) string {
	return filepath.Join(root, "internal", "router", "admin", "generated.go")
}

// 复用字段目录的生成模块清单，预览和执行都把本次资源计入；同名表用模块名区分。
func renderGeneratedRoutes(path string, data generator.TplData) ([]byte, error) {
	if _, err := os.Stat(path); err == nil {
		if err := ensureGeneratedFileOverwritable(path, "apps/server/internal/router/admin/generated.go"); err != nil {
			return nil, err
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	raw, err := os.ReadFile(fieldCatalogRegistryPath(generatorServerRoot()))
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	resources := map[string]json.RawMessage{}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &resources); err != nil {
			return nil, err
		}
	}
	resources[data.Resource] = nil
	var paths []string
	for resource := range resources {
		module, table, ok := strings.Cut(resource, ":")
		table = strings.ReplaceAll(table, "-", "_")
		if !ok || generator.ResourceCode(module, table) != resource {
			return nil, newGenParamError("devtool.table_name_rule")
		}
		if err := validateGenNames(module, table); err != nil {
			return nil, err
		}
		paths = append(paths, module+"/"+table)
	}
	return generatedRouteSource(paths)
}

func generatedRouteSource(paths []string) ([]byte, error) {
	sort.Strings(paths)
	var out bytes.Buffer
	fmt.Fprintln(&out, generatedFileMarkerGo)
	fmt.Fprintln(&out, "\npackage admin\n\nimport (\n\"github.com/gogf/gf/v2/net/ghttp\"")
	if len(paths) > 0 {
		fmt.Fprintln(&out)
	}
	for _, p := range paths {
		fmt.Fprintf(&out, "%s %q\n", strings.ReplaceAll(p, "/", "_"), "vogo/internal/controller/admin/"+p)
	}
	fmt.Fprintln(&out, ")\n\nfunc generatedRoutes(group *ghttp.RouterGroup) {")
	for _, p := range paths {
		fmt.Fprintf(&out, "group.Group(%q,func(group *ghttp.RouterGroup){group.Bind(%s.NewV1())})\n", "/"+p, strings.ReplaceAll(p, "/", "_"))
	}
	fmt.Fprintln(&out, "}")
	return format.Source(out.Bytes())
}
