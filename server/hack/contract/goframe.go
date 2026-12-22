package contract

import (
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"sync"

	"vogo/internal/middleware"
	"vogo/internal/router"

	"github.com/gogf/gf/v2/frame/g"
)

// 同一个进程的路由在启动时已确定。多项契约检查共用一次启动，避免重复注册。
var generate = sync.OnceValues(generateBoundRoutes)

// Generate 根据正式绑定的路由与 GoFrame 内置 OpenAPI 生成项目契约。
func Generate() (Spec, error) { return generate() }

type document struct {
	Paths      map[string]map[string]map[string]any
	Components struct{ Schemas map[string]map[string]any }
}

func generateBoundRoutes() (Spec, error) {
	s := g.Server("contract")
	s.SetAddr("127.0.0.1:0")
	s.SetDumpRouterMap(false)
	s.SetLogStdout(false)
	s.SetOpenApiPath("/contract/openapi.json")
	router.Bind(s)
	if err := s.Start(); err != nil {
		return Spec{}, err
	}
	defer s.Shutdown()
	raw, err := json.Marshal(s.GetOpenApi())
	if err != nil {
		return Spec{}, err
	}
	var doc document
	if err = json.Unmarshal(raw, &doc); err != nil {
		return Spec{}, err
	}
	rules := middleware.PermissionRules()
	result := Spec{Schemas: make(map[string]any)}
	c := components{native: doc.Components.Schemas, schemas: result.Schemas}
	for _, r := range s.GetRoutes() {
		if !r.Handler.Info.IsStrictRoute {
			continue
		}
		op := doc.Paths[r.Route][strings.ToLower(r.Method)]
		if op == nil {
			return Spec{}, fmt.Errorf("GoFrame 未生成 %s %s", r.Method, r.Route)
		}
		fn := r.Handler.Info.Value.Type()
		req, res := fn.In(1).Elem(), fn.Out(0)
		if res.Kind() == reflect.Pointer {
			res = res.Elem()
		}
		fields := c.register(req)
		c.register(res)
		var mime, auth string
		if meta, ok := req.FieldByName("Meta"); ok {
			mime, auth = meta.Tag.Get("mime"), meta.Tag.Get("auth")
		}
		summary, _ := op["summary"].(string)
		op["summary"] = summary
		delete(op, "description")
		name := strings.TrimSuffix(req.Name(), "Req")
		prefix := strings.TrimSuffix(strings.TrimPrefix(req.PkgPath(), "vogo/api/"), "/v1")
		prefix = strings.TrimPrefix(prefix, "admin/")
		id := strings.ReplaceAll(prefix, "/", ".") + "." + name
		result.Endpoints = append(result.Endpoints, Endpoint{Method: r.Method, Path: r.Route, Request: req.Name(), Response: res.Name(), Summary: summary, OperationId: id,
			Permission: permissionFor(rules, r.Method, r.Route), Auth: auth, operation: op, requestSchema: componentName(req), responseSchema: componentName(res), requestFields: fields, requestMime: mime})
	}
	if unmatched := unmatchedPermissionRules(rules, result.Endpoints); len(unmatched) > 0 {
		return Spec{}, fmt.Errorf("权限规则没有匹配的路由 %s", strings.Join(unmatched, ", "))
	}
	sort.Slice(result.Endpoints, func(i, j int) bool {
		a, b := result.Endpoints[i], result.Endpoints[j]
		if a.Path == b.Path {
			return a.Method < b.Method
		}
		return a.Path < b.Path
	})
	return result, nil
}

type components struct {
	native  map[string]map[string]any
	schemas map[string]any
}

func componentName(t reflect.Type) string {
	return strings.ReplaceAll(t.PkgPath(), "/", ".") + "." + t.Name()
}

