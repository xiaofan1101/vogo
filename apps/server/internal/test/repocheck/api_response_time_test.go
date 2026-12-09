package repocheck

import (
	"encoding/json"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"vogo/hack/contract"
)

// gtimeSchemaFormat 是接口契约给 gtime.Time 字段生成的 OpenAPI 格式（hack/contract 的 schemaForExpr）。
const gtimeSchemaFormat = "date-time"

// 接口返回给前端显示的时间统一是 UTC 的 RFC 3339 字符串（utility/viewtime 的 Format）：*gtime.Time 序列化成不带时区的
// "2006-01-02 15:04:05"，时区随值本身，浏览器只能按本地时间理解。请求结构仍用 *gtime.Time 解析带偏移的时间，不在检查范围内。
// 哪些结构是响应与接口契约相同：路由绑定的控制器方法的第一个返回值，及其引用到的结构。
func TestAPIResponsesHaveNoGTimeFields(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	spec, err := contract.Generate(root)
	if err != nil {
		t.Fatalf("generate API contract: %v", err)
	}
	raw, err := contract.RenderOpenAPI(spec)
	if err != nil {
		t.Fatalf("render OpenAPI: %v", err)
	}
	var document struct {
		Components struct {
			Schemas map[string]any `json:"schemas"`
		} `json:"components"`
		Paths map[string]map[string]struct {
			Responses map[string]any `json:"responses"`
		} `json:"paths"`
	}
	if err := json.Unmarshal(raw, &document); err != nil {
		t.Fatalf("decode OpenAPI: %v", err)
	}
	if len(document.Paths) == 0 {
		t.Fatal("API contract has no paths; the check would pass vacuously")
	}
	walker := responseTimeWalker{schemas: document.Components.Schemas, visited: map[string]bool{}}
	for path, operations := range document.Paths {
		for method, operation := range operations {
			walker.walk(operation.Responses, strings.ToUpper(method)+" "+path)
		}
	}
	sort.Strings(walker.found)
	for _, field := range walker.found {
		t.Errorf("response field %s is a gtime.Time; return a string formatted by viewtime.Format (UTC RFC 3339)", field)
	}
}

// responseTimeWalker 沿响应结构（含 $ref 引用的结构）查找 gtime 字段，记录「结构名.字段名」。
type responseTimeWalker struct {
	schemas map[string]any
	visited map[string]bool
	found   []string
}

func (w *responseTimeWalker) walk(node any, location string) {
	switch value := node.(type) {
	case []any:
		for _, item := range value {
			w.walk(item, location)
		}
	case map[string]any:
		if ref, ok := value["$ref"].(string); ok {
			name := strings.TrimPrefix(ref, "#/components/schemas/")
			if !w.visited[name] {
				w.visited[name] = true
				w.walk(w.schemas[name], name)
			}
			return
		}
		if value["format"] == gtimeSchemaFormat {
			w.found = append(w.found, location)
		}
		for key, child := range value {
			properties, isProperties := child.(map[string]any)
			if key != "properties" || !isProperties {
				w.walk(child, location)
				continue
			}
			for name, property := range properties {
				w.walk(property, location+"."+name)
			}
		}
	}
}
