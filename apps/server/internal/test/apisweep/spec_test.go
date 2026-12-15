package apisweep

import (
	"bytes"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// specPath 是全部接口的 OpenAPI 文档（由 hack/contract 从接口定义生成，Server 也用它提供接口文档）。
const specPath = "../../router/admin-openapi.json"

// apiPrefix 是全部接口的公共前缀，接口的「模块前缀」去掉它再去掉最后一段。
const apiPrefix = "/api/v1"

type openAPIDoc struct {
	Paths      map[string]map[string]*operation `json:"paths"`
	Components struct {
		Schemas map[string]*schema `json:"schemas"`
	} `json:"components"`
}

type operation struct {
	Method      string             `json:"-"`
	Path        string             `json:"-"`
	Summary     string             `json:"summary"`
	Parameters  []parameter        `json:"parameters"`
	RequestBody *requestBody       `json:"requestBody"`
	Security    []map[string][]any `json:"security"`
	Permission  string             `json:"x-permission"`
	RequestType string             `json:"x-request-type"`
	schemas     map[string]*schema // 引用解析用
	bodyKind    string             // json、multipart 或 form
	bodySchema  *schema            // 解析过引用的请求体
	queryParams map[string]*schema // 查询参数
	required    map[string]bool    // 必填的查询参数和请求体字段
	pathParams  map[string]*schema // 路径参数（{id} 这种）
}

type parameter struct {
	In       string  `json:"in"`
	Name     string  `json:"name"`
	Required bool    `json:"required"`
	Schema   *schema `json:"schema"`
}

type requestBody struct {
	Content map[string]struct {
		Schema *schema `json:"schema"`
	} `json:"content"`
}

type schema struct {
	Ref         string             `json:"$ref"`
	Type        string             `json:"type"`
	Format      string             `json:"format"`
	Enum        []any              `json:"enum"`
	Default     any                `json:"default"`
	Minimum     *json.Number       `json:"minimum"`
	Maximum     *json.Number       `json:"maximum"`
	MinLength   *int               `json:"minLength"`
	MaxLength   *int               `json:"maxLength"`
	MinItems    *int               `json:"minItems"`
	Pattern     string             `json:"pattern"`
	Items       *schema            `json:"items"`
	Properties  map[string]*schema `json:"properties"`
	Required    []string           `json:"required"`
	AllOf       []*schema          `json:"allOf"`
	Description string             `json:"description"`
}

// loadOperations 读出全部接口，按路径和方法排好序。
func loadOperations() ([]*operation, error) {
	raw, err := os.ReadFile(filepath.Clean(specPath))
	if err != nil {
		return nil, err
	}
	var doc openAPIDoc
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err = decoder.Decode(&doc); err != nil {
		return nil, err
	}
	var ops []*operation
	for path, methods := range doc.Paths {
		for method, op := range methods {
			op.Method, op.Path, op.schemas = strings.ToUpper(method), path, doc.Components.Schemas
			op.index()
			ops = append(ops, op)
		}
	}
	sort.Slice(ops, func(i, j int) bool {
		if ops[i].Path != ops[j].Path {
			return ops[i].Path < ops[j].Path
		}
		return ops[i].Method < ops[j].Method
	})
	return ops, nil
}

// index 把参数和请求体整理成按字段名查的表。
func (op *operation) index() {
	op.queryParams, op.pathParams, op.required = map[string]*schema{}, map[string]*schema{}, map[string]bool{}
	for _, p := range op.Parameters {
		switch p.In {
		case "query":
			op.queryParams[p.Name] = op.resolve(p.Schema)
		case "path":
			op.pathParams[p.Name] = op.resolve(p.Schema)
		}
		if p.Required {
			op.required[p.Name] = true
		}
	}
	if op.RequestBody == nil {
		return
	}
	for kind, content := range op.RequestBody.Content {
		op.bodySchema = op.resolve(content.Schema)
		switch {
		case strings.Contains(kind, "multipart"):
			op.bodyKind = "multipart"
		case strings.Contains(kind, "urlencoded"):
			op.bodyKind = "form"
		default:
			op.bodyKind = "json"
		}
	}
	if op.bodySchema != nil {
		for _, name := range op.bodySchema.Required {
			op.required[name] = true
		}
	}
}

// resolve 展开 $ref 和 allOf，返回一个可以直接读字段的 schema。
func (op *operation) resolve(s *schema) *schema {
	return resolveSchema(s, op.schemas, 0)
}

func resolveSchema(s *schema, all map[string]*schema, depth int) *schema {
	const maxDepth = 8
	if s == nil || depth > maxDepth {
		return s
	}
	if s.Ref != "" {
		return resolveSchema(all[strings.TrimPrefix(s.Ref, "#/components/schemas/")], all, depth+1)
	}
	if len(s.AllOf) == 0 {
		return s
	}
	merged := &schema{Type: "object", Properties: map[string]*schema{}}
	for _, part := range s.AllOf {
		part = resolveSchema(part, all, depth+1)
		if part == nil {
			continue
		}
		maps.Copy(merged.Properties, part.Properties)
		merged.Required = append(merged.Required, part.Required...)
	}
	return merged
}

// needsAuth 判断接口是否要带登录令牌。
func (op *operation) needsAuth() bool {
	return len(op.Security) > 0
}

// key 是接口在报告和用例表里的名字：方法加去掉公共前缀的路径。
func (op *operation) key() string {
	return op.Method + " " + strings.TrimPrefix(op.Path, apiPrefix)
}

// modulePrefix 是去掉公共前缀和最后一段的路径，同一模块的列表、详情、编辑共用，用来找编号。
func (op *operation) modulePrefix() string {
	return modulePrefixOf(op.Path)
}

func modulePrefixOf(path string) string {
	p := strings.TrimPrefix(path, apiPrefix)
	if i := strings.LastIndex(p, "/"); i > 0 {
		return p[:i]
	}
	return p
}

// verb 是路径最后一段，用来给接口分阶段。
func (op *operation) verb() string {
	p := strings.TrimSuffix(op.Path, "/")
	return p[strings.LastIndex(p, "/")+1:]
}