// GoFrame 展开匿名字段。按相同顺序补足 JSON 字符串编码、可空值、文件、
// 字段位置及 foreach 等规则，保留内置生成的组件名、引用关系和说明。
func (c components) register(t reflect.Type) []schemaField {
	name := componentName(t)
	if c.schemas[name] != nil {
		return nil
	}
	schema := c.native[name]
	if t.Kind() != reflect.Struct {
		c.schemas[name] = c.correct(schema, t)
		return nil
	}
	if schema == nil {
		schema = map[string]any{"type": "object"}
	}
	c.schemas[name] = schema
	props, _ := schema["properties"].(map[string]any)
	if props == nil {
		props = map[string]any{}
		schema["properties"] = props
	}
	var fields []schemaField
	var required []string
	for _, f := range reflect.VisibleFields(t) {
		if f.Anonymous || !f.IsExported() {
			continue
		}
		parts := strings.Split(f.Tag.Get("json"), ",")
		k := parts[0]
		if k == "-" {
			continue
		}
		if k == "" {
			k = lowerFirst(f.Name)
		}
		native, _ := props[k].(map[string]any)
		field := c.correct(native, f.Type)
		if hasTagOption(parts, "string") {
			field = map[string]any{"type": "string"}
			if f.Type.Kind() == reflect.Pointer {
				field["nullable"] = true
			}
		}
		if f.Tag.Get("type") == "file" {
			field = map[string]any{"type": "string", "format": "binary"}
		}
		// between 是服务端校验，项目契约只发布显式 min、max。
		if strings.Contains(f.Tag.Get("v"), "between:") {
			delete(field, "minimum")
			delete(field, "maximum")
		}
		applyFieldTags(field, f.Tag)
		props[k] = field
		must := validationRequired(f.Tag.Get("v"))
		if must {
			required = append(required, k)
		}
		fields = append(fields, schemaField{Name: k, In: f.Tag.Get("in"), Required: must, Schema: field})
	}
	if len(required) > 0 {
		sort.Strings(required)
		schema["required"] = required
	}
	return fields
}

func (c components) correct(raw map[string]any, t reflect.Type) map[string]any {
	if t.Kind() == reflect.Pointer {
		field := c.correct(raw, t.Elem())
		if field["$ref"] != nil {
			field = map[string]any{"allOf": []any{field}}
		}
		field["nullable"] = true
		return field
	}
	switch t.Kind() {
	case reflect.Struct:
		switch t.String() {
		case "gtime.Time":
			return map[string]any{"type": "string", "format": "date-time"}
		case "ghttp.UploadFile":
			return map[string]any{"type": "string", "format": "binary"}
		case "gjson.Json":
			return map[string]any{"type": "object", "additionalProperties": true}
		}
		c.register(t)
		return map[string]any{"$ref": "#/components/schemas/" + componentName(t)}
	case reflect.Slice, reflect.Array:
		item, _ := raw["items"].(map[string]any)
		return map[string]any{"type": "array", "items": c.correct(item, t.Elem())}
	case reflect.Map, reflect.Interface:
		var extra any = true
		if t.Kind() == reflect.Map && t.Elem().Kind() != reflect.Interface {
			extra = c.correct(nil, t.Elem())
		}
		return map[string]any{"type": "object", "additionalProperties": extra}
	}
	field := cloneSchema(raw)
	// GoFrame 的 int、float64 等格式是 Go 类型名，改为 OpenAPI 格式。
	delete(field, "format")
	if field["description"] == "" {
		delete(field, "description")
	}
	switch t.Kind() {
	case reflect.Bool:
		field["type"] = "boolean"
	case reflect.String:
		field["type"] = "string"
	case reflect.Float64:
		field["type"] = "number"
		field["format"] = "double"
	case reflect.Float32:
		field["type"] = "number"
		field["format"] = "float"
	case reflect.Int64, reflect.Uint64:
		field["type"] = "integer"
		field["format"] = "int64"
	default:
		field["type"] = "integer"
		field["format"] = "int32"
	}
	return field
}
